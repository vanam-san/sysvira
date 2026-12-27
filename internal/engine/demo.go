package engine

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/vanam-san/sysvira/internal/alerts"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/events"
	"github.com/vanam-san/sysvira/internal/inventory"
	"github.com/vanam-san/sysvira/internal/monitor"
	"github.com/vanam-san/sysvira/internal/sockets"
)

// Demo is a collector with invented data. The apps label it "Sample data". It
// keeps screenshots and tests free of anyone's real details. Addresses come
// from the ranges reserved for documentation.
type Demo struct {
	start time.Time
	mu    sync.Mutex
	busy  []float64
	total float64
}

func NewDemo() *Demo { return &Demo{start: time.Now().Add(-10 * time.Minute)} }

const demoCores = 8

func (d *Demo) seconds() float64 { return time.Since(d.start).Seconds() }

// wave is a smooth, repeatable signal between low and high.
func wave(t, low, high, speed, shift float64) float64 {
	value := 0.5 + 0.28*math.Sin(t*speed+shift) + 0.14*math.Sin(t*speed*2.7+shift*1.9) + 0.08*math.Sin(t*speed*6.1+shift*3.3)
	return low + (high-low)*min(max(value, 0), 1)
}

func (d *Demo) Metrics(context.Context) monitor.Metrics {
	d.mu.Lock()
	defer d.mu.Unlock()
	t := d.seconds()
	if d.busy == nil {
		d.busy = make([]float64, demoCores)
	}
	d.total += 100
	m := monitor.Metrics{CPUValid: true, Cores: map[string]monitor.CPUTimes{}, Total: 32 << 30, Cached: 9 << 30, Load: []float64{2.31, 1.98, 1.74}, Statuses: map[string]domain.Status{"cpu": domain.OK(), "cores": domain.OK(), "memory": domain.OK(), "swap": domain.OK()}}
	sum := 0.0
	for i := range demoCores {
		d.busy[i] += wave(t, 4, 78, 0.11+float64(i)*0.013, float64(i)*1.3)
		name := fmt.Sprintf("cpu%d", i)
		m.CoreNames = append(m.CoreNames, name)
		m.Cores[name] = monitor.NewCPUTimes(d.total, d.total-d.busy[i])
		sum += d.busy[i]
	}
	m.CPU = monitor.NewCPUTimes(d.total*demoCores, d.total*demoCores-sum)
	m.MemoryPct = wave(t, 56, 66, 0.03, 1)
	m.Used = uint64(m.MemoryPct / 100 * float64(m.Total))
	m.Swap = monitor.Usage{Used: 512 << 20, Total: 8 << 30, Available: true}
	return m
}

// counter grows at a varying rate, like a real byte counter.
func counter(t, mean, speed, shift float64) uint64 {
	return uint64(mean * (t + 0.6/speed*(1-math.Cos(t*speed+shift)) + 0.1/speed*(1-math.Cos(t*speed*3.1+shift))))
}

func (d *Demo) Host(context.Context) monitor.Host {
	t := d.seconds()
	ok := domain.OK()
	volume := func(name, kind string, used, total uint64, inodes float64) monitor.Volume {
		return monitor.Volume{Name: name, Type: kind, Usage: monitor.Usage{Used: used << 30, Total: total << 30, Available: true}, Inodes: &inodes, Status: ok}
	}
	return monitor.Host{
		Name: "sample-pc", OS: "Sample OS 26.04", Version: "7.0.0-sample", Arch: "amd64", Uptime: 76*time.Hour + 24*time.Minute + time.Duration(t)*time.Second, UptimeAvailable: true, At: time.Now(),
		Volumes: []monitor.Volume{volume("/", "ext4", 212, 476, 18), volume("/data", "xfs", 1702, 1863, 7), volume("/home", "ext4", 318, 931, 24)},
		Disk:    []monitor.Counters{{Name: "nvme0n1", In: counter(t, 9.4e6, 0.21, 0), Out: counter(t, 3.1e6, 0.17, 2)}, {Name: "sda", In: counter(t, 6e5, 0.09, 1), Out: counter(t, 1.2e6, 0.12, 3)}},
		Network: []monitor.Counters{{Name: "eth0", In: counter(t, 3.6e6, 0.16, 0.5), Out: counter(t, 4.2e5, 0.19, 1.5)}, {Name: "wlan0", In: counter(t, 5e4, 0.2, 1), Out: counter(t, 1.4e4, 0.2, 2)}},
		Interfaces: []monitor.Interface{
			{Name: "eth0", Up: true, Addresses: []string{"192.0.2.10/24", "2001:db8::10/64"}},
			{Name: "lo", Up: true, Loopback: true, Addresses: []string{"127.0.0.1/8", "::1/128"}},
			{Name: "wlan0", Up: true, Addresses: []string{"192.0.2.44/24"}, Drops: 12},
		},
		Statuses: map[string]domain.Status{"network": ok, "disk": ok, "volumes": ok, "uptime": ok},
	}
}

var demoProcesses = []struct {
	pid, parent int32
	name, user  string
	cpu         float64 // percent of one core
	memory      uint64  // MiB
	threads     int32
	io          float64
}{
	{1, 0, "systemd", "root", 0.3, 14, 1, 0}, {412, 1, "journald", "root", 0.6, 48, 1, 9e3}, {530, 1, "networkd", "network", 0.2, 11, 1, 0},
	{688, 1, "sshd", "root", 0, 8, 1, 0}, {702, 1, "dockerd", "root", 3.1, 126, 24, 4e4}, {1190, 702, "containerd", "root", 1.4, 74, 18, 1e4},
	{1204, 1, "desktop-shell", "sam", 9, 412, 22, 3e3}, {4312, 1204, "code-editor", "sam", 42, 1130, 41, 2.2e6}, {4388, 4312, "language-server", "sam", 31, 684, 17, 6e4},
	{4391, 4312, "terminal-host", "sam", 1.1, 62, 6, 0}, {4502, 4391, "zsh", "sam", 0, 9, 1, 0}, {4977, 4502, "build-runner", "sam", 118, 922, 12, 6.4e6},
	{5120, 1204, "web-browser", "sam", 36, 2210, 88, 3.1e5}, {5188, 5120, "browser-tab", "sam", 14, 604, 21, 0}, {5190, 5120, "browser-tab", "sam", 6, 388, 19, 0}, {5194, 5120, "browser-gpu", "sam", 11, 256, 14, 0},
	{2988, 1, "postgres", "postgres", 4.2, 188, 9, 5.1e5}, {2996, 2988, "postgres-writer", "postgres", 1.2, 40, 1, 2.4e5}, {3301, 1, "redis-server", "redis", 1.6, 54, 5, 1e3},
	{6010, 1204, "music-player", "sam", 5, 318, 26, 2e4}, {6120, 1204, "chat-client", "sam", 7, 512, 32, 1e4}, {6411, 1204, "file-manager", "sam", 0.4, 96, 8, 0},
	{6630, 1, "backup-agent", "root", 12, 142, 7, 4.8e6}, {6702, 1, "update-checker", "root", 0, 33, 3, 0}, {7050, 1204, "sysvira-desktop", "sam", 3.2, 121, 16, 0},
}

func (d *Demo) Processes(context.Context) monitor.Processes {
	t := d.seconds()
	result := monitor.Processes{Ready: true, At: time.Now(), Status: domain.OK()}
	for i, p := range demoProcesses {
		shift := float64(i) * 0.7
		result.Rows = append(result.Rows, monitor.Process{
			PID: p.pid, Parent: p.parent, Name: p.name, User: p.user, State: map[bool]string{true: "running", false: "sleeping"}[p.cpu > 5], Threads: p.threads,
			Bytes: uint64(float64(p.memory<<20) * wave(t, 0.94, 1.06, 0.05, shift)), MemoryAvailable: true, Started: d.start.UnixMilli() - int64(10_000-p.pid)*100,
			CPUTime: 100 + float64(counter(t, p.cpu*1e4, 0.3, shift))/1e6, CPUTimeAvailable: true, Read: counter(t, p.io*0.7, 0.2, shift), Written: counter(t, p.io*0.3, 0.2, shift), IOAvailable: true,
		})
	}
	result.Count = len(result.Rows)
	return result
}

func (d *Demo) Hardware(context.Context) monitor.Hardware {
	t := d.seconds()
	return monitor.Hardware{
		Battery:  monitor.Battery{Present: true, Percent: domain.Ptr(82.0), PluggedIn: true, Status: domain.OK()},
		Sensors:  []monitor.Sensor{{Name: "CPU package", Kind: "temperature", Value: math.Round(wave(t, 46, 68, 0.1, 0)), High: 95}, {Name: "NVMe drive", Kind: "temperature", Value: math.Round(wave(t, 38, 44, 0.05, 1)), High: 84}, {Name: "Case fan", Kind: "fan", Value: math.Round(wave(t, 820, 1100, 0.04, 2))}},
		GPUs:     []monitor.GPU{{Name: "Sample GPU 8 GB", Percent: domain.Ptr(math.Round(wave(t, 4, 46, 0.12, 2))), Memory: &domain.Usage{Used: 1900 << 20, Total: 8 << 30}, Temperature: domain.Ptr(math.Round(wave(t, 44, 58, 0.08, 1))), Watts: domain.Ptr(38.0)}},
		WiFi:     []monitor.WiFi{{Interface: "wlan0", SSID: "Sample Wi-Fi", Signal: 78, RxMbps: 866, TxMbps: 780}},
		Statuses: map[string]domain.Status{"sensors": domain.OK(), "gpu": domain.OK(), "wifi": domain.OK()},
	}
}

func (d *Demo) Sockets(_ context.Context, owner sockets.Owner) sockets.List {
	list := sockets.List{Status: domain.OK()}
	add := func(protocol, local string, port uint32, remote string, remotePort uint32, state string, pid int32) {
		name, user := owner(pid)
		list.Rows = append(list.Rows, sockets.Socket{Protocol: protocol, LocalIP: local, LocalPort: port, RemoteIP: remote, RemotePort: remotePort, State: state, PID: pid, Process: name, User: user})
	}
	add("tcp", "0.0.0.0", 22, "", 0, "listening", 688)
	add("tcp", "127.0.0.1", 5432, "", 0, "listening", 2988)
	add("tcp", "127.0.0.1", 6379, "", 0, "listening", 3301)
	if d.seconds() > 612 {
		add("tcp", "0.0.0.0", 8080, "", 0, "listening", 4977)
	}
	add("udp", "0.0.0.0", 5353, "", 0, "open", 530)
	for i := range uint32(9) {
		add("tcp", "192.0.2.10", 52100+i*7, fmt.Sprintf("198.51.100.%d", 7+i*11), 443, "established", []int32{5120, 5188, 6120, 6010}[i%4])
	}
	add("tcp6", "2001:db8::10", 41822, "2001:db8:ffff::25", 443, "established", 4312)
	add("tcp", "127.0.0.1", 48210, "127.0.0.1", 5432, "established", 4977)
	add("tcp", "192.0.2.10", 50990, "203.0.113.80", 443, "close wait", 6702)
	return list
}

// Traffic grows for every sample connection, so apps have network use.
func (d *Demo) Traffic(ctx context.Context) (sockets.Traffic, domain.Status) {
	t := d.seconds()
	result := sockets.Traffic{}
	for i, row := range d.Sockets(ctx, func(int32) (string, string) { return "", "" }).Rows {
		if id, ok := row.Endpoints(); ok && row.RemoteIP != "" {
			shift := float64(i)
			result[id] = sockets.Bytes{In: counter(t, 3.1e5, 0.16, shift), Out: counter(t, 4e4, 0.2, shift), Cookie: 1}
		}
	}
	return result, domain.OK()
}

func (d *Demo) Services(context.Context) inventory.Group { return d.items().Services }

func (d *Demo) Inventory(context.Context) inventory.Inventory { return d.items() }

func (d *Demo) items() inventory.Inventory {
	next := time.Now().Truncate(time.Hour).Add(4 * time.Hour).UnixMilli()
	group := func(items ...inventory.Item) inventory.Group {
		return inventory.Group{Items: items, Status: domain.OK()}
	}
	return inventory.Inventory{
		Startup: group(
			inventory.Item{ID: "s1", Name: "Chat client", State: "enabled", Start: "At sign-in", Detail: "Current user"},
			inventory.Item{ID: "s2", Name: "Cloud sync", State: "enabled", Start: "At sign-in", Detail: "Current user"},
			inventory.Item{ID: "s3", Name: "Music player", State: "disabled", Start: "At sign-in", Detail: "Current user"},
			inventory.Item{ID: "s4", Name: "Update notifier", State: "enabled", Start: "At sign-in", Detail: "All users"}),
		Services: group(
			inventory.Item{ID: "backup", Name: "backup-agent", State: "running", Start: "enabled", Detail: "Sample backup service"},
			inventory.Item{ID: "docker", Name: "docker", State: "running", Start: "enabled", Detail: "Container engine"},
			inventory.Item{ID: "network", Name: "networkd", State: "running", Start: "enabled", Detail: "Network configuration"},
			inventory.Item{ID: "postgres", Name: "postgresql", State: "running", Start: "enabled", Detail: "Database server"},
			inventory.Item{ID: "print", Name: "printing", State: "stopped", Start: "disabled", Detail: "Print spooler"},
			inventory.Item{ID: "report", Name: "report-export", State: "failed", Start: "enabled", Detail: "Nightly report export"},
			inventory.Item{ID: "ssh", Name: "ssh", State: "running", Start: "enabled", Detail: "Secure shell server"}),
		Tasks: group(
			inventory.Item{ID: "t1", Name: "database-dump", State: "scheduled", Start: "Timer", Detail: "Runs database-dump.service", Next: next},
			inventory.Item{ID: "t2", Name: "disk-trim", State: "scheduled", Start: "Timer", Detail: "Runs disk-trim.service", Next: next + 86_400_000}),
	}
}

func (d *Demo) Health(context.Context) ([]monitor.DiskHealth, domain.Status) {
	return []monitor.DiskHealth{{Name: "Sample NVMe", Kind: "SSD", Size: 1 << 40, Health: "healthy"}, {Name: "Sample archive disk", Kind: "HDD", Size: 2 << 40, Health: "warning"}}, domain.OK()
}

func (d *Demo) Containers(context.Context) ([]monitor.Container, domain.Status) {
	return []monitor.Container{{ID: "a1", Name: "web", Image: "nginx:stable", State: "running", CPU: "0.4%", Memory: "24MiB / 31GiB"}, {ID: "b2", Name: "queue", Image: "redis:8", State: "running", CPU: "1.1%", Memory: "61MiB / 31GiB"}, {ID: "c3", Name: "old-api", Image: "sample/api:1", State: "exited"}}, domain.OK()
}

func (d *Demo) Inspect(_ context.Context, pid int32, _ int64) monitor.Inspection {
	for _, p := range demoProcesses {
		if p.pid != pid {
			continue
		}
		result := monitor.Inspection{Available: true, Executable: "/usr/bin/" + p.name, ThreadStatus: domain.OK(), FileStatus: domain.OK(), OpenFileCount: domain.Ptr(p.threads * 3),
			Files: []string{"/home/sam/Projects/app/src/main.ts", "/home/sam/.cache/" + p.name + "/index.db", "/usr/lib/libsample.so"}, Limits: []monitor.Limit{{Name: "open files", Soft: "1024", Hard: "524288"}, {Name: "processes", Soft: "127000", Hard: "127000"}}}
		for i := range p.threads {
			result.Threads = append(result.Threads, monitor.Thread{ID: pid + i, Name: strings.TrimSuffix(p.name, "-server"), CPUTime: domain.Ptr(math.Round(p.cpu*float64(40-i)) / 10)})
		}
		return result
	}
	return monitor.Inspection{}
}

func (d *Demo) CommandLine(_ context.Context, pid int32, _ int64) (string, domain.Status) {
	for _, p := range demoProcesses {
		if p.pid == pid {
			return "/usr/bin/" + p.name + " --sample", domain.OK()
		}
	}
	return "", domain.Status{State: domain.Unavailable, Detail: "The process has exited."}
}

func (d *Demo) WhoUses(context.Context, string) ([]monitor.FileUser, domain.Status) {
	return []monitor.FileUser{{PID: 4312, Name: "code-editor"}, {PID: 4388, Name: "language-server"}}, domain.OK()
}

func (d *Demo) Watch(_ context.Context, hooks events.Hooks) {
	for _, name := range []string{"services", "power", "sessions", "devices", "memory"} {
		hooks.Report(name, domain.OK())
	}
	hooks.Report("log", domain.Status{State: domain.Permission, Detail: "Only your own log entries are shown. Reading all of them needs membership of the systemd-journal group."})
	now := time.Now()
	for _, e := range []struct {
		ago                                   time.Duration
		severity                              domain.Severity
		category, source, kind, title, detail string
		pid                                   int32
	}{
		{26 * time.Hour, domain.Info, "Power", "logind", "power", "Computer woke up", "", 0},
		{25 * time.Hour, domain.Info, "Storage", "Sysvira", "drive", "/media/backup was disconnected", "", 0},
		{7 * time.Hour, domain.Warning, "Services", "Sysvira", "service", "report-export is now failed", "Nightly report export", 0},
		{3 * time.Hour, domain.Critical, "Memory", "kernel", "system", "The system ran out of memory", "The kernel ended a process to free memory", 0},
		{2 * time.Hour, domain.Warning, "Memory", "kernel", "system", "Memory pressure is high", "Programs waited for memory 31% of the last 10 seconds", 0},
		{96 * time.Minute, domain.Info, "Sessions", "logind", "session", "Screen unlocked", "", 0},
		{71 * time.Minute, domain.Info, "Devices", "kernel", "device", "Sample Keyboard connected", "", 0},
		{48 * time.Minute, domain.Warning, "System log", "journal", "system", "backup-agent reported a problem", "Upload was slow and will be retried", 6630},
		{33 * time.Minute, domain.Warning, "Performance", "Sysvira", "high_cpu", "CPU use is high", "Above 90% for 1 min. Highest: build-runner", 0},
		{29 * time.Minute, domain.Info, "Performance", "Sysvira", "high_cpu", "CPU use is back to normal", "Now 41%", 0},
		{21 * time.Minute, domain.Info, "Network", "Sysvira", "network", "wlan0 connected", "", 0},
		{12 * time.Minute, domain.Info, "Power", "Sysvira", "power", "Charger connected", "", 0},
		{6 * time.Minute, domain.Info, "Processes", "Sysvira", "process", "build-runner started", "PID 4977, user sam", 4977},
	} {
		hooks.Emit(domain.Event{Time: now.Add(-e.ago).UnixMilli(), Severity: e.severity, Category: e.category, Source: e.source, Kind: e.kind, Title: e.title, Detail: e.detail, PID: e.pid})
	}
}

// past invents the history before the app started, so charts aren't empty.
func (d *Demo) past() Series {
	s := Series{Times: []int64{}, CPU: []*float64{}, Memory: []*float64{}, GPU: []*float64{}, Down: []*float64{}, Up: []*float64{}, Read: []*float64{}, Write: []*float64{}}
	now := d.seconds()
	for t := now - 540; t < now-1; t += 2 {
		cpu := 0.0
		for i := range demoCores {
			cpu += wave(t, 4, 78, 0.11+float64(i)*0.013, float64(i)*1.3) / demoCores
		}
		rate := func(parts ...float64) *float64 {
			total := 0.0
			for i := 0; i < len(parts); i += 3 {
				total += float64(counter(t+2, parts[i], parts[i+1], parts[i+2])) - float64(counter(t, parts[i], parts[i+1], parts[i+2]))
			}
			return domain.Ptr(max(total/2, 0))
		}
		s.Times = append(s.Times, d.start.Add(time.Duration(t*float64(time.Second))).UnixMilli())
		s.CPU = append(s.CPU, domain.Ptr(cpu))
		s.Memory = append(s.Memory, domain.Ptr(wave(t, 56, 66, 0.03, 1)))
		s.GPU = append(s.GPU, domain.Ptr(math.Round(wave(t, 4, 46, 0.12, 2))))
		s.Down, s.Up = append(s.Down, rate(3.6e6, 0.16, 0.5, 5e4, 0.2, 1)), append(s.Up, rate(4.2e5, 0.19, 1.5, 1.4e4, 0.2, 2))
		s.Read, s.Write = append(s.Read, rate(9.4e6, 0.21, 0, 6e5, 0.09, 1)), append(s.Write, rate(3.1e6, 0.17, 2, 1.2e6, 0.12, 3))
	}
	return s
}

// pastAlerts adds an acknowledged and a resolved alert to the live ones.
func (d *Demo) pastAlerts(tracker *alerts.Tracker) {
	ago := func(minutes int) int64 { return time.Now().Add(-time.Duration(minutes) * time.Minute).UnixMilli() }
	tracker.Add(alerts.Alert{Kind: "high_cpu", Target: "CPU", Severity: domain.Warning, Title: "CPU use is high", Detail: "Above 90% for 1 min. Highest: build-runner", State: alerts.Resolved, Started: ago(33), Resolved: ago(29),
		Steps: []alerts.Step{{Time: ago(33), What: "opened", Note: "Above 90% for 1 min. Highest: build-runner"}, {Time: ago(29), What: "resolved", Note: "Now 41%"}}})
	tracker.Add(alerts.Alert{Kind: "service", Target: "report", Severity: domain.Warning, Title: "report-export failed", Detail: "Nightly report export", State: alerts.Acknowledged, Started: ago(420), Acknowledged: ago(60), Note: "Waiting for the export folder", Reminded: ago(60),
		Steps: []alerts.Step{{Time: ago(420), What: "opened", Note: "Nightly report export"}, {Time: ago(60), What: "acknowledged", Note: "Waiting for the export folder"}}})
}
