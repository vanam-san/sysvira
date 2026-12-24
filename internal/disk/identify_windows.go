package disk

import (
	"io/fs"
	"syscall"
)

// identify can't see volume or link details without opening every file. Mounted
// volumes are junctions on Windows, and those are already skipped.
func identify(fs.FileInfo) (fileID, uint64) { return fileID{}, 1 }

// onDisk is false for cloud files such as OneDrive placeholders, because
// reading one would download it.
func onDisk(info fs.FileInfo) bool {
	const offline, recallOnOpen, recallOnRead = 0x1000, 0x40000, 0x400000
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return !ok || data.FileAttributes&(offline|recallOnOpen|recallOnRead) == 0
}
