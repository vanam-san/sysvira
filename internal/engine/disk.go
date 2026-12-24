package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/vanam-san/sysvira/internal/disk"
	"github.com/vanam-san/sysvira/internal/domain"
)

type diskJobs struct {
	mu         sync.Mutex
	scan       *disk.Scan
	state      string
	cancel     context.CancelFunc
	history    disk.History
	duplicates duplicateJob
}

type duplicateJob struct {
	state    string
	cancel   context.CancelFunc
	progress *disk.DuplicateProgress
	groups   []disk.DuplicateGroup
}

// ScanView is the current scan. State is idle, running, finishing, done or cancelled.
type ScanView struct {
	State    string        `json:"state"`
	Root     string        `json:"root"`
	Progress disk.Progress `json:"progress"`
}

var errNoScan = errors.New("scan a folder first")

// StartScan replaces the current scan. The previous one is cancelled.
func (e *Engine) StartScan(root string, crossFilesystems bool) error {
	scan, err := disk.New(root, disk.Options{Workers: 4, CrossFilesystems: crossFilesystems})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &e.disk
	j.mu.Lock()
	j.stop()
	j.scan, j.state, j.cancel = scan, "running", cancel
	j.duplicates = duplicateJob{state: "idle"}
	j.mu.Unlock()
	go func() {
		err := scan.Run(ctx)
		cancel()
		if j.history.Dir != "" && err == nil {
			_ = j.history.Save(scan.Summary(true))
		}
		j.mu.Lock()
		current := j.scan == scan
		if current {
			j.state = "done"
			if err != nil {
				j.state = "cancelled"
			}
		}
		j.mu.Unlock()
		if current && err == nil && e.Settings().Rules["app"].Enabled {
			p := scan.Progress()
			e.store.Add(domain.Event{Severity: domain.Info, Category: "Sysvira", Source: "Sysvira", Kind: "app", Title: "Disk scan finished", Detail: fmt.Sprintf("%d files in %s", p.Files, domain.Span(time.Duration(p.Millis)*time.Millisecond)), Target: scan.Root})
		}
	}()
	return nil
}

func (j *diskJobs) stop() {
	if j.cancel != nil {
		j.cancel()
	}
	if j.duplicates.cancel != nil {
		j.duplicates.cancel()
	}
}

func (e *Engine) CancelScan() {
	e.disk.mu.Lock()
	defer e.disk.mu.Unlock()
	e.disk.stop()
}

func (e *Engine) Scan() ScanView {
	e.disk.mu.Lock()
	defer e.disk.mu.Unlock()
	if e.disk.scan == nil {
		return ScanView{State: "idle"}
	}
	return ScanView{State: e.disk.state, Root: e.disk.scan.Root, Progress: e.disk.scan.Progress()}
}

// finished returns the scan once its results are safe to read.
func (e *Engine) finished() (*disk.Scan, error) {
	e.disk.mu.Lock()
	defer e.disk.mu.Unlock()
	if e.disk.scan == nil {
		return nil, errNoScan
	}
	if e.disk.state == "running" {
		return nil, errors.New("the scan is still running")
	}
	return e.disk.scan, nil
}

func (e *Engine) ListFolder(path string) (disk.Listing, error) {
	scan, err := e.finished()
	if err != nil {
		return disk.Listing{}, err
	}
	return scan.List(path)
}

func (e *Engine) SearchScan(text string) ([]disk.Entry, error) {
	scan, err := e.finished()
	if err != nil {
		return nil, err
	}
	return scan.Search(text), nil
}

func (e *Engine) Findings() (disk.Findings, error) {
	scan, err := e.finished()
	if err != nil {
		return disk.Findings{}, err
	}
	return scan.Findings(), nil
}

type DuplicatesView struct {
	State  string                `json:"state"` // idle, running, done or cancelled
	Done   int64                 `json:"done"`
	Total  int64                 `json:"total"`
	Groups []disk.DuplicateGroup `json:"groups"`
}

func (e *Engine) StartDuplicates() error {
	scan, err := e.finished()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	progress := &disk.DuplicateProgress{}
	j := &e.disk
	j.mu.Lock()
	if j.duplicates.cancel != nil {
		j.duplicates.cancel()
	}
	j.duplicates = duplicateJob{state: "running", cancel: cancel, progress: progress}
	j.mu.Unlock()
	go func() {
		defer cancel()
		groups, err := scan.Duplicates(ctx, progress)
		j.mu.Lock()
		defer j.mu.Unlock()
		if j.duplicates.progress != progress {
			return
		}
		j.duplicates.groups, j.duplicates.state = groups, "done"
		if err != nil {
			j.duplicates.state = "cancelled"
		}
	}()
	return nil
}

func (e *Engine) CancelDuplicates() {
	e.disk.mu.Lock()
	defer e.disk.mu.Unlock()
	if e.disk.duplicates.cancel != nil {
		e.disk.duplicates.cancel()
	}
}

func (e *Engine) Duplicates() DuplicatesView {
	e.disk.mu.Lock()
	defer e.disk.mu.Unlock()
	j := e.disk.duplicates
	view := DuplicatesView{State: j.state, Groups: append([]disk.DuplicateGroup{}, j.groups...)}
	if view.State == "" {
		view.State = "idle"
	}
	if j.progress != nil {
		view.Done, view.Total = j.progress.Done.Load(), j.progress.Total.Load()
	}
	return view
}

func (e *Engine) SavedScans() []disk.Summary {
	if e.disk.history.Dir == "" {
		return []disk.Summary{}
	}
	return e.disk.history.List()
}

func (e *Engine) CompareScans(before, after string) ([]disk.Change, error) {
	a, err := e.disk.history.Load(before)
	if err != nil {
		return nil, err
	}
	b, err := e.disk.history.Load(after)
	if err != nil {
		return nil, err
	}
	return disk.Compare(a, b)
}

// ScanExport is a finished scan ready to save.
type ScanExport struct {
	Summary  disk.Summary  `json:"summary"`
	Findings disk.Findings `json:"findings"`
}

func (e *Engine) ExportScan() (ScanExport, error) {
	scan, err := e.finished()
	if err != nil {
		return ScanExport{}, err
	}
	return ScanExport{scan.Summary(e.Scan().State == "done"), scan.Findings()}, nil
}

// HomeFolder is the suggested place to scan.
func HomeFolder() string {
	home, _ := os.UserHomeDir()
	return home
}
