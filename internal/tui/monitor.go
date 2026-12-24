package tui

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/vanam-san/sysvira/internal/monitor"
)

const historySize = 30

type metricsMsg = monitor.Metrics
type processesMsg = monitor.Processes
type hostMsg = monitor.Host
type detailMsg struct {
	request uint64
	data    monitor.Detail
}

type monitorModel struct {
	ctx                     context.Context
	sample                  monitor.Metrics
	metricsLoaded           bool
	processes               monitor.Processes
	processesLoaded         bool
	cpu                     float64
	cpuReady                bool
	cpuHistory              []float64
	memoryHistory           []float64
	host                    monitor.Host
	diskRates, networkRates []monitor.Counters
	coreRates               map[string]float64
	corePage                int
	volumeIndex             int
	query                   string
	filtering, byCPU        bool
	selected                int
	matches                 []monitor.Process
	detail                  *monitor.Process
	detailData              *monitor.Detail
	detailRequest           uint64
}

func (m monitorModel) readMetrics() tea.Cmd {
	return func() tea.Msg { return monitor.ReadMetrics(m.ctx) }
}

func (m monitorModel) readProcesses() tea.Cmd {
	return func() tea.Msg { return monitor.ReadProcesses(m.ctx) }
}

func (m monitorModel) readHost() tea.Cmd {
	return func() tea.Msg { return monitor.ReadHost(m.ctx) }
}

func (m monitorModel) waitForMetrics(interval time.Duration) tea.Cmd {
	if interval <= 0 {
		interval = time.Second
	}
	return after(m.ctx, interval, m.readMetrics())
}

func (m monitorModel) waitForProcesses() tea.Cmd {
	return after(m.ctx, 5*time.Second, m.readProcesses())
}

func after(ctx context.Context, interval time.Duration, cmd tea.Cmd) tea.Cmd {
	return func() tea.Msg {
		timer := time.NewTimer(interval)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			return cmd()
		}
	}
}

func (m *monitorModel) updateMetrics(sample metricsMsg) {
	m.cpuReady = false
	if m.sample.CPUValid && sample.CPUValid {
		m.cpu, m.cpuReady = monitor.CPUPercent(m.sample.CPU, sample.CPU)
	}
	m.cpuHistory = record(m.cpuHistory, m.cpu, m.cpuReady)
	m.memoryHistory = record(m.memoryHistory, sample.MemoryPct, sample.Total > 0)
	m.coreRates = make(map[string]float64, len(sample.Cores))
	for name, current := range sample.Cores {
		if before, ok := m.sample.Cores[name]; ok {
			if percent, ok := monitor.CPUPercent(before, current); ok {
				m.coreRates[name] = percent
			}
		}
	}
	m.sample = sample
	m.metricsLoaded = true
}

func (m *monitorModel) updateHost(sample hostMsg) {
	elapsed := sample.At.Sub(m.host.At)
	m.diskRates = monitor.Rates(m.host.Disk, sample.Disk, elapsed)
	m.networkRates = monitor.Rates(m.host.Network, sample.Network, elapsed)
	m.host = sample
}

func (m *monitorModel) updateMatches() {
	var selected *monitor.Process
	if m.selected < len(m.matches) {
		selected = &m.matches[m.selected]
	}
	m.matches = monitor.FilterProcesses(m.processes.Rows, m.query, m.byCPU)
	m.selected = min(m.selected, max(0, len(m.matches)-1))
	if selected == nil {
		return
	}
	for index, row := range m.matches {
		if row.PID == selected.PID && row.Started == selected.Started {
			m.selected = index
			break
		}
	}
}

const coresPerPage = 6

func (m *monitorModel) handleKey(key tea.KeyPressMsg) (bool, tea.Cmd) {
	if m.filtering {
		switch key.String() {
		case "esc":
			m.query, m.filtering = "", false
		case "enter":
			m.filtering = false
		case "backspace":
			runes := []rune(m.query)
			m.query = string(runes[:max(0, len(runes)-1)])
		default:
			if text := tea.Key(key).Text; text != "" && len([]rune(m.query)) < 40 {
				m.query += text
			}
		}
		m.updateMatches()
		return true, nil
	}
	if m.detail != nil {
		if key.String() == "esc" || key.String() == "enter" {
			m.detail, m.detailData = nil, nil
			return true, nil
		}
		return false, nil
	}
	switch key.String() {
	case "/":
		m.filtering = true
	case "esc":
		if m.query == "" {
			return false, nil
		}
		m.query = ""
		m.updateMatches()
	case "s":
		m.byCPU = !m.byCPU
		m.selected = 0
		m.updateMatches()
		m.selected = 0
	case "c":
		m.corePage = (m.corePage + 1) % max(1, (len(m.sample.CoreNames)+coresPerPage-1)/coresPerPage)
	case "up", "k":
		m.selected = max(0, m.selected-1)
	case "down", "j":
		m.selected = min(m.selected+1, max(0, len(m.matches)-1))
	case "enter":
		if len(m.matches) > 0 {
			row := m.matches[m.selected]
			m.detail = &row
			m.detailRequest++
			request, ctx := m.detailRequest, m.ctx
			return true, func() tea.Msg { return detailMsg{request, monitor.ReadDetail(ctx, row)} }
		}
	default:
		return false, nil
	}
	return true, nil
}

func record(history []float64, value float64, valid bool) []float64 {
	if !valid {
		value = -1
	}
	if len(history) >= historySize {
		history = history[len(history)-historySize+1:]
	}
	next := make([]float64, len(history)+1)
	copy(next, history)
	next[len(history)] = value
	return next
}

func sparkline(history []float64) string {
	levels := []rune("▁▂▃▄▅▆▇█")
	var out strings.Builder
	for _, value := range history {
		if value < 0 || math.IsNaN(value) {
			out.WriteRune('·')
			continue
		}
		out.WriteRune(levels[int(math.Round(min(value, 100)*7/100))])
	}
	return out.String()
}

func (m monitorModel) resourceView() string {
	if !m.metricsLoaded {
		return "Collecting live metrics..."
	}

	cpu := "unavailable"
	if m.cpuReady {
		cpu = fmt.Sprintf("%.1f%%", m.cpu)
	} else if m.sample.CPUValid {
		cpu = "sampling..."
	}
	memory := "unavailable"
	if m.sample.Total > 0 {
		memory = fmt.Sprintf("%.1f%%  %s / %s", m.sample.MemoryPct, bytes(m.sample.Used), bytes(m.sample.Total))
	}
	var view strings.Builder
	fmt.Fprintf(&view, "CPU     %-32s %s\n", cpu, sparkline(m.cpuHistory))
	fmt.Fprintf(&view, "Memory  %-32s %s\n", memory, sparkline(m.memoryHistory))
	view.WriteString("Last 30 samples  |  0–100%  |  · missing")
	return view.String()
}

func (m monitorModel) view(height, width int) string {
	if m.detail != nil {
		return m.detailView(width)
	}
	var view strings.Builder
	view.WriteString(m.resourceView())
	fmt.Fprintf(&view, "\nSwap    %s\n%s\n%s\n%s\n\n", usage(m.sample.Swap, "none configured"),
		m.coreView(), rateView("Disk I/O", "read", "write", m.host.Disk, m.diskRates, m.host.At.IsZero()),
		rateView("Network", "RX", "TX", m.host.Network, m.networkRates, m.host.At.IsZero()))

	sortName := "RSS"
	if m.byCPU {
		sortName = "CPU"
	}
	query := m.query
	if m.filtering {
		query += "_"
	}
	fmt.Fprintf(&view, "Processes  / Filter: %s  |  s Sort: %s\n", ansi.Truncate(query, 40, "…"), sortName)
	view.WriteString("↑/↓ Select  Enter Details  Esc Clear  c Next cores\n")

	switch {
	case !m.processesLoaded:
		view.WriteString("Collecting processes...")
	case !m.processes.Ready:
		view.WriteString("Processes temporarily unavailable")
	default:
		fmt.Fprintf(&view, "%d matches / %d processes", len(m.matches), m.processes.Count)
		if m.processes.Skipped > 0 {
			fmt.Fprintf(&view, ", %d without memory data", m.processes.Skipped)
		}
		view.WriteString("\n")
		fmt.Fprintf(&view, "  %7s  %8s  %12s  %-14s  %s", "PID", "CPU%", "RSS", "USER", "NAME")
		limit := min(len(m.matches), max(1, height-18))
		start := min(max(0, m.selected-limit+1), len(m.matches)-limit)
		for index, proc := range m.matches[start : start+limit] {
			marker, cpu, rss := " ", "—", "—"
			if index+start == m.selected {
				marker = ">"
			}
			if proc.CPUAvailable {
				cpu = fmt.Sprintf("%.1f", proc.CPU)
			}
			if proc.MemoryAvailable {
				rss = bytes(proc.Bytes)
			}
			user := proc.User
			if user == "" {
				user = "—"
			}
			user = ansi.Truncate(user, 14, "…")
			fmt.Fprintf(&view, "\n%s %7d  %8s  %12s  %s%s  %s", marker, proc.PID, cpu, rss, user,
				strings.Repeat(" ", 14-ansi.StringWidth(user)), ansi.Truncate(proc.Name, max(20, width-50), "…"))
		}
	}
	return view.String()
}

func (m monitorModel) coreView() string {
	names := m.sample.CoreNames
	if len(names) == 0 {
		return "Per-core CPU: unavailable"
	}
	pages := (len(names) + coresPerPage - 1) / coresPerPage
	page := min(m.corePage, pages-1)
	var view strings.Builder
	fmt.Fprintf(&view, "Cores %d/%d: ", page+1, pages)
	for i := page * coresPerPage; i < min(len(names), (page+1)*coresPerPage); i++ {
		if value, ok := m.coreRates[names[i]]; ok {
			fmt.Fprintf(&view, "%d:%.0f%% ", i, value)
		} else {
			fmt.Fprintf(&view, "%d:— ", i)
		}
	}
	return strings.TrimRight(view.String(), " ")
}

func (m monitorModel) detailView(width int) string {
	row := m.detail
	name := ansi.Truncate(row.Name, max(20, width-16), "…")
	header := fmt.Sprintf("PID %d  %s\n\nEsc or Enter returns to processes.\n\n", row.PID, name)
	if m.detailData == nil {
		return header + "Loading process details..."
	}
	if !m.detailData.Available {
		return header + "Process details unavailable or process exited."
	}
	started := "unavailable"
	if row.Started > 0 {
		started = time.UnixMilli(row.Started).Format("2006-01-02 15:04:05 MST")
	}
	d := m.detailData
	var details strings.Builder
	for _, line := range []string{"Parent PID: " + d.Parent, "User: " + d.User, "Started: " + started, "Executable: " + d.Executable, "Command: " + d.Command} {
		details.WriteString(ansi.Truncate(line, max(30, width), "…") + "\n")
	}
	return header + strings.TrimRight(details.String(), "\n")
}

func usage(value monitor.Usage, empty string) string {
	if !value.Available {
		return "unavailable"
	}
	if value.Total == 0 {
		return empty
	}
	return fmt.Sprintf("%s / %s (%.0f%%)", bytes(value.Used), bytes(value.Total), 100*float64(value.Used)/float64(value.Total))
}

func rateView(label, in, out string, counters, rates []monitor.Counters, loading bool) string {
	switch {
	case loading:
		return label + ": collecting..."
	case len(counters) == 0:
		return label + ": unavailable"
	case len(rates) == 0:
		return label + ": sampling..."
	}
	rate := rates[0]
	return fmt.Sprintf("%s (%s): %s %s/s  %s %s/s", label, ansi.Truncate(rate.Name, 18, "…"), in, bytes(rate.In), out, bytes(rate.Out))
}

func (m monitorModel) overview() string {
	if m.host.At.IsZero() {
		return m.resourceView() + "\n\nCollecting host details..."
	}
	uptime := "unavailable"
	if m.host.UptimeAvailable {
		uptime = m.host.Uptime.Truncate(time.Second).String()
	}
	version := m.host.Version
	if version == "" {
		version = "unavailable"
	}
	volume := "Volume: unavailable"
	if n := len(m.host.Volumes); n > 0 {
		index := m.volumeIndex % n
		entry := m.host.Volumes[index]
		volume = fmt.Sprintf("Volume %d/%d: %s  %s  |  v Next", index+1, n, ansi.Truncate(entry.Name, 20, "…"), usage(entry.Usage, "empty"))
	}
	count := "unavailable"
	if m.processes.Ready {
		count = fmt.Sprint(m.processes.Count)
	}
	return fmt.Sprintf("Host: %s  |  OS build: %s\nUptime: %s  |  Processes: %s\n\n%s\n\n%s\n%s",
		ansi.Truncate(m.host.Name, 25, "…"), ansi.Truncate(version, 24, "…"), uptime, count, m.resourceView(), volume,
		rateView("Network", "RX", "TX", m.host.Network, m.networkRates, false))
}

func bytes(value uint64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	size := float64(value)
	unit := 0
	for size >= 1024 && unit < len(units)-1 {
		size /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", value)
	}
	return fmt.Sprintf("%.1f %s", size, units[unit])
}
