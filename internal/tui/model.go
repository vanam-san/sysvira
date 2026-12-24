package tui

import (
	"context"
	"fmt"
	"runtime"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/vanam-san/sysvira/internal/config"
)

type Screen int

const (
	Overview Screen = iota
	Monitor
	Disk
	Sockets
	Help
)

type Model struct {
	screen   Screen
	width    int
	height   int
	settings config.Settings
	monitor  monitorModel
	disk     diskModel
	sockets  socketsModel
}

func New(ctx context.Context, screen Screen, settings config.Settings) Model {
	return Model{screen: screen, settings: settings, monitor: monitorModel{ctx: ctx}}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.monitor.readMetrics(), m.monitor.readProcesses(), m.monitor.readHost())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case metricsMsg:
		m.monitor.updateMetrics(msg)
		return m, m.monitor.waitForMetrics(m.settings.RefreshInterval)
	case processesMsg:
		msg.CalculateCPU(m.monitor.processes)
		m.monitor.processes = msg
		first := !m.monitor.processesLoaded
		m.monitor.processesLoaded = true
		m.monitor.updateMatches()
		if first {
			return m, tea.Batch(m.monitor.waitForProcesses(), readSockets(m.monitor.ctx, msg.Rows))
		}
		return m, m.monitor.waitForProcesses()
	case hostMsg:
		m.monitor.updateHost(msg)
		if m.disk.scan == nil {
			m.disk.setRoots(msg.Volumes)
		}
		return m, after(m.monitor.ctx, 5*time.Second, m.monitor.readHost())
	case socketsMsg:
		m.sockets.data, m.sockets.loaded = msg.List, true
		m.sockets.move("", len(m.sockets.rows()))
		return m, after(m.monitor.ctx, 5*time.Second, readSockets(m.monitor.ctx, m.monitor.processes.Rows))
	case scanMsg:
		m.disk.finish(msg)
	case scanTickMsg:
		if m.disk.running {
			return m, scanTick()
		}
	case detailMsg:
		if m.monitor.detail != nil && msg.request == m.monitor.detailRequest {
			m.monitor.detailData = &msg.data
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.screen == Monitor {
			if handled, cmd := m.monitor.handleKey(msg); handled {
				return m, cmd
			}
		}
		if m.screen == Disk {
			if handled, cmd := m.disk.handleKey(m.monitor.ctx, msg.String()); handled {
				return m, cmd
			}
		}
		if m.screen == Sockets && m.sockets.handleKey(msg.String()) {
			return m, nil
		}
		switch msg.String() {
		case "1":
			m.screen = Overview
		case "2":
			m.screen = Monitor
		case "3":
			m.screen = Disk
		case "4":
			m.screen = Sockets
		case "?":
			m.screen = Help
		case "esc":
			m.screen = Overview
		case "q":
			return m, tea.Quit
		case "v":
			if m.screen == Overview && len(m.monitor.host.Volumes) > 0 {
				m.monitor.volumeIndex = (m.monitor.volumeIndex + 1) % len(m.monitor.host.Volumes)
			}
		}
		if m.screen != Monitor {
			m.monitor.detail, m.monitor.detailData = nil, nil
		}
	}
	return m, nil
}

func (m Model) View() tea.View {
	content := fmt.Sprintf("Sysvira · %s/%s\n\n%s\n\n1 Overview   2 Monitor   3 Disk   4 Sockets   ? Help   q Quit",
		runtime.GOOS, runtime.GOARCH, m.screenContent())
	if m.width > 0 && (m.width < 80 || m.height < 24) {
		content = "Resize to at least 80x24. Press q to quit."
	}
	view := tea.NewView(content)
	view.AltScreen = true
	return view
}

func (m Model) screenContent() string {
	switch m.screen {
	case Monitor:
		return "Monitor\n" + m.monitor.view(m.height, m.width)
	case Disk:
		return "Disk\n" + m.disk.view(m.height, m.width)
	case Sockets:
		return "Sockets\n" + m.sockets.view(m.height, m.width)
	case Help:
		path := m.settings.Path
		if path == "" {
			path = "User configuration directory unavailable"
		}
		return fmt.Sprintf("Help / Settings\nEsc returns to Overview. Ctrl+C exits.\n"+
			"Overview: v cycles through volumes.\nMonitor: / filters, s sorts, c shows more cores.\n"+
			"Use the arrow keys to select a process and Enter for details.\n"+
			"Disk: Enter scans or opens, Backspace goes up, Esc stops a scan.\nSockets: l shows listening ports only.\n\n"+
			"Refresh interval: %s\nConfiguration file:\n%s", m.settings.RefreshInterval, path)
	default:
		return "Overview\n" + m.monitor.overview()
	}
}
