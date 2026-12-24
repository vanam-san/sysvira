package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/monitor"
	"github.com/vanam-san/sysvira/internal/sockets"
)

func TestMonitorProcessControls(t *testing.T) {
	var model tea.Model = New(context.Background(), Monitor, config.Settings{})
	model, _ = model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model, _ = model.Update(metricsMsg{Total: 1024, MemoryPct: 50, CoreNames: []string{"cpu0"}})
	baseline := time.Now()
	rows := []monitor.Process{
		{PID: 7, Name: "MemoryWorker", Started: 11, Bytes: 8192, MemoryAvailable: true, CPUTime: 1, CPUTimeAvailable: true},
		{PID: 42, Name: "ComputeWorker", Started: 12, CPUTime: 1, CPUTimeAvailable: true},
	}
	model, _ = model.Update(processesMsg{Rows: rows, Ready: true, Count: 2, At: baseline})
	latest := append([]monitor.Process(nil), rows...)
	latest[1].CPUTime = 2
	model, _ = model.Update(processesMsg{Rows: latest, Ready: true, Count: 2, At: baseline.Add(time.Second)})
	press := func(key tea.Key) tea.Cmd {
		var cmd tea.Cmd
		model, cmd = model.Update(tea.KeyPressMsg(key))
		return cmd
	}
	press(tea.Key{Code: 's', Text: "s"})
	if got := model.(Model).monitor.matches[0].PID; got != 42 {
		t.Fatalf("CPU sort selected PID %d, want 42", got)
	}
	press(tea.Key{Code: '/', Text: "/"})
	press(tea.Key{Code: '7', Text: "7"})
	press(tea.Key{Code: tea.KeyEnter})
	view := model.View().Content
	if !strings.Contains(view, "MemoryWorker") || strings.Contains(view, "ComputeWorker") {
		t.Fatalf("expected only matching process, got %s", view)
	}
	if cmd := press(tea.Key{Code: tea.KeyEnter}); cmd == nil || model.(Model).monitor.detail.PID != 7 {
		t.Fatal("expected an asynchronous detail request for PID 7")
	}
	press(tea.Key{Code: tea.KeyEscape})
	press(tea.Key{Code: tea.KeyEscape})
	if got := len(model.(Model).monitor.matches); got != 2 {
		t.Fatalf("cleared filter returned %d processes, want 2", got)
	}
}

func TestNavigation(t *testing.T) {
	var model tea.Model = New(context.Background(), Overview, config.Settings{})
	for _, step := range []struct {
		key    tea.Key
		screen string
	}{
		{tea.Key{Code: '2', Text: "2"}, "Monitor"},
		{tea.Key{Code: '3', Text: "3"}, "Disk"},
		{tea.Key{Code: '4', Text: "4"}, "Sockets"},
		{tea.Key{Code: '?', Text: "?"}, "Help / Settings"},
		{tea.Key{Code: tea.KeyEscape}, "Overview"},
	} {
		model, _ = model.Update(tea.KeyPressMsg(step.key))
		if view := model.View(); !view.AltScreen || !strings.Contains(view.Content, "\n\n"+step.screen+"\n") {
			t.Fatalf("expected fullscreen %s, got %q", step.screen, view.Content)
		}
	}
	_, quit := model.Update(tea.KeyPressMsg(tea.Key{Code: 'q', Text: "q"}))
	if quit == nil {
		t.Fatal("q did not schedule a quit")
	}
	if _, ok := quit().(tea.QuitMsg); !ok {
		t.Fatal("q did not return a quit message")
	}
}

func TestDiskScreenScansAndNavigates(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "inner", "data.bin"), make([]byte, 2048), 0o600); err != nil {
		t.Fatal(err)
	}
	m := diskModel{roots: []string{root}}
	if handled, cmd := m.handleKey(t.Context(), "enter"); !handled || cmd == nil || !m.running {
		t.Fatal("Enter didn't start a scan")
	}
	m.finish(scanMsg{m.scan, m.scan.Run(t.Context())})
	if view := m.view(24, 80); !strings.Contains(view, "inner/") || !strings.Contains(view, "2.0 KiB") {
		t.Fatalf("unexpected view: %s", view)
	}
	m.handleKey(t.Context(), "enter")
	if view := m.view(24, 80); !strings.Contains(view, "data.bin") {
		t.Fatalf("the folder didn't open: %s", view)
	}
	m.handleKey(t.Context(), "backspace")
	m.handleKey(t.Context(), "backspace")
	if m.scan != nil {
		t.Fatal("going up from the root didn't return to the start")
	}
}

func TestSocketsScreenFiltersListeners(t *testing.T) {
	m := socketsModel{loaded: true, data: sockets.List{Rows: []sockets.Socket{{Protocol: "tcp", LocalPort: 80, State: "listening", Process: "web"}, {Protocol: "udp", LocalPort: 53, State: "open"}}}}
	m.handleKey("l")
	if view := m.view(24, 80); !strings.Contains(view, "web") || strings.Contains(view, ":53") {
		t.Fatalf("unexpected view: %s", view)
	}
}
