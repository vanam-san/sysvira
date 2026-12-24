package disk

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/vanam-san/sysvira/internal/config"
)

// Summary is a finished scan reduced to its upper folders. Folder keys are
// paths relative to the root with forward slashes.
type Summary struct {
	ID       string            `json:"id"`
	Root     string            `json:"root"`
	Time     int64             `json:"time"`
	Bytes    uint64            `json:"bytes"`
	Files    int64             `json:"files"`
	Folders  int64             `json:"folders"`
	Skipped  int64             `json:"skipped"`
	Complete bool              `json:"complete"`
	Sizes    map[string]uint64 `json:"sizes,omitempty"`
}

func (s *Scan) Summary(complete bool) Summary {
	p := s.Progress()
	summary := Summary{ID: strconv.FormatInt(s.started.UnixMilli(), 10), Root: s.Root, Time: s.started.UnixMilli(), Bytes: p.Bytes, Files: p.Files, Folders: p.Folders, Skipped: p.Skipped, Complete: complete, Sizes: map[string]uint64{}}
	level := []*folder{s.root}
	for range savedDepth {
		var next []*folder
		for _, dir := range level {
			for _, child := range dir.folders {
				if len(summary.Sizes) >= maxSavedFolders {
					return summary
				}
				relative, err := filepath.Rel(s.Root, child.path())
				if err == nil {
					summary.Sizes[filepath.ToSlash(relative)] = child.size
				}
				next = append(next, child)
			}
		}
		level = next
	}
	return summary
}

// Change is a folder whose size differs between two scans.
type Change struct {
	Folder string `json:"folder"`
	Before uint64 `json:"before"`
	After  uint64 `json:"after"`
	Delta  int64  `json:"delta"`
	State  string `json:"state"` // grew, shrank, added or removed
}

func Compare(before, after Summary) ([]Change, error) {
	if before.Root != after.Root {
		return nil, errors.New("choose two scans of the same folder")
	}
	changes := []Change{}
	for name, size := range after.Sizes {
		old, ok := before.Sizes[name]
		change := Change{Folder: name, Before: old, After: size, Delta: int64(size) - int64(old), State: "grew"}
		if !ok {
			change.State = "added"
		} else if size < old {
			change.State = "shrank"
		}
		if change.Delta != 0 || !ok {
			changes = append(changes, change)
		}
	}
	for name, size := range before.Sizes {
		if _, ok := after.Sizes[name]; !ok {
			changes = append(changes, Change{Folder: name, Before: size, Delta: -int64(size), State: "removed"})
		}
	}
	sort.Slice(changes, func(i, j int) bool {
		a, b := max(changes[i].Delta, -changes[i].Delta), max(changes[j].Delta, -changes[j].Delta)
		if a == b {
			return changes[i].Folder < changes[j].Folder
		}
		return a > b
	})
	return changes[:min(len(changes), 500)], nil
}

// History keeps scan summaries as files in one folder.
type History struct{ Dir string }

const maxSaved = 50

var validID = regexp.MustCompile(`^[0-9]{1,20}$`)

func (h History) Save(summary Summary) error {
	data, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	if err := config.WriteFile(filepath.Join(h.Dir, summary.ID+".json"), data); err != nil {
		return err
	}
	// Only Sysvira's own oldest summaries are removed here.
	saved := h.ids()
	for _, id := range saved[:max(0, len(saved)-maxSaved)] {
		_ = os.Remove(filepath.Join(h.Dir, id+".json"))
	}
	return nil
}

func (h History) ids() []string {
	files, _ := os.ReadDir(h.Dir)
	var ids []string
	for _, entry := range files {
		if id, ok := strings.CutSuffix(entry.Name(), ".json"); ok && validID.MatchString(id) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// List returns saved scans without folder sizes, newest first.
func (h History) List() []Summary {
	result := []Summary{}
	ids := h.ids()
	slices.Reverse(ids)
	for _, id := range ids {
		if summary, err := h.Load(id); err == nil {
			summary.Sizes = nil
			result = append(result, summary)
		}
	}
	return result
}

func (h History) Load(id string) (Summary, error) {
	var summary Summary
	if !validID.MatchString(id) {
		return summary, errors.New("that saved scan doesn't exist")
	}
	data, err := os.ReadFile(filepath.Join(h.Dir, id+".json"))
	if err != nil || json.Unmarshal(data, &summary) != nil {
		return summary, errors.New("that saved scan couldn't be read")
	}
	return summary, nil
}
