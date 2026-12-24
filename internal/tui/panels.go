package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/vanam-san/sysvira/internal/disk"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/monitor"
	"github.com/vanam-san/sysvira/internal/sockets"
)

// list is a scrolling selection shared by the Disk and Sockets screens.
type list struct{ selected int }

func (l *list) move(key string, count int) bool {
	switch key {
	case "up", "k":
		l.selected--
	case "down", "j":
		l.selected++
	case "pgup":
		l.selected -= 10
	case "pgdown":
		l.selected += 10
	default:
		return false
	}
	l.selected = max(0, min(l.selected, count-1))
	return true
}

func (l list) window(count, height int) (start, end int) {
	height = max(1, height)
	start = max(0, min(l.selected-height+1, count-height))
	return start, min(count, start+height)
}

type socketsMsg struct{ sockets.List }

type socketsModel struct {
	list
	data      sockets.List
	loaded    bool
	listening bool
}

func readSockets(ctx context.Context, processes []monitor.Process) tea.Cmd {
	names := make(map[int32]monitor.Process, len(processes))
	for _, row := range processes {
		names[row.PID] = row
	}
	return func() tea.Msg {
		return socketsMsg{sockets.Read(ctx, func(pid int32) (string, string) { return names[pid].Name, names[pid].User })}
	}
}

func (m socketsModel) rows() []sockets.Socket {
	if !m.listening {
		return m.data.Rows
	}
	var rows []sockets.Socket
	for _, row := range m.data.Rows {
		if row.Listening() {
			rows = append(rows, row)
		}
	}
	return rows
}

func (m *socketsModel) handleKey(key string) bool {
	if key == "l" {
		m.listening = !m.listening
		m.selected = 0
		return true
	}
	return m.move(key, len(m.rows()))
}

func (m socketsModel) view(height, width int) string {
	if !m.loaded {
		return "Collecting sockets..."
	}
	rows := m.rows()
	var view strings.Builder
	fmt.Fprintf(&view, "%d sockets  |  l Listening only: %t\n%s\n", len(rows), m.listening, note(m.data.Status))
	fmt.Fprintf(&view, "  %-5s %-28s %-28s %-12s %s", "TYPE", "LOCAL", "REMOTE", "STATE", "PROCESS")
	start, end := m.window(len(rows), height-11)
	for i := start; i < end; i++ {
		row := rows[i]
		remote, process := "—", row.Process
		if row.RemoteIP != "" {
			remote = fmt.Sprintf("%s:%d", row.RemoteIP, row.RemotePort)
		}
		if process == "" {
			process = "—"
		}
		fmt.Fprintf(&view, "\n%s %-5s %s %s %-12s %s", marker(i == m.selected), row.Protocol, cell(fmt.Sprintf("%s:%d", row.LocalIP, row.LocalPort), 28), cell(remote, 28), row.State, ansi.Truncate(process, max(8, width-80), "…"))
	}
	return view.String()
}

type scanMsg struct {
	scan *disk.Scan
	err  error
}
type scanTickMsg struct{}

type diskModel struct {
	list
	roots    []string
	scan     *disk.Scan
	cancel   context.CancelFunc
	running  bool
	stopped  bool
	problem  string
	path     string
	listing  disk.Listing
	previous []int
}

func scanTick() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg { return scanTickMsg{} })
}

func (m *diskModel) setRoots(volumes []monitor.Volume) {
	m.roots = m.roots[:0]
	if home, err := os.UserHomeDir(); err == nil {
		m.roots = append(m.roots, home)
	}
	for _, volume := range volumes {
		m.roots = append(m.roots, volume.Name)
	}
}

func (m *diskModel) open(path string) {
	if listing, err := m.scan.List(path); err == nil {
		m.listing = listing
	}
}

func (m *diskModel) finish(msg scanMsg) {
	if msg.scan != m.scan {
		return
	}
	m.running, m.stopped = false, msg.err != nil
	m.selected, m.previous = 0, nil
	m.open("")
}

func (m *diskModel) handleKey(ctx context.Context, key string) (bool, tea.Cmd) {
	if m.running {
		if key == "esc" || key == "x" {
			m.cancel()
			return true, nil
		}
		return false, nil
	}
	if m.scan == nil {
		if key == "enter" && len(m.roots) > 0 {
			root := m.roots[min(m.selected, len(m.roots)-1)]
			if root != "" && root[len(root)-1] == ':' {
				root += `\`
			}
			scan, err := disk.New(root, disk.Options{})
			if err != nil {
				m.problem = err.Error()
				return true, nil
			}
			scanCtx, cancel := context.WithCancel(ctx)
			m.scan, m.cancel, m.running, m.problem = scan, cancel, true, ""
			return true, tea.Batch(func() tea.Msg { return scanMsg{scan, scan.Run(scanCtx)} }, scanTick())
		}
		return m.move(key, len(m.roots)), nil
	}
	switch key {
	case "enter", "right":
		if m.selected < len(m.listing.Entries) && m.listing.Entries[m.selected].Folder {
			m.previous = append(m.previous, m.selected)
			m.open(m.listing.Entries[m.selected].Path)
			m.selected = 0
		}
		return true, nil
	case "backspace", "left", "esc":
		if m.listing.Parent == "" {
			m.scan, m.selected = nil, 0
			return true, nil
		}
		m.open(m.listing.Parent)
		m.selected = 0
		if n := len(m.previous); n > 0 {
			m.selected, m.previous = m.previous[n-1], m.previous[:n-1]
		}
		return true, nil
	}
	return m.move(key, len(m.listing.Entries)), nil
}

func (m diskModel) view(height, width int) string {
	var view strings.Builder
	switch {
	case m.running:
		p := m.scan.Progress()
		return fmt.Sprintf("Scanning %s\n\n%d files  |  %d folders  |  %s  |  %d skipped  |  %.1fs\n%s\n\nEsc Stop", ansi.Truncate(m.scan.Root, max(20, width-10), "…"), p.Files, p.Folders, bytes(p.Bytes), p.Skipped, float64(p.Millis)/1000, ansi.Truncate(domain.Clean(p.Current), max(20, width-2), "…"))
	case m.scan == nil:
		view.WriteString("Choose a place to scan. Scanning only reads.\n↑/↓ Select  Enter Scan\n" + m.problem + "\n")
		start, end := m.window(len(m.roots), height-10)
		for i := start; i < end; i++ {
			fmt.Fprintf(&view, "%s %s\n", marker(i == m.selected), ansi.Truncate(domain.Clean(m.roots[i]), max(20, width-3), "…"))
		}
		return strings.TrimRight(view.String(), "\n")
	}
	state := ""
	if m.stopped {
		state = "  |  Stopped early, sizes are partial"
	}
	fmt.Fprintf(&view, "%s\n%s in %d files  |  %d skipped%s\nEnter Open  Backspace Up", ansi.Truncate(domain.Clean(m.listing.Path), max(20, width-2), "…"), bytes(m.listing.Size), m.listing.Files, m.scan.Progress().Skipped, state)
	start, end := m.window(len(m.listing.Entries), height-11)
	for i := start; i < end; i++ {
		entry := m.listing.Entries[i]
		share := 0
		if m.listing.Size > 0 {
			share = int(entry.Size * 10 / m.listing.Size)
		}
		name := entry.Name
		if entry.Folder {
			name += "/"
		}
		fmt.Fprintf(&view, "\n%s %10s  %s%s  %s", marker(i == m.selected), bytes(entry.Size), strings.Repeat("█", share), strings.Repeat("░", 10-share), ansi.Truncate(domain.Clean(name), max(20, width-28), "…"))
	}
	return view.String()
}

func marker(selected bool) string {
	if selected {
		return ">"
	}
	return " "
}

func cell(text string, width int) string {
	text = ansi.Truncate(text, width, "…")
	return text + strings.Repeat(" ", max(0, width-ansi.StringWidth(text)))
}

func note(status domain.Status) string {
	if status.State == domain.Available {
		return ""
	}
	return status.Detail
}
