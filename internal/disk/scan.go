// Package disk explores folder sizes. It only reads: nothing is moved, changed
// or deleted.
package disk

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Options struct {
	Workers int
	// CrossFilesystems also scans other filesystems mounted below the root.
	CrossFilesystems bool
}

// Limits keep memory bounded on very large disks.
const (
	filesPerFolder  = 100
	maxFolders      = 1_500_000
	maxListed       = 200
	maxFindings     = 1000
	maxCandidates   = 300_000
	maxExtensions   = 2000
	minDuplicate    = 1 << 20
	oldFileMinimum  = 50 << 20
	oldFileAge      = 365 * 24 * time.Hour
	savedDepth      = 3
	maxSavedFolders = 5000
)

type file struct {
	folder   *folder
	name     string
	size     uint64
	modified int64
}

func (f file) path() string { return filepath.Join(f.folder.path(), f.name) }

type folder struct {
	parent     *folder
	name       string
	own        uint64 // bytes in files directly inside
	size       uint64 // bytes including subfolders
	files      int64  // files including subfolders
	folders    []*folder
	kept       []file
	restBytes  uint64
	restFiles  int64
	unreadable bool
}

func (d *folder) path() string {
	if d.parent == nil {
		return d.name
	}
	parts := []string{}
	for ; d.parent != nil; d = d.parent {
		parts = append(parts, d.name)
	}
	parts = append(parts, d.name)
	slices.Reverse(parts)
	return filepath.Join(parts...)
}

// Progress is safe to read while a scan runs.
type Progress struct {
	Files   int64  `json:"files"`
	Folders int64  `json:"folders"`
	Skipped int64  `json:"skipped"`
	Bytes   uint64 `json:"bytes"`
	Millis  int64  `json:"millis"`
	Current string `json:"current"`
}

type Kind struct {
	Extension string `json:"extension"`
	Bytes     uint64 `json:"bytes"`
	Files     int64  `json:"files"`
}

// Entry is one file or folder in a listing. Modified is in Unix milliseconds.
type Entry struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Size       uint64 `json:"size"`
	Files      int64  `json:"files"`
	Folder     bool   `json:"folder"`
	Modified   int64  `json:"modified"`
	Unreadable bool   `json:"unreadable"`
}

// Scan holds one scan's results. Read results only after Run returns.
type Scan struct {
	Root    string
	options Options
	started time.Time
	ended   atomic.Int64

	fileCount, folderCount, skipped atomic.Int64
	bytes                           atomic.Uint64
	current                         atomic.Pointer[string]

	mu           sync.Mutex
	wake         *sync.Cond
	queue        []*folder
	active       int
	device       uint64
	links        map[fileID]bool
	root         *folder
	kinds        map[string]*Kind
	largest, old []file
	empty        []string
	broken       []string
	candidates   []file
}

type fileID struct{ device, inode uint64 }

func New(root string, options Options) (*Scan, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, errors.New("the folder path isn't valid")
	}
	info, err := os.Stat(root)
	if errors.Is(err, fs.ErrPermission) {
		return nil, errors.New("your account can't open that folder")
	}
	if err != nil {
		return nil, errors.New("that folder doesn't exist")
	}
	if !info.IsDir() {
		return nil, errors.New("choose a folder, not a file")
	}
	if options.Workers < 1 {
		options.Workers = 4
	}
	s := &Scan{Root: root, options: options, started: time.Now(), links: map[fileID]bool{}, kinds: map[string]*Kind{}, root: &folder{name: root}}
	s.wake = sync.NewCond(&s.mu)
	id, _ := identify(info)
	s.device = id.device
	s.queue = []*folder{s.root}
	return s, nil
}

func (s *Scan) Progress() Progress {
	p := Progress{Files: s.fileCount.Load(), Folders: s.folderCount.Load(), Skipped: s.skipped.Load(), Bytes: s.bytes.Load()}
	if current := s.current.Load(); current != nil {
		p.Current = *current
	}
	if ended := s.ended.Load(); ended > 0 {
		p.Millis = ended
	} else {
		p.Millis = time.Since(s.started).Milliseconds()
	}
	return p
}

// Run scans until finished or cancelled. After cancellation the partial result
// is still usable and the context's error is returned.
func (s *Scan) Run(ctx context.Context) error {
	stop := context.AfterFunc(ctx, func() { s.mu.Lock(); s.wake.Broadcast(); s.mu.Unlock() })
	defer stop()
	var wg sync.WaitGroup
	for range s.options.Workers {
		wg.Go(func() { s.work(ctx) })
	}
	wg.Wait()
	total(s.root)
	byModifiedSize := func(a, b file) int { return cmp.Compare(b.size, a.size) }
	slices.SortFunc(s.largest, byModifiedSize)
	slices.SortFunc(s.old, byModifiedSize)
	s.largest = s.largest[:min(len(s.largest), maxListed)]
	s.old = s.old[:min(len(s.old), maxListed)]
	slices.Sort(s.empty)
	slices.Sort(s.broken)
	s.links, s.queue = nil, nil
	s.ended.Store(max(1, time.Since(s.started).Milliseconds()))
	return ctx.Err()
}

func (s *Scan) work(ctx context.Context) {
	for {
		s.mu.Lock()
		for len(s.queue) == 0 && s.active > 0 && ctx.Err() == nil {
			s.wake.Wait()
		}
		if len(s.queue) == 0 || ctx.Err() != nil {
			s.mu.Unlock()
			return
		}
		// Taking the newest folder keeps the queue short.
		next := s.queue[len(s.queue)-1]
		s.queue = s.queue[:len(s.queue)-1]
		s.active++
		s.mu.Unlock()

		s.read(ctx, next)

		s.mu.Lock()
		s.active--
		s.wake.Broadcast()
		s.mu.Unlock()
	}
}

func (s *Scan) read(ctx context.Context, dir *folder) {
	path := dir.path()
	s.current.Store(&path)
	entries, err := os.ReadDir(path)
	if err != nil && len(entries) == 0 {
		if !errors.Is(err, fs.ErrNotExist) {
			dir.unreadable = true
			s.skipped.Add(1)
		}
		return
	}
	s.folderCount.Add(1)
	var files []file
	var broken []string
	var folders []*folder
	reusable := map[string]bool{}
	for _, entry := range entries {
		if ctx.Err() != nil {
			break
		}
		kind := entry.Type()
		if kind&fs.ModeSymlink != 0 {
			if _, err := os.Stat(filepath.Join(path, entry.Name())); errors.Is(err, fs.ErrNotExist) {
				broken = append(broken, filepath.Join(path, entry.Name()))
			}
			continue
		}
		// Junctions and other reparse points are irregular on Windows.
		if !entry.IsDir() && !kind.IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				s.skipped.Add(1)
			}
			continue
		}
		id, links := identify(info)
		if entry.IsDir() {
			if !s.options.CrossFilesystems && id.device != s.device {
				continue
			}
			folders = append(folders, &folder{parent: dir, name: entry.Name()})
			continue
		}
		if links > 1 {
			s.mu.Lock()
			seen := s.links[id]
			s.links[id] = true
			s.mu.Unlock()
			if seen {
				continue
			}
		}
		item := file{folder: dir, name: entry.Name(), size: uint64(info.Size()), modified: info.ModTime().UnixMilli()}
		files = append(files, item)
		if item.size >= minDuplicate && onDisk(info) {
			reusable[item.name] = true
		}
		s.fileCount.Add(1)
		s.bytes.Add(item.size)
	}
	slices.SortFunc(files, func(a, b file) int { return cmp.Compare(b.size, a.size) })
	for _, item := range files {
		dir.own += item.size
	}
	dir.files = int64(len(files))
	keep := min(len(files), filesPerFolder)
	dir.kept = slices.Clone(files[:keep])
	for _, item := range files[keep:] {
		dir.restBytes += item.size
		dir.restFiles++
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if room := maxFolders - int(s.folderCount.Load()) - len(s.queue); len(folders) > room {
		s.skipped.Add(int64(len(folders) - max(0, room)))
		folders = folders[:max(0, room)]
	}
	dir.folders = folders
	s.queue = append(s.queue, folders...)
	if len(entries) == 0 && dir.parent != nil && len(s.empty) < maxFindings {
		s.empty = append(s.empty, path)
	}
	s.broken = append(s.broken, broken[:min(len(broken), maxFindings-len(s.broken))]...)
	cutoff := s.started.Add(-oldFileAge).UnixMilli()
	for _, item := range files {
		s.count(item)
		s.largest = keepLargest(s.largest, item)
		if item.size >= oldFileMinimum && item.modified < cutoff {
			s.old = keepLargest(s.old, item)
		}
		if reusable[item.name] && len(s.candidates) < maxCandidates {
			s.candidates = append(s.candidates, item)
		}
	}
}

func (s *Scan) count(item file) {
	extension := strings.ToLower(filepath.Ext(item.name))
	if extension == "" || extension == item.name || len(extension) > 12 {
		extension = "none"
	}
	kind := s.kinds[extension]
	if kind == nil {
		if len(s.kinds) >= maxExtensions {
			extension = "other"
			kind = s.kinds[extension]
		}
		if kind == nil {
			kind = &Kind{Extension: extension}
			s.kinds[extension] = kind
		}
	}
	kind.Bytes += item.size
	kind.Files++
}

// keepLargest trims in batches, so adding a file stays cheap.
func keepLargest(files []file, item file) []file {
	files = append(files, item)
	if len(files) >= maxListed*4 {
		slices.SortFunc(files, func(a, b file) int { return cmp.Compare(b.size, a.size) })
		files = files[:maxListed]
	}
	return files
}

func total(dir *folder) {
	dir.size = dir.own
	for _, child := range dir.folders {
		total(child)
		dir.size += child.size
		dir.files += child.files
	}
	slices.SortFunc(dir.folders, func(a, b *folder) int { return cmp.Compare(b.size, a.size) })
}

// Listing is one folder's contents, largest first.
type Listing struct {
	Path      string  `json:"path"`
	Parent    string  `json:"parent"`
	Size      uint64  `json:"size"`
	Files     int64   `json:"files"`
	Entries   []Entry `json:"entries"`
	RestBytes uint64  `json:"restBytes"`
	RestFiles int64   `json:"restFiles"`
}

const maxListing = 1000

func (s *Scan) List(path string) (Listing, error) {
	dir := s.find(path)
	if dir == nil {
		return Listing{}, errors.New("that folder isn't in the scan")
	}
	result := Listing{Path: dir.path(), Size: dir.size, Files: dir.files, Entries: []Entry{}, RestBytes: dir.restBytes, RestFiles: dir.restFiles}
	if dir.parent != nil {
		result.Parent = dir.parent.path()
	}
	for _, child := range dir.folders {
		result.Entries = append(result.Entries, folderEntry(child))
	}
	for _, item := range dir.kept {
		result.Entries = append(result.Entries, fileEntry(item))
	}
	sort.SliceStable(result.Entries, func(i, j int) bool { return result.Entries[i].Size > result.Entries[j].Size })
	if len(result.Entries) > maxListing {
		for _, entry := range result.Entries[maxListing:] {
			result.RestBytes += entry.Size
			result.RestFiles += max(1, entry.Files)
		}
		result.Entries = result.Entries[:maxListing]
	}
	return result, nil
}

func (s *Scan) find(path string) *folder {
	if path == "" || path == s.Root {
		return s.root
	}
	relative, err := filepath.Rel(s.Root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return nil
	}
	dir := s.root
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		index := slices.IndexFunc(dir.folders, func(child *folder) bool { return child.name == part })
		if index < 0 {
			return nil
		}
		dir = dir.folders[index]
	}
	return dir
}

func folderEntry(d *folder) Entry {
	return Entry{Name: d.name, Path: d.path(), Size: d.size, Files: d.files, Folder: true, Unreadable: d.unreadable}
}

func fileEntry(f file) Entry {
	return Entry{Name: f.name, Path: f.path(), Size: f.size, Files: 1, Modified: f.modified}
}

// Search finds names containing the text, largest first.
func (s *Scan) Search(text string) []Entry {
	text = strings.ToLower(strings.TrimSpace(text))
	found := []Entry{}
	if text == "" {
		return found
	}
	var visit func(*folder)
	visit = func(dir *folder) {
		for _, child := range dir.folders {
			if strings.Contains(strings.ToLower(child.name), text) {
				found = append(found, folderEntry(child))
			}
			visit(child)
		}
		for _, item := range dir.kept {
			if strings.Contains(strings.ToLower(item.name), text) {
				found = append(found, fileEntry(item))
			}
		}
		if len(found) > 5000 {
			sort.Slice(found, func(i, j int) bool { return found[i].Size > found[j].Size })
			found = found[:maxListed]
		}
	}
	visit(s.root)
	sort.Slice(found, func(i, j int) bool { return found[i].Size > found[j].Size })
	return found[:min(len(found), maxListed)]
}

// Findings are the scan-wide lists.
type Findings struct {
	LargestFiles   []Entry  `json:"largestFiles"`
	LargestFolders []Entry  `json:"largestFolders"`
	OldFiles       []Entry  `json:"oldFiles"`
	Kinds          []Kind   `json:"kinds"`
	EmptyFolders   []string `json:"emptyFolders"`
	BrokenLinks    []string `json:"brokenLinks"`
}

func (s *Scan) Findings() Findings {
	result := Findings{LargestFiles: entries(s.largest), OldFiles: entries(s.old), LargestFolders: []Entry{}, Kinds: []Kind{}, EmptyFolders: append([]string{}, s.empty...), BrokenLinks: append([]string{}, s.broken...)}
	var folders []*folder
	var visit func(*folder)
	visit = func(dir *folder) {
		for _, child := range dir.folders {
			folders = append(folders, child)
			if len(folders) >= 20_000 {
				slices.SortFunc(folders, func(a, b *folder) int { return cmp.Compare(b.size, a.size) })
				folders = folders[:maxListed]
			}
			visit(child)
		}
	}
	visit(s.root)
	slices.SortFunc(folders, func(a, b *folder) int { return cmp.Compare(b.size, a.size) })
	for _, dir := range folders[:min(len(folders), maxListed)] {
		result.LargestFolders = append(result.LargestFolders, folderEntry(dir))
	}
	for _, kind := range s.kinds {
		result.Kinds = append(result.Kinds, *kind)
	}
	sort.Slice(result.Kinds, func(i, j int) bool { return result.Kinds[i].Bytes > result.Kinds[j].Bytes })
	result.Kinds = result.Kinds[:min(len(result.Kinds), 100)]
	return result
}

func entries(files []file) []Entry {
	result := make([]Entry, 0, len(files))
	for _, item := range files {
		result = append(result, fileEntry(item))
	}
	return result
}

// Size adds up a folder without keeping its contents.
func Size(ctx context.Context, root string) (uint64, error) {
	scan, err := New(root, Options{Workers: 2})
	if err != nil {
		return 0, err
	}
	err = scan.Run(ctx)
	return scan.root.size, err
}
