package disk

import (
	"context"
	"crypto/sha256"
	"io"
	"os"
	"sort"
	"sync/atomic"
)

type DuplicateGroup struct {
	Size   uint64   `json:"size"`
	Paths  []string `json:"paths"`
	Wasted uint64   `json:"wasted"`
}

// DuplicateProgress counts candidate files compared so far.
type DuplicateProgress struct{ Done, Total atomic.Int64 }

const sampleSize = 64 << 10

// Duplicates finds files of 1 MiB or more with identical contents. Files are
// grouped by size, then by a hash of both ends, and only then read in full.
func (s *Scan) Duplicates(ctx context.Context, progress *DuplicateProgress) ([]DuplicateGroup, error) {
	bySize := map[uint64][]file{}
	for _, item := range s.candidates {
		bySize[item.size] = append(bySize[item.size], item)
	}
	total := 0
	for size, files := range bySize {
		if len(files) < 2 {
			delete(bySize, size)
			continue
		}
		total += len(files)
	}
	progress.Total.Store(int64(total))
	groups := []DuplicateGroup{}
	for size, files := range bySize {
		samples := map[[32]byte][]string{}
		for _, item := range files {
			if ctx.Err() != nil {
				return groups, ctx.Err()
			}
			path := item.path()
			if sum, err := hash(ctx, path, size, true); err == nil {
				samples[sum] = append(samples[sum], path)
			}
			progress.Done.Add(1)
		}
		for _, paths := range samples {
			if len(paths) < 2 {
				continue
			}
			full := map[[32]byte][]string{}
			for _, path := range paths {
				sum, err := hash(ctx, path, size, false)
				if ctx.Err() != nil {
					return groups, ctx.Err()
				}
				if err == nil && !linked(full[sum], path) {
					full[sum] = append(full[sum], path)
				}
			}
			for _, same := range full {
				if len(same) > 1 {
					sort.Strings(same)
					groups = append(groups, DuplicateGroup{Size: size, Paths: same, Wasted: size * uint64(len(same)-1)})
				}
			}
		}
	}
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].Wasted == groups[j].Wasted {
			return groups[i].Paths[0] < groups[j].Paths[0]
		}
		return groups[i].Wasted > groups[j].Wasted
	})
	return groups[:min(len(groups), maxFindings)], nil
}

// linked reports whether path is another name for a file already in the group.
func linked(paths []string, path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return true
	}
	for _, other := range paths {
		if known, err := os.Stat(other); err == nil && os.SameFile(info, known) {
			return true
		}
	}
	return false
}

func hash(ctx context.Context, path string, size uint64, sample bool) (sum [32]byte, err error) {
	source, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil || !info.Mode().IsRegular() || uint64(info.Size()) != size {
		return sum, io.ErrUnexpectedEOF
	}
	digest := sha256.New()
	if sample {
		_, err = io.Copy(digest, io.NewSectionReader(source, 0, sampleSize))
		if err == nil {
			_, err = io.Copy(digest, io.NewSectionReader(source, int64(size)-sampleSize, sampleSize))
		}
	} else {
		buffer := make([]byte, 1<<20)
		for err == nil && ctx.Err() == nil {
			var n int
			n, err = source.Read(buffer)
			digest.Write(buffer[:n])
		}
		if err == io.EOF {
			err = nil
		}
	}
	copy(sum[:], digest.Sum(nil))
	return sum, err
}
