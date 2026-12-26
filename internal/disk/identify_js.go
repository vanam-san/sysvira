package disk

import (
	"io/fs"
	"syscall"
)

// The web demo scans made-up files that the page keeps in memory.

func identify(info fs.FileInfo) (fileID, uint64) {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return fileID{uint64(stat.Dev), stat.Ino}, uint64(stat.Nlink)
	}
	return fileID{}, 1
}

func onDisk(fs.FileInfo) bool { return true }
