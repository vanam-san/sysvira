// Package engine samples the computer in the background and prepares the views
// used by the desktop app, the terminal app and the command line.
package engine

import (
	"context"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/vanam-san/sysvira/internal/alerts"
	"github.com/vanam-san/sysvira/internal/apps"
	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/disk"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/events"
	"github.com/vanam-san/sysvira/internal/inventory"
	"github.com/vanam-san/sysvira/internal/monitor"
	"github.com/vanam-san/sysvira/internal/sockets"
)

const (
	historySize        = 1800
	processHistorySize = 60
	hostEvery          = 2 * time.Second
	processesEvery     = 3 * time.Second
	hardwareEvery      = 5 * time.Second
	socketsEvery       = 5 * time.Second
	foldersEvery       = 10 * time.Minute
	saveEvery          = time.Minute
	alertsEvery        = 5 * time.Second
)

type Options struct {
	Settings  config.Settings
	Collector Collector
	// DataDir holds saved events and scans. Empty keeps them in memory only.
	DataDir string
	// OnEvent is called for every recorded event. notify is true when the
	// user's rules ask for a desktop notification.
	OnEvent func(event domain.Event, notify bool)
	// ByApp also measures network traffic for each connection. On Windows that
	// needs an administrator and turns on a counter for each connection.
	ByApp bool
}

type Engine struct {
	collector Collector
	onEvent   func(domain.Event, bool)
	store     *events.Store
	alerts    *alerts.Tracker
	dataDir   string
	resolver  sockets.Resolver
	history   sockets.History
	services  chan struct{}
	byApp     bool
	meter     sockets.Meter

	mu        sync.RWMutex
	settings  config.Settings
	metrics   monitor.Metrics
	cpu       *float64
	cores     []*float64
	host      monitor.Host
	disks     []monitor.Counters
	networks  []monitor.Counters
	hardware  monitor.Hardware
	processes monitor.Processes
	perPID    map[int32]*processHistory
	sockets   sockets.List
	traffic   domain.Status
	sources   map[string]domain.Status
	series    Series
	seeded    bool // sample history is waiting for the first complete live sample

	detectMu sync.Mutex
	detector events.Detector

	disk diskJobs
}

type processHistory struct {
	started     int64
	cpu, memory []*float64
}

// Series is recent history. All lists have one value per entry in Times, and
// null marks a missing reading.
type Series struct {
	Times  []int64    `json:"times"`
	CPU    []*float64 `json:"cpu"`
	Memory []*float64 `json:"memory"`
	GPU    []*float64 `json:"gpu"`
	Down   []*float64 `json:"down"`
	Up     []*float64 `json:"up"`
	Read   []*float64 `json:"read"`
	Write  []*float64 `json:"write"`
}

// since returns the part of the history that starts at the given time.
func (s Series) since(at int64) Series {
	i, _ := slices.BinarySearch(s.Times, at)
	return Series{Times: s.Times[i:], CPU: s.CPU[i:], Memory: s.Memory[i:], GPU: s.GPU[i:], Down: s.Down[i:], Up: s.Up[i:], Read: s.Read[i:], Write: s.Write[i:]}
}

func New(options Options) *Engine {
	if options.Collector == nil {
		options.Collector = Live{}
	}
	e := &Engine{
		collector: options.Collector, onEvent: options.OnEvent, dataDir: options.DataDir, settings: options.Settings.Normalize(),
		byApp: options.ByApp, services: make(chan struct{}, 1), perPID: map[int32]*processHistory{}, sources: map[string]domain.Status{},
		sockets: sockets.List{Rows: []sockets.Socket{}},
		series:  Series{Times: []int64{}, CPU: []*float64{}, Memory: []*float64{}, GPU: []*float64{}, Down: []*float64{}, Up: []*float64{}, Read: []*float64{}, Write: []*float64{}},
	}
	path, alertPath := "", ""
	if options.DataDir != "" {
		alertPath = filepath.Join(options.DataDir, "alerts.json")
		path = filepath.Join(options.DataDir, "events.json")
		e.disk.history.Dir = filepath.Join(options.DataDir, "scans")
	}
	e.store = events.NewStore(path, func(event domain.Event) {
		if e.onEvent != nil {
			settings := e.Settings()
			e.onEvent(event, settings.Notifications && settings.Rules[event.Kind].Notify && event.Severity != domain.Info)
		}
	})
	e.alerts = alerts.New(alertPath, e.onAlert)
	e.detector = events.Detector{
		Emit: e.store.Add, Rules: func() map[string]config.Rule { return e.Settings().Rules },
		Alert:   func(s alerts.Signal) { e.alerts.Observe("", s, time.Now()) },
		Present: func(kind string, targets map[string]bool) { e.alerts.Present("", kind, targets, time.Now()) },
	}
	return e
}

// Start begins sampling. Everything stops when ctx ends.
func (e *Engine) Start(ctx context.Context) {
	if demo, ok := e.collector.(*Demo); ok {
		e.series, e.seeded = demo.past(), true
		demo.pastAlerts(e.alerts)
	}
	go e.every(ctx, func() time.Duration { return e.Settings().RefreshInterval }, e.sampleMetrics)
	go e.every(ctx, fixed(hostEvery), e.sampleHost)
	go e.every(ctx, fixed(processesEvery), e.sampleProcesses)
	go e.every(ctx, fixed(hardwareEvery), e.sampleHardware)
	go e.every(ctx, fixed(socketsEvery), e.sampleSockets)
	go e.every(ctx, fixed(foldersEvery), e.sampleFolders)
	go e.every(ctx, fixed(saveEvery), func(context.Context) { e.save() })
	go e.every(ctx, fixed(alertsEvery), func(context.Context) { e.alerts.Tick(time.Now()) })
	go e.watchServices(ctx)
	e.collector.Watch(ctx, events.Hooks{
		Emit: func(event domain.Event) {
			if rule, ok := e.Settings().Rules[event.Kind]; !ok || rule.Enabled {
				e.store.Add(event)
			}
		},
		Changed: func(string) {
			select {
			case e.services <- struct{}{}:
			default:
			}
		},
		Report: e.report,
	})
}

func fixed(interval time.Duration) func() time.Duration {
	return func() time.Duration { return interval }
}

// every runs work immediately and then after each interval. The next wait
// starts when work ends, so a slow collector can't pile up.
func (e *Engine) every(ctx context.Context, interval func() time.Duration, work func(context.Context)) {
	for {
		work(ctx)
		timer := time.NewTimer(interval())
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (e *Engine) report(source string, status domain.Status) {
	e.mu.Lock()
	before, known := e.sources[source]
	e.sources[source] = status
	e.mu.Unlock()
	if !known || before.State == status.State || !e.Settings().Rules["app"].Enabled {
		return
	}
	switch {
	case status.State == domain.Unavailable:
		e.store.Add(domain.Event{Severity: domain.Warning, Category: "Sysvira", Source: "Sysvira", Kind: "app", Title: "A data source stopped: " + source, Detail: status.Detail, Target: source})
	case before.State == domain.Unavailable:
		e.store.Add(domain.Event{Severity: domain.Info, Category: "Sysvira", Source: "Sysvira", Kind: "app", Title: "A data source recovered: " + source, Target: source})
	}
}

// Stop saves the timeline.
func (e *Engine) Stop() { e.save() }

func (e *Engine) save() {
	_ = e.store.Save()
	_ = e.alerts.Save()
}

// onAlert notifies about reminders and tests. A new or worse problem already
// notifies through its event.
func (e *Engine) onAlert(alert alerts.Alert, reason alerts.Reason) {
	test := alert.Kind == "test" && reason == alerts.Opened
	if e.onEvent == nil || reason != alerts.Reminder && !test {
		return
	}
	settings := e.Settings()
	event := domain.Event{Time: time.Now().UnixMilli(), Severity: alert.Severity, Category: "Alerts", Source: "Sysvira", Kind: alert.Kind, Title: alert.Title, Detail: alert.Detail, Target: alert.Target}
	if !test {
		event.Title = "Still open: " + alert.Title
	}
	e.onEvent(event, settings.Notifications && (test || settings.Rules[alert.Kind].Notify))
}

// Alerts returns active alerts first, then resolved ones.
func (e *Engine) Alerts() []alerts.Alert { return e.alerts.List() }

func (e *Engine) Acknowledge(id uint64, note string, again time.Duration) (alerts.Alert, error) {
	return e.alerts.Acknowledge(id, "", note, again, time.Now())
}

// TestAlert opens an alert that ends by itself, to check notifications.
func (e *Engine) TestAlert() alerts.Alert { return e.alerts.Test("", "Sysvira", time.Now()) }

func (e *Engine) Settings() config.Settings {
	e.mu.RLock()
	defer e.mu.RUnlock()
	settings := e.settings
	settings.Rules = maps.Clone(settings.Rules)
	return settings
}

// UpdateSettings validates, applies and saves settings.
func (e *Engine) UpdateSettings(settings config.Settings) (config.Settings, error) {
	settings.Path = e.Settings().Path
	settings = settings.Normalize()
	e.mu.Lock()
	e.settings = settings
	e.mu.Unlock()
	for kind, rule := range settings.Rules {
		if !rule.Enabled {
			e.alerts.Disable("", kind, time.Now())
		}
	}
	if e.dataDir == "" {
		return settings, nil
	}
	return settings, config.Save(settings)
}

func (e *Engine) sampleMetrics(ctx context.Context) {
	now := e.collector.Metrics(ctx)
	if ctx.Err() != nil {
		return
	}
	e.mu.Lock()
	previous := e.metrics
	e.cpu = nil
	if previous.CPUValid && now.CPUValid {
		if percent, ok := monitor.CPUPercent(previous.CPU, now.CPU); ok {
			e.cpu = &percent
		}
	}
	e.cores = make([]*float64, len(now.CoreNames))
	for i, name := range now.CoreNames {
		if before, ok := previous.Cores[name]; ok {
			if percent, ok := monitor.CPUPercent(before, now.Cores[name]); ok {
				e.cores[i] = &percent
			}
		}
	}
	e.metrics = now
	var memory *float64
	if now.Total > 0 {
		memory = domain.Ptr(now.MemoryPct)
	}
	down, up := sum(e.networks)
	read, write := sum(e.disks)
	var gpu *float64
	for _, item := range e.hardware.GPUs {
		if item.Percent != nil && (gpu == nil || *item.Percent > *gpu) {
			gpu = item.Percent
		}
	}
	// Rates need two readings. Without this, sample charts would show a hole.
	if !e.seeded || (e.cpu != nil && gpu != nil && down != nil && read != nil) {
		e.seeded = false
		s := &e.series
		s.Times = push(s.Times, time.Now().UnixMilli(), historySize)
		s.CPU = push(s.CPU, e.cpu, historySize)
		s.Memory = push(s.Memory, memory, historySize)
		s.GPU = push(s.GPU, gpu, historySize)
		s.Down, s.Up = push(s.Down, down, historySize), push(s.Up, up, historySize)
		s.Read, s.Write = push(s.Read, read, historySize), push(s.Write, write, historySize)
	}
	cpu := e.cpu
	topCPU, topMemory := e.busiest()
	e.mu.Unlock()

	e.detectMu.Lock()
	defer e.detectMu.Unlock()
	e.detector.Load("high_cpu", "CPU", cpu, topCPU, time.Now())
	e.detector.Load("high_mem", "Memory", memory, topMemory, time.Now())
}

// push appends to a bounded list, always copying so earlier readers are safe.
func push[T any](list []T, value T, limit int) []T {
	next := make([]T, 0, min(len(list)+1, limit))
	next = append(next, list[max(0, len(list)-limit+1):]...)
	return append(next, value)
}

func sum(rates []monitor.Counters) (in, out *float64) {
	if rates == nil {
		return nil, nil
	}
	var a, b float64
	for _, rate := range rates {
		a += float64(rate.In)
		b += float64(rate.Out)
	}
	return &a, &b
}

func (e *Engine) busiest() (cpu, memory string) {
	var topCPU, topMemory monitor.Process
	for _, row := range e.processes.Rows {
		if row.CPUAvailable && row.CPU > topCPU.CPU {
			topCPU = row
		}
		if row.Bytes > topMemory.Bytes {
			topMemory = row
		}
	}
	return topCPU.Name, topMemory.Name
}

func (e *Engine) sampleHost(ctx context.Context) {
	now := e.collector.Host(ctx)
	if ctx.Err() != nil {
		return
	}
	e.mu.Lock()
	elapsed := now.At.Sub(e.host.At)
	if e.host.At.IsZero() {
		elapsed = 0
	}
	e.disks = monitor.Rates(e.host.Disk, now.Disk, elapsed)
	e.networks = monitor.Rates(external(e.host), external(now), elapsed)
	e.host = now
	e.mu.Unlock()
	e.detectMu.Lock()
	defer e.detectMu.Unlock()
	if now.Statuses["volumes"].State == domain.Available {
		e.detector.Volumes(now.Volumes)
	}
	if len(now.Interfaces) > 0 {
		e.detector.Interfaces(now.Interfaces)
	}
}

// external drops loopback traffic, which never leaves the computer.
func external(host monitor.Host) []monitor.Counters {
	loopback := map[string]bool{}
	for _, item := range host.Interfaces {
		loopback[item.Name] = item.Loopback
	}
	var result []monitor.Counters
	for _, counter := range host.Network {
		if !loopback[domain.Clean(counter.Name)] {
			result = append(result, counter)
		}
	}
	return result
}

func (e *Engine) sampleProcesses(ctx context.Context) {
	now := e.collector.Processes(ctx)
	if ctx.Err() != nil {
		return
	}
	e.mu.Lock()
	now.CalculateCPU(e.processes)
	e.processes = now
	live := make(map[int32]bool, len(now.Rows))
	for _, row := range now.Rows {
		live[row.PID] = true
		h := e.perPID[row.PID]
		if h == nil || h.started != row.Started {
			h = &processHistory{started: row.Started}
			e.perPID[row.PID] = h
		}
		view := e.row(row)
		var memory *float64
		if view.Memory != nil {
			memory = domain.Ptr(float64(*view.Memory))
		}
		h.cpu, h.memory = push(h.cpu, view.CPU, processHistorySize), push(h.memory, memory, processHistorySize)
	}
	if now.Ready {
		for pid := range e.perPID {
			if !live[pid] {
				delete(e.perPID, pid)
			}
		}
	}
	e.mu.Unlock()
	if now.Ready {
		e.detectMu.Lock()
		e.detector.Processes(now.Rows)
		e.detectMu.Unlock()
	}
}

func (e *Engine) sampleHardware(ctx context.Context) {
	now := e.collector.Hardware(ctx)
	if ctx.Err() != nil {
		return
	}
	e.mu.Lock()
	e.hardware = now
	e.mu.Unlock()
	e.detectMu.Lock()
	e.detector.Battery(now.Battery)
	e.detectMu.Unlock()
}

func (e *Engine) sampleSockets(ctx context.Context) {
	e.mu.RLock()
	owners := make(map[int32]monitor.Process, len(e.processes.Rows))
	for _, row := range e.processes.Rows {
		owners[row.PID] = row
	}
	e.mu.RUnlock()
	now := e.collector.Sockets(ctx, func(pid int32) (string, string) { return owners[pid].Name, owners[pid].User })
	if ctx.Err() != nil {
		return
	}
	e.history.Update(now.Rows, time.Now())
	var status domain.Status
	if e.byApp {
		var traffic sockets.Traffic
		if traffic, status = e.collector.Traffic(ctx); status.State == domain.Available {
			e.meter.Update(now.Rows, traffic, time.Now())
		}
	}
	e.mu.Lock()
	e.sockets, e.traffic = now, status
	e.mu.Unlock()
	// Names aren't known until processes were read once.
	if len(owners) > 0 && now.Status.State != domain.Unavailable {
		e.detectMu.Lock()
		e.detector.Ports(now.Rows)
		e.detectMu.Unlock()
	}
}

func (e *Engine) sampleFolders(ctx context.Context) {
	for _, folder := range e.Settings().WatchFolders {
		if size, err := disk.Size(ctx, folder); err == nil {
			e.detectMu.Lock()
			e.detector.Folder(folder, size)
			e.detectMu.Unlock()
		}
	}
}

func (e *Engine) watchServices(ctx context.Context) {
	for {
		group := e.collector.Services(ctx)
		if ctx.Err() != nil {
			return
		}
		e.detectMu.Lock()
		e.detector.Services(group)
		e.detectMu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-e.services:
		}
	}
}

// Apps returns the biggest apps and what the rest use. The status says whether
// network traffic could be measured.
func (e *Engine) Apps(each int) ([]apps.App, domain.Status) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	down, up := sum(e.networks)
	read, write := sum(e.disks)
	totals := apps.Totals{CPU: e.cpu, Network: both(down, up), Disk: both(read, write)}
	if e.metrics.Total > 0 {
		totals.Memory = domain.Ptr(float64(e.metrics.Used))
	}
	measured := e.traffic.State == domain.Available
	return apps.Top(apps.Group(e.processes.Rows, len(e.metrics.CoreNames), e.sockets.Rows, measured), totals, each), e.traffic
}

func both(a, b *float64) *float64 {
	if a == nil || b == nil {
		return nil
	}
	return domain.Ptr(*a + *b)
}

// HostView describes the computer.
type HostView struct {
	Name    string `json:"name"`
	OS      string `json:"os"`
	Version string `json:"version"`
	Arch    string `json:"arch"`
	System  string `json:"system"` // windows or linux
	Uptime  *int64 `json:"uptime"` // seconds
}

type Rate struct {
	Name string `json:"name"`
	In   uint64 `json:"in"`
	Out  uint64 `json:"out"`
}

type VolumeView struct {
	Name     string        `json:"name"`
	Type     string        `json:"type"`
	Usage    domain.Usage  `json:"usage"`
	Inodes   *float64      `json:"inodes"`
	ReadOnly bool          `json:"readOnly"`
	Status   domain.Status `json:"status"`
}

type InterfaceView struct {
	Name      string   `json:"name"`
	Up        bool     `json:"up"`
	Loopback  bool     `json:"loopback"`
	Addresses []string `json:"addresses"`
	Errors    uint64   `json:"errors"`
	Drops     uint64   `json:"drops"`
	Down      *uint64  `json:"down"`
	Upload    *uint64  `json:"upload"`
}

// Overview is one complete snapshot for the main screen.
type Overview struct {
	Ready      bool                     `json:"ready"`
	Time       int64                    `json:"time"`
	Host       HostView                 `json:"host"`
	CPU        *float64                 `json:"cpu"`
	Cores      []*float64               `json:"cores"`
	Load       []float64                `json:"load"`
	Memory     *domain.Usage            `json:"memory"`
	Cached     uint64                   `json:"cached"`
	Swap       *domain.Usage            `json:"swap"`
	Processes  *int                     `json:"processes"`
	Disks      []Rate                   `json:"disks"`
	Networks   []Rate                   `json:"networks"`
	Volumes    []VolumeView             `json:"volumes"`
	Interfaces []InterfaceView          `json:"interfaces"`
	Hardware   monitor.Hardware         `json:"hardware"`
	TopCPU     []ProcessRow             `json:"topCPU"`
	TopMemory  []ProcessRow             `json:"topMemory"`
	Statuses   map[string]domain.Status `json:"statuses"`
	Series     Series                   `json:"series"`
}

// Overview returns current readings with the given minutes of history.
func (e *Engine) Overview(minutes int) Overview {
	e.mu.RLock()
	defer e.mu.RUnlock()
	view := Overview{
		Ready: len(e.series.Times) > 0 && !e.host.At.IsZero(), Time: time.Now().UnixMilli(),
		Host: HostView{Name: e.host.Name, OS: e.host.OS, Version: e.host.Version, Arch: e.host.Arch, System: runtime.GOOS},
		CPU:  e.cpu, Cores: append([]*float64{}, e.cores...), Load: append([]float64{}, e.metrics.Load...), Cached: e.metrics.Cached,
		Disks: rates(e.disks), Networks: rates(e.networks), Volumes: []VolumeView{}, Interfaces: []InterfaceView{},
		Hardware: e.hardware, TopCPU: []ProcessRow{}, TopMemory: []ProcessRow{}, Statuses: map[string]domain.Status{}, Series: e.series.since(time.Now().Add(-time.Duration(minutes) * time.Minute).UnixMilli()),
	}
	if view.Hardware.Sensors == nil {
		view.Hardware = monitor.Hardware{Sensors: []monitor.Sensor{}, GPUs: []monitor.GPU{}, WiFi: []monitor.WiFi{}, Statuses: map[string]domain.Status{}}
	}
	if e.host.UptimeAvailable {
		view.Host.Uptime = domain.Ptr(int64(e.host.Uptime.Seconds()))
	}
	if e.metrics.Total > 0 {
		view.Memory = &domain.Usage{Used: e.metrics.Used, Total: e.metrics.Total}
	}
	if e.metrics.Swap.Available {
		view.Swap = &domain.Usage{Used: e.metrics.Swap.Used, Total: e.metrics.Swap.Total}
	}
	if e.processes.Ready {
		view.Processes = domain.Ptr(e.processes.Count)
	}
	for _, item := range e.host.Volumes {
		view.Volumes = append(view.Volumes, VolumeView{Name: item.Name, Type: item.Type, Usage: domain.Usage{Used: item.Usage.Used, Total: item.Usage.Total}, Inodes: item.Inodes, ReadOnly: item.ReadOnly, Status: item.Status})
	}
	byName := map[string]monitor.Counters{}
	for _, rate := range e.networks {
		byName[rate.Name] = rate
	}
	for _, item := range e.host.Interfaces {
		row := InterfaceView{Name: item.Name, Up: item.Up, Loopback: item.Loopback, Addresses: item.Addresses, Errors: item.Errors, Drops: item.Drops}
		if rate, ok := byName[item.Name]; ok {
			row.Down, row.Upload = &rate.In, &rate.Out
		}
		view.Interfaces = append(view.Interfaces, row)
	}
	for _, byCPU := range []bool{true, false} {
		var top []ProcessRow
		for _, row := range monitor.FilterProcesses(e.processes.Rows, "", byCPU) {
			if len(top) == 5 {
				break
			}
			top = append(top, e.row(row))
		}
		if byCPU {
			view.TopCPU = append(view.TopCPU, top...)
		} else {
			view.TopMemory = append(view.TopMemory, top...)
		}
	}
	maps.Copy(view.Statuses, e.metrics.Statuses)
	maps.Copy(view.Statuses, e.host.Statuses)
	maps.Copy(view.Statuses, e.hardware.Statuses)
	view.Statuses["processes"] = e.processes.Status
	return view
}

func rates(counters []monitor.Counters) []Rate {
	result := make([]Rate, 0, len(counters))
	for _, counter := range counters {
		result = append(result, Rate{counter.Name, counter.In, counter.Out})
	}
	return result
}

// ProcessRow is one process. CPU is a share of the whole computer, and null
// means the reading isn't available.
type ProcessRow struct {
	PID     int32    `json:"pid"`
	Parent  int32    `json:"parent"`
	Name    string   `json:"name"`
	User    string   `json:"user"`
	State   string   `json:"state"`
	Threads int32    `json:"threads"`
	CPU     *float64 `json:"cpu"`
	Memory  *uint64  `json:"memory"`
	Read    *float64 `json:"read"`
	Write   *float64 `json:"write"`
	CPUTime *float64 `json:"cpuTime"`
	Started int64    `json:"started"`
}

func (e *Engine) row(p monitor.Process) ProcessRow {
	row := ProcessRow{PID: p.PID, Parent: p.Parent, Name: p.Name, User: p.User, State: p.State, Threads: p.Threads, Started: p.Started}
	if p.CPUAvailable {
		row.CPU = domain.Ptr(p.CPU / float64(max(1, len(e.metrics.CoreNames))))
	}
	if p.MemoryAvailable {
		row.Memory = &p.Bytes
	}
	if p.CPUTimeAvailable {
		row.CPUTime = &p.CPUTime
	}
	if p.RatesAvailable {
		row.Read, row.Write = &p.ReadRate, &p.WriteRate
	}
	return row
}

type ProcessList struct {
	Rows   []ProcessRow  `json:"rows"`
	Status domain.Status `json:"status"`
}

func (e *Engine) Processes() ProcessList {
	e.mu.RLock()
	defer e.mu.RUnlock()
	result := ProcessList{Rows: make([]ProcessRow, 0, len(e.processes.Rows)), Status: e.processes.Status}
	for _, row := range e.processes.Rows {
		result.Rows = append(result.Rows, e.row(row))
	}
	return result
}

type ProcessDetail struct {
	monitor.Inspection
	CPUHistory    []*float64       `json:"cpuHistory"`
	MemoryHistory []*float64       `json:"memoryHistory"`
	Connections   []sockets.Socket `json:"connections"`
	Events        []domain.Event   `json:"events"`
}

func (e *Engine) Inspect(ctx context.Context, pid int32, started int64) ProcessDetail {
	result := ProcessDetail{Inspection: e.collector.Inspect(ctx, pid, started), CPUHistory: []*float64{}, MemoryHistory: []*float64{}, Connections: []sockets.Socket{}, Events: []domain.Event{}}
	if result.Threads == nil {
		result.Threads, result.Files, result.Limits = []monitor.Thread{}, []string{}, []monitor.Limit{}
	}
	e.mu.RLock()
	if h := e.perPID[pid]; h != nil && h.started == started {
		result.CPUHistory, result.MemoryHistory = h.cpu, h.memory
	}
	for _, row := range e.sockets.Rows {
		if row.PID == pid && len(result.Connections) < 200 {
			result.Connections = append(result.Connections, row)
		}
	}
	e.mu.RUnlock()
	for _, event := range e.store.List() {
		if event.PID == pid && event.Time >= started-1000 && len(result.Events) < 50 {
			result.Events = append(result.Events, event)
		}
	}
	return result
}

type CommandLine struct {
	Text   string        `json:"text"`
	Status domain.Status `json:"status"`
}

func (e *Engine) CommandLine(ctx context.Context, pid int32, started int64) CommandLine {
	text, status := e.collector.CommandLine(ctx, pid, started)
	return CommandLine{text, status}
}

type FileUsers struct {
	Users  []monitor.FileUser `json:"users"`
	Status domain.Status      `json:"status"`
}

func (e *Engine) WhoUses(ctx context.Context, path string) FileUsers {
	users, status := e.collector.WhoUses(ctx, path)
	return FileUsers{users, status}
}

func (e *Engine) Sockets() sockets.List {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.sockets
}

func (e *Engine) ClosedConnections() []sockets.Closed { return e.history.Closed() }

// ResolveHosts looks up names only when the user turned lookups on.
func (e *Engine) ResolveHosts(ctx context.Context, addresses []string) map[string]string {
	if !e.Settings().ResolveHosts {
		return map[string]string{}
	}
	return e.resolver.Lookup(ctx, addresses)
}

func (e *Engine) Inventory(ctx context.Context) inventory.Inventory {
	return e.collector.Inventory(ctx)
}

type HealthView struct {
	Disks           []monitor.DiskHealth `json:"disks"`
	DiskStatus      domain.Status        `json:"diskStatus"`
	Containers      []monitor.Container  `json:"containers"`
	ContainerStatus domain.Status        `json:"containerStatus"`
}

func (e *Engine) Health(ctx context.Context) HealthView {
	var view HealthView
	var wg sync.WaitGroup
	wg.Go(func() { view.Disks, view.DiskStatus = e.collector.Health(ctx) })
	wg.Go(func() { view.Containers, view.ContainerStatus = e.collector.Containers(ctx) })
	wg.Wait()
	return view
}

type Timeline struct {
	Events  []domain.Event `json:"events"`
	Sources []Source       `json:"sources"`
}

type Source struct {
	Name   string        `json:"name"`
	Status domain.Status `json:"status"`
}

func (e *Engine) Timeline() Timeline {
	view := Timeline{Events: e.store.List(), Sources: []Source{}}
	e.mu.RLock()
	for name, status := range e.sources {
		view.Sources = append(view.Sources, Source{name, status})
	}
	e.mu.RUnlock()
	sort.Slice(view.Sources, func(i, j int) bool { return view.Sources[i].Name < view.Sources[j].Name })
	return view
}

func (e *Engine) ClearEvents() { e.store.Clear() }

// AddEvent records an event from the app itself.
func (e *Engine) AddEvent(event domain.Event) { e.store.Add(event) }

// Services lists services only.
func (e *Engine) Services(ctx context.Context) inventory.Group { return e.collector.Services(ctx) }

// DiskHealth reads each drive's own verdict. It can take a few seconds.
func (e *Engine) DiskHealth(ctx context.Context) ([]monitor.DiskHealth, domain.Status) {
	return e.collector.Health(ctx)
}
