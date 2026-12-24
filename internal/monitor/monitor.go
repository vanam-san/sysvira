// Package monitor collects local system, process and hardware readings.
package monitor

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/process"

	"github.com/vanam-san/sysvira/internal/domain"
)

type CPUTimes struct {
	total float64
	idle  float64
}

type Metrics struct {
	CPU       CPUTimes
	CPUValid  bool
	Used      uint64
	Total     uint64
	Cached    uint64
	MemoryPct float64
	Cores     map[string]CPUTimes
	CoreNames []string
	Swap      Usage
	Load      []float64
	Statuses  map[string]domain.Status
}

type Usage struct {
	Used, Total uint64
	Available   bool
}

func cpuTimes(t cpu.TimesStat) CPUTimes {
	return CPUTimes{
		total: t.User + t.System + t.Idle + t.Nice + t.Iowait + t.Irq + t.Softirq + t.Steal,
		idle:  t.Idle + t.Iowait,
	}
}

func ReadMetrics(ctx context.Context) Metrics {
	sample := Metrics{Statuses: map[string]domain.Status{}}
	times, err := cpu.TimesWithContext(ctx, false)
	if err == nil && len(times) > 0 {
		sample.CPU = cpuTimes(times[0])
		sample.CPUValid = sample.CPU.total > 0
	}
	sample.Statuses["cpu"] = domain.StatusOf(err, "CPU time")
	times, err = cpu.TimesWithContext(ctx, true)
	if err == nil {
		sample.Cores = make(map[string]CPUTimes, len(times))
		for _, core := range times {
			sample.CoreNames = append(sample.CoreNames, core.CPU)
			sample.Cores[core.CPU] = cpuTimes(core)
		}
	}
	sample.Statuses["cores"] = domain.StatusOf(err, "per-core CPU time")
	swap, err := mem.SwapMemoryWithContext(ctx)
	if err == nil && swap != nil {
		sample.Swap = Usage{Used: swap.Used, Total: swap.Total, Available: true}
	}
	sample.Statuses["swap"] = domain.StatusOf(err, "swap")
	memory, err := mem.VirtualMemoryWithContext(ctx)
	if err == nil && memory.Total > 0 {
		sample.Used, sample.Total, sample.Cached = memory.Used, memory.Total, memory.Cached
		sample.MemoryPct = memory.UsedPercent
	}
	sample.Statuses["memory"] = domain.StatusOf(err, "memory")
	if hasLoad {
		if average, err := load.AvgWithContext(ctx); err == nil {
			sample.Load = []float64{average.Load1, average.Load5, average.Load15}
		}
	}
	return sample
}

func CPUPercent(previous, current CPUTimes) (float64, bool) {
	total := current.total - previous.total
	idle := current.idle - previous.idle
	if total <= 0 || idle < 0 || idle > total {
		return 0, false
	}
	return 100 * (total - idle) / total, true
}

type Process struct {
	PID, Parent      int32
	Name             string
	User             string
	State            string
	Threads          int32
	Bytes            uint64
	MemoryAvailable  bool
	Started          int64
	CPUTime          float64
	CPUTimeAvailable bool
	CPU              float64
	CPUAvailable     bool
	Read, Written    uint64
	IOAvailable      bool
	ReadRate         float64
	WriteRate        float64
	RatesAvailable   bool
}

type Processes struct {
	Rows    []Process
	Count   int
	Skipped int
	Ready   bool
	At      time.Time
	Status  domain.Status
}

// ReadProcesses lists running processes. Fields the account can't read stay
// unavailable while the process itself is still listed.
func ReadProcesses(ctx context.Context) Processes {
	rows, err := listProcesses(ctx)
	if err != nil {
		return Processes{Status: domain.StatusOf(err, "processes")}
	}
	result := Processes{Rows: rows, Count: len(rows), Ready: true, At: time.Now(), Status: domain.OK()}
	for i := range rows {
		rows[i].Name = displayText(rows[i].Name)
		rows[i].User = domain.Clean(rows[i].User)
		if !rows[i].MemoryAvailable {
			result.Skipped++
		}
	}
	return result
}

func displayText(value string) string {
	if value = domain.Clean(value); value == "" {
		return "unavailable"
	}
	return value
}

// CalculateCPU fills CPU and I/O rates from the previous sample. A reused PID
// is recognised by its start time and treated as a new process.
func (current *Processes) CalculateCPU(previous Processes) {
	elapsed := current.At.Sub(previous.At).Seconds()
	if elapsed <= 0 || !previous.Ready {
		return
	}
	byPID := make(map[int32]Process, len(previous.Rows))
	for _, row := range previous.Rows {
		byPID[row.PID] = row
	}
	for i := range current.Rows {
		row := &current.Rows[i]
		before := byPID[row.PID]
		if row.Started <= 0 || row.Started != before.Started {
			continue
		}
		if row.CPUTimeAvailable && before.CPUTimeAvailable && row.CPUTime >= before.CPUTime {
			row.CPU = 100 * (row.CPUTime - before.CPUTime) / elapsed
			row.CPUAvailable = true
		}
		if row.IOAvailable && before.IOAvailable && row.Read >= before.Read && row.Written >= before.Written {
			row.ReadRate = float64(row.Read-before.Read) / elapsed
			row.WriteRate = float64(row.Written-before.Written) / elapsed
			row.RatesAvailable = true
		}
	}
}

func FilterProcesses(rows []Process, query string, byCPU bool) []Process {
	query = strings.ToLower(strings.TrimSpace(query))
	matches := make([]Process, 0, len(rows))
	for _, row := range rows {
		if query == "" || strings.Contains(strings.ToLower(row.Name), query) || strings.Contains(strconv.FormatInt(int64(row.PID), 10), query) {
			matches = append(matches, row)
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		if byCPU {
			if a.CPUAvailable != b.CPUAvailable {
				return a.CPUAvailable
			}
			if a.CPU != b.CPU {
				return a.CPU > b.CPU
			}
		} else {
			if a.MemoryAvailable != b.MemoryAvailable {
				return a.MemoryAvailable
			}
			if a.Bytes != b.Bytes {
				return a.Bytes > b.Bytes
			}
		}
		return a.PID < b.PID
	})
	return matches
}

type Detail struct {
	Available                         bool
	Parent, User, Executable, Command string
}

func ReadDetail(ctx context.Context, row Process) Detail {
	p, err := process.NewProcessWithContext(ctx, row.PID)
	if err != nil {
		return Detail{}
	}
	parent, parentErr := p.PpidWithContext(ctx)
	user, _ := p.UsernameWithContext(ctx)
	executable, _ := p.ExeWithContext(ctx)
	command, _ := p.CmdlineWithContext(ctx)
	if !sameProcess(ctx, p, row.Started) {
		return Detail{}
	}
	result := Detail{Available: true, Parent: "unavailable", User: displayText(user), Executable: displayText(executable), Command: displayText(command)}
	if parentErr == nil {
		result.Parent = strconv.FormatInt(int64(parent), 10)
	}
	return result
}

// sameProcess guards against a PID reused since the row was collected. The
// sources round start times differently, so two seconds of drift is allowed.
func sameProcess(ctx context.Context, p *process.Process, started int64) bool {
	if started == 0 {
		return true
	}
	actual, err := p.CreateTimeWithContext(ctx)
	if err != nil {
		return false
	}
	difference := actual - started
	return difference > -2000 && difference < 2000
}

type Thread struct {
	ID      int32    `json:"id"`
	Name    string   `json:"name"`
	CPUTime *float64 `json:"cpuTime"`
}

// Inspection is the detail panel for one process. The command line is left out
// because it can hold secrets; callers request it separately.
type Inspection struct {
	Available     bool          `json:"available"`
	Executable    string        `json:"executable"`
	Threads       []Thread      `json:"threads"`
	ThreadStatus  domain.Status `json:"threadStatus"`
	Files         []string      `json:"files"`
	FileStatus    domain.Status `json:"fileStatus"`
	Limits        []Limit       `json:"limits"`
	OpenFileCount *int32        `json:"openFileCount"`
}

type Limit struct {
	Name string `json:"name"`
	Soft string `json:"soft"`
	Hard string `json:"hard"`
}

const maxDetailRows = 500

func Inspect(ctx context.Context, pid int32, started int64) Inspection {
	p, err := process.NewProcessWithContext(ctx, pid)
	if err != nil || !sameProcess(ctx, p, started) {
		return Inspection{}
	}
	result := Inspection{Available: true, Threads: []Thread{}, Files: []string{}, Limits: readLimits(pid)}
	if executable, err := p.ExeWithContext(ctx); err == nil {
		result.Executable = domain.Clean(executable)
	}
	threads, err := readThreads(ctx, pid)
	result.ThreadStatus = domain.StatusOf(err, "threads")
	result.Threads = append(result.Threads, threads[:min(len(threads), maxDetailRows)]...)
	files, err := openFiles(pid)
	result.FileStatus = domain.StatusOf(err, "open files")
	result.Files = append(result.Files, files[:min(len(files), maxDetailRows)]...)
	if count, err := p.NumFDsWithContext(ctx); err == nil {
		result.OpenFileCount = &count
	}
	return result
}

// CommandLine returns a process's arguments. Only call it when the user asks.
func CommandLine(ctx context.Context, pid int32, started int64) (string, domain.Status) {
	p, err := process.NewProcessWithContext(ctx, pid)
	if err != nil || !sameProcess(ctx, p, started) {
		return "", domain.Status{State: domain.Unavailable, Detail: "The process has exited."}
	}
	command, err := p.CmdlineWithContext(ctx)
	return domain.Clean(command), domain.StatusOf(err, "the command line")
}

// FileUser is a process that has a file open.
type FileUser struct {
	PID  int32  `json:"pid"`
	Name string `json:"name"`
}

// NewCPUTimes builds a counter sample for fake collectors.
func NewCPUTimes(total, idle float64) CPUTimes { return CPUTimes{total: total, idle: idle} }
