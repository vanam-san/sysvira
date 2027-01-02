package monitor

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/vanam-san/sysvira/internal/domain"
)

const hasLoad = false

type threadInfo struct {
	KernelTime, UserTime, CreateTime int64
	WaitTime                         uint32
	StartAddress                     uintptr
	PID, TID                         uintptr
	Priority, BasePriority           int32
	ContextSwitches                  uint32
	State, WaitReason                uint32
}

// processTable takes one kernel snapshot of every process. It needs no special
// rights and is far cheaper than opening each process.
func processTable() ([]byte, error) {
	size := uint32(1 << 20)
	for range 6 {
		buffer := make([]byte, size)
		var needed uint32
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&buffer[0]), size, &needed)
		if err == nil {
			return buffer, nil
		}
		if !errors.Is(err, windows.STATUS_INFO_LENGTH_MISMATCH) {
			return nil, err
		}
		size = max(needed, size) + 256<<10
	}
	return nil, errors.New("process table kept growing")
}

func eachProcess(buffer []byte, visit func(*windows.SYSTEM_PROCESS_INFORMATION) bool) {
	for offset := uint32(0); ; {
		info := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Pointer(&buffer[offset]))
		if !visit(info) || info.NextEntryOffset == 0 {
			return
		}
		offset += info.NextEntryOffset
	}
}

type owner struct {
	started int64
	name    string
}

var (
	ownerMu  sync.Mutex
	owners   = map[int32]owner{}
	accounts = map[string]string{}
)

func processOwner(pid int32, started int64) string {
	if cached, ok := owners[pid]; ok && cached.started == started {
		return cached.name
	}
	name := ""
	if handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid)); err == nil {
		var token windows.Token
		if windows.OpenProcessToken(handle, windows.TOKEN_QUERY, &token) == nil {
			if user, err := token.GetTokenUser(); err == nil {
				sid := user.User.Sid.String()
				if known, ok := accounts[sid]; ok {
					name = known
				} else {
					if account, _, _, err := user.User.Sid.LookupAccount(""); err == nil {
						name = account
					}
					accounts[sid] = name
				}
			}
			token.Close()
		}
		windows.CloseHandle(handle)
	}
	owners[pid] = owner{started, name}
	return name
}

func listProcesses(ctx context.Context) ([]Process, error) {
	buffer, err := processTable()
	if err != nil {
		return nil, err
	}
	ownerMu.Lock()
	defer ownerMu.Unlock()
	rows := make([]Process, 0, 512)
	live := make(map[int32]bool, 512)
	eachProcess(buffer, func(info *windows.SYSTEM_PROCESS_INFORMATION) bool {
		pid := int32(info.UniqueProcessID)
		if pid == 0 {
			return ctx.Err() == nil
		}
		live[pid] = true
		started := int64(0)
		if info.CreateTime > 0 {
			started = (info.CreateTime - 116444736000000000) / 10000
		}
		name := info.ImageName.String()
		if pid == 4 && name == "" {
			name = "System"
		}
		rows = append(rows, Process{
			PID: pid, Parent: int32(info.InheritedFromUniqueProcessID), Name: name, User: processOwner(pid, started),
			State: "running", Threads: int32(info.NumberOfThreads), Bytes: uint64(info.WorkingSetSize), MemoryAvailable: true,
			Started: started, CPUTime: float64(info.UserTime+info.KernelTime) / 1e7, CPUTimeAvailable: true,
			Read: uint64(info.ReadTransferCount), Written: uint64(info.WriteTransferCount), IOAvailable: true,
		})
		return ctx.Err() == nil
	})
	for pid := range owners {
		if !live[pid] {
			delete(owners, pid)
		}
	}
	return rows, ctx.Err()
}

func readThreads(_ context.Context, pid int32) ([]Thread, error) {
	buffer, err := processTable()
	if err != nil {
		return nil, err
	}
	var threads []Thread
	eachProcess(buffer, func(info *windows.SYSTEM_PROCESS_INFORMATION) bool {
		if int32(info.UniqueProcessID) != pid {
			return true
		}
		first := unsafe.Add(unsafe.Pointer(info), unsafe.Sizeof(*info))
		for _, thread := range unsafe.Slice((*threadInfo)(first), info.NumberOfThreads) {
			threads = append(threads, Thread{ID: int32(thread.TID), CPUTime: domain.Ptr(float64(thread.KernelTime+thread.UserTime) / 1e7)})
		}
		return false
	})
	return threads, nil
}

// openFiles is unsupported because Windows has no safe documented way to list
// another process's file names. WhoUses answers the reverse question.
func openFiles(int32) ([]string, error) { return nil, errors.ErrUnsupported }

func readLimits(int32) []Limit { return []Limit{} }

var (
	rstrtmgr            = windows.NewLazySystemDLL("rstrtmgr.dll")
	rmStartSession      = rstrtmgr.NewProc("RmStartSession")
	rmEndSession        = rstrtmgr.NewProc("RmEndSession")
	rmRegisterResources = rstrtmgr.NewProc("RmRegisterResources")
	rmGetList           = rstrtmgr.NewProc("RmGetList")
)

type rmProcess struct {
	PID         uint32
	StartTime   windows.Filetime
	AppName     [256]uint16
	ServiceName [64]uint16
	Type        uint32
	Status      uint32
	Session     uint32
	Restartable int32
}

// WhoUses asks the Restart Manager which processes have a file open. It only
// queries; it never asks a program to close.
func WhoUses(_ context.Context, path string) ([]FileUser, domain.Status) {
	found := []FileUser{}
	unavailable := domain.Status{State: domain.Unavailable, Detail: "Windows couldn't check this file."}
	name, err := windows.UTF16PtrFromString(filepath.Clean(path))
	if err != nil {
		return found, unavailable
	}
	if attributes, err := windows.GetFileAttributes(name); err != nil {
		return found, domain.StatusOf(err, "this file")
	} else if attributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return found, domain.Status{State: domain.Unsupported, Detail: "Choose a file. Windows can't check whole folders."}
	}
	var session uint32
	var key [33]uint16
	if code, _, _ := rmStartSession.Call(uintptr(unsafe.Pointer(&session)), 0, uintptr(unsafe.Pointer(&key[0]))); code != 0 {
		return found, unavailable
	}
	defer rmEndSession.Call(uintptr(session))
	if code, _, _ := rmRegisterResources.Call(uintptr(session), 1, uintptr(unsafe.Pointer(&name)), 0, 0, 0, 0); code != 0 {
		return found, unavailable
	}
	rows := make([]rmProcess, 16)
	for range 4 {
		var needed, reason uint32
		count := uint32(len(rows))
		code, _, _ := rmGetList.Call(uintptr(session), uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&rows[0])), uintptr(unsafe.Pointer(&reason)))
		if code == uintptr(windows.ERROR_MORE_DATA) {
			rows = make([]rmProcess, needed+8)
			continue
		}
		if code != 0 {
			return found, unavailable
		}
		for _, row := range rows[:count] {
			found = append(found, FileUser{int32(row.PID), displayText(windows.UTF16ToString(row.AppName[:]))})
		}
		return found, domain.OK()
	}
	return found, unavailable
}

func skipVolume(string, string, string) bool { return false }

func wholeDisk(string) bool { return true }

// driveNames lists the drive letters in use, such as "C:".
func driveNames() []string {
	letters, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var names []string
	for i := range 26 {
		if letters&(1<<i) != 0 {
			names = append(names, string(rune('A'+i))+":")
		}
	}
	return names
}
