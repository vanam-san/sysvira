package monitor

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/shirou/gopsutil/v4/host"

	"github.com/vanam-san/sysvira/internal/domain"
)

const (
	hasLoad = true
	// Linux reports process times in USER_HZ, which is 100 on every supported architecture.
	ticksPerSecond = 100
)

var (
	users    sync.Map
	pageSize = uint64(os.Getpagesize())
)

func userName(uid uint32) string {
	if name, ok := users.Load(uid); ok {
		return name.(string)
	}
	id := strconv.FormatUint(uint64(uid), 10)
	name := id
	if entry, err := user.LookupId(id); err == nil {
		name = entry.Username
	}
	users.Store(uid, name)
	return name
}

type procStat struct {
	name, state string
	parent      int32
	threads     int32
	cpu         float64
	start       uint64
	rss         uint64
}

// parseStat reads /proc/PID/stat. The name can contain spaces and brackets, so
// fields are counted from the last closing bracket.
func parseStat(data []byte) (procStat, error) {
	open, end := bytes.IndexByte(data, '('), bytes.LastIndexByte(data, ')')
	if open < 0 || end < open || end+2 > len(data) {
		return procStat{}, errors.New("malformed stat")
	}
	fields := strings.Fields(string(data[end+1:]))
	if len(fields) < 22 {
		return procStat{}, errors.New("short stat")
	}
	number := func(i int) uint64 { n, _ := strconv.ParseUint(fields[i], 10, 64); return n }
	return procStat{
		name: string(data[open+1 : end]), state: fields[0], parent: int32(number(1)), threads: int32(number(17)),
		cpu: float64(number(11)+number(12)) / ticksPerSecond, start: number(19), rss: number(21) * pageSize,
	}, nil
}

var states = map[string]string{"R": "running", "S": "sleeping", "D": "waiting", "Z": "zombie", "T": "stopped", "t": "traced", "I": "idle"}

func listProcesses(ctx context.Context) ([]Process, error) {
	boot, err := host.BootTimeWithContext(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	rows := make([]Process, 0, len(entries))
	for _, entry := range entries {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		pid, err := strconv.ParseInt(entry.Name(), 10, 32)
		if err != nil {
			continue
		}
		dir := "/proc/" + entry.Name()
		data, err := os.ReadFile(dir + "/stat")
		if err != nil {
			continue
		}
		stat, err := parseStat(data)
		if err != nil {
			continue
		}
		row := Process{
			PID: int32(pid), Parent: stat.parent, Name: stat.name, State: states[stat.state], Threads: stat.threads,
			Bytes: stat.rss, MemoryAvailable: true, CPUTime: stat.cpu, CPUTimeAvailable: true,
			Started: int64(boot)*1000 + int64(stat.start)*1000/ticksPerSecond,
		}
		// The kernel cuts names to 15 bytes. The program path restores longer ones.
		if len(stat.name) == 15 {
			if target, err := os.Readlink(dir + "/exe"); err == nil && strings.HasPrefix(filepath.Base(target), stat.name) {
				row.Name = strings.TrimSuffix(filepath.Base(target), " (deleted)")
			}
		}
		if info, err := os.Stat(dir); err == nil {
			if sys, ok := info.Sys().(*syscall.Stat_t); ok {
				row.User = userName(sys.Uid)
			}
		}
		if data, err := os.ReadFile(dir + "/io"); err == nil {
			row.IOAvailable = true
			for line := range strings.Lines(string(data)) {
				key, value, _ := strings.Cut(strings.TrimSpace(line), ": ")
				n, _ := strconv.ParseUint(value, 10, 64)
				switch key {
				case "read_bytes":
					row.Read = n
				case "write_bytes":
					row.Written = n
				}
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func readThreads(_ context.Context, pid int32) ([]Thread, error) {
	base := "/proc/" + strconv.Itoa(int(pid)) + "/task"
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil, err
	}
	var threads []Thread
	for _, entry := range entries {
		data, err := os.ReadFile(base + "/" + entry.Name() + "/stat")
		if err != nil {
			continue
		}
		if stat, err := parseStat(data); err == nil {
			id, _ := strconv.Atoi(entry.Name())
			threads = append(threads, Thread{ID: int32(id), Name: domain.Clean(stat.name), CPUTime: domain.Ptr(stat.cpu)})
		}
	}
	return threads, nil
}

func fdTargets(pid int32) ([]string, error) {
	base := "/proc/" + strconv.Itoa(int(pid)) + "/fd"
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil, err
	}
	var targets []string
	for _, entry := range entries {
		if target, err := os.Readlink(base + "/" + entry.Name()); err == nil && strings.HasPrefix(target, "/") {
			targets = append(targets, target)
		}
	}
	return targets, nil
}

func openFiles(pid int32) ([]string, error) {
	targets, err := fdTargets(pid)
	seen := map[string]bool{}
	var files []string
	for _, target := range targets {
		if !seen[target] {
			seen[target] = true
			files = append(files, domain.Clean(target))
		}
	}
	sort.Strings(files)
	return files, err
}

func readLimits(pid int32) []Limit {
	limits := []Limit{}
	data, err := os.ReadFile("/proc/" + strconv.Itoa(int(pid)) + "/limits")
	if err != nil {
		return limits
	}
	for line := range strings.Lines(string(data)) {
		for _, name := range []string{"Max open files", "Max processes", "Max locked memory", "Max stack size"} {
			if rest, ok := strings.CutPrefix(line, name); ok {
				if fields := strings.Fields(rest); len(fields) >= 2 {
					limits = append(limits, Limit{strings.TrimPrefix(name, "Max "), fields[0], fields[1]})
				}
			}
		}
	}
	return limits
}

// WhoUses finds processes with the file open or mapped. Processes owned by
// other accounts can't be checked without extra rights.
func WhoUses(ctx context.Context, path string) ([]FileUser, domain.Status) {
	found := []FileUser{}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return found, domain.StatusOf(err, "this file")
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return found, domain.StatusOf(err, "processes")
	}
	denied := 0
	for _, entry := range entries {
		pid, err := strconv.ParseInt(entry.Name(), 10, 32)
		if err != nil || ctx.Err() != nil {
			continue
		}
		targets, err := fdTargets(int32(pid))
		if errors.Is(err, fs.ErrPermission) {
			denied++
			continue
		}
		if maps, err := os.ReadFile("/proc/" + entry.Name() + "/maps"); err == nil && strings.Contains(string(maps), " "+real+"\n") {
			targets = append(targets, real)
		}
		for _, target := range targets {
			if target == real {
				name, _ := os.ReadFile("/proc/" + entry.Name() + "/comm")
				found = append(found, FileUser{int32(pid), displayText(string(name))})
				break
			}
		}
	}
	if denied > 0 {
		return found, domain.Status{State: domain.Partial, Detail: "Processes owned by other accounts couldn't be checked."}
	}
	return found, domain.OK()
}

func skipVolume(device, _, kind string) bool {
	return strings.HasPrefix(device, "/dev/loop") || kind == "squashfs" || kind == "overlay" || kind == "tmpfs"
}

// wholeDisk leaves out partitions, whose activity is already counted by the disk.
func wholeDisk(name string) bool {
	if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") {
		return false
	}
	_, err := os.Stat("/sys/block/" + name)
	return err == nil
}

// driveNames is empty because Linux reports every disk in one file.
func driveNames() []string { return nil }
