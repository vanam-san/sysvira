package disk

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func scan(t *testing.T, root string) *Scan {
	t.Helper()
	s, err := New(root, Options{Workers: 3})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestScanSizesAndFindings(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "big.bin"), make([]byte, 3000))
	write(t, filepath.Join(root, "a", "deep", "small.txt"), make([]byte, 100))
	write(t, filepath.Join(root, "top.txt"), make([]byte, 50))
	if err := os.Mkdir(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		for link, target := range map[string]string{"loop": root, "gone": filepath.Join(root, "missing")} {
			if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Link(filepath.Join(root, "top.txt"), filepath.Join(root, "same.txt")); err != nil {
			t.Fatal(err)
		}
	}
	s := scan(t, root)
	if p := s.Progress(); p.Files != 3 || p.Bytes != 3150 || p.Folders != 4 {
		t.Fatalf("unexpected progress: %+v", p)
	}
	list, err := s.List("")
	if err != nil || list.Size != 3150 || list.Entries[0].Name != "a" || list.Entries[0].Size != 3100 {
		t.Fatalf("unexpected listing: %+v, %v", list, err)
	}
	if list, err = s.List(filepath.Join(root, "a", "deep")); err != nil || list.Parent != filepath.Join(root, "a") || len(list.Entries) != 1 {
		t.Fatalf("unexpected nested listing: %+v, %v", list, err)
	}
	if _, err := s.List(filepath.Dir(root)); err == nil {
		t.Fatal("a folder outside the scan was listed")
	}
	findings := s.Findings()
	if len(findings.EmptyFolders) != 1 || findings.LargestFiles[0].Size != 3000 || findings.Kinds[0].Extension != ".bin" {
		t.Fatalf("unexpected findings: %+v", findings)
	}
	if runtime.GOOS != "windows" && len(findings.BrokenLinks) != 1 {
		t.Fatalf("broken links = %v", findings.BrokenLinks)
	}
	if found := s.Search("SMALL"); len(found) != 1 {
		t.Fatalf("search found %+v", found)
	}
}

func TestDuplicatesCompareContents(t *testing.T) {
	root := t.TempDir()
	data := bytes.Repeat([]byte("sysvira "), 200_000)
	middle := bytes.Clone(data)
	middle[len(middle)/2] = 'X' // Same size and ends, different middle.
	write(t, filepath.Join(root, "one"), data)
	write(t, filepath.Join(root, "sub", "two"), data)
	write(t, filepath.Join(root, "three"), middle)
	var progress DuplicateProgress
	groups, err := scan(t, root).Duplicates(context.Background(), &progress)
	if err != nil || len(groups) != 1 || len(groups[0].Paths) != 2 || groups[0].Wasted != uint64(len(data)) {
		t.Fatalf("unexpected duplicates: %+v, %v", groups, err)
	}
	if progress.Done.Load() != 3 {
		t.Fatalf("progress = %d", progress.Done.Load())
	}
}

func TestCancelledScanStops(t *testing.T) {
	s, err := New(t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected a cancellation error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the scan didn't stop")
	}
}

func TestUnreadableFolderIsReported(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs Unix permissions and a normal account")
	}
	root := t.TempDir()
	locked := filepath.Join(root, "locked")
	if err := os.Mkdir(locked, 0); err != nil {
		t.Fatal(err)
	}
	s := scan(t, root)
	if list, _ := s.List(""); s.Progress().Skipped != 1 || !list.Entries[0].Unreadable {
		t.Fatalf("unreadable folder wasn't reported: %+v", list)
	}
}

func TestHistoryAndCompare(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "grow", "f"), make([]byte, 10))
	write(t, filepath.Join(root, "gone", "f"), make([]byte, 10))
	before := scan(t, root).Summary(true)
	write(t, filepath.Join(root, "grow", "f"), make([]byte, 500))
	if err := os.RemoveAll(filepath.Join(root, "gone")); err != nil {
		t.Fatal(err)
	}
	after := scan(t, root).Summary(true)
	changes, err := Compare(before, after)
	if err != nil || len(changes) != 2 || changes[0].State != "grew" || changes[0].Delta != 490 || changes[1].State != "removed" {
		t.Fatalf("unexpected changes: %+v, %v", changes, err)
	}
	h := History{Dir: t.TempDir()}
	before.ID, after.ID = "1", "2"
	for _, summary := range []Summary{before, after} {
		if err := h.Save(summary); err != nil {
			t.Fatal(err)
		}
	}
	if saved := h.List(); len(saved) != 2 || saved[0].ID != "2" || saved[0].Sizes != nil {
		t.Fatalf("unexpected history: %+v", saved)
	}
	if _, err := h.Load("../config"); err == nil {
		t.Fatal("a path was accepted as an ID")
	}
}
