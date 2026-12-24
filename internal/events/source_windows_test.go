package events

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/vanam-san/sysvira/internal/domain"
)

func TestParseLogXML(t *testing.T) {
	event, provider, ok := parseLogXML(`<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Microsoft-Windows-Disk'/><EventID Qualifiers='1'>7</EventID><Level>1</Level><TimeCreated SystemTime='2026-01-02T03:04:05.1234567Z'/><Execution ProcessID='4'/><Channel>System</Channel></System></Event>`)
	if !ok || provider != "Microsoft-Windows-Disk" || event.Severity != domain.Critical || event.Title != "Disk logged a critical error" || event.Detail != "Event ID 7" || event.Time == 0 {
		t.Fatalf("unexpected event: %+v", event)
	}
}

func TestWatchReportsEverySource(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	seen := map[string]domain.Status{}
	Watch(ctx, Hooks{Emit: func(domain.Event) {}, Changed: func(string) {}, Report: func(name string, status domain.Status) {
		mu.Lock()
		seen[name] = status
		mu.Unlock()
	}})
	time.Sleep(2 * time.Second)
	mu.Lock()
	defer mu.Unlock()
	for _, name := range []string{"log", "security log", "memory", "devices", "power", "sessions", "services"} {
		t.Logf("%s: %+v", name, seen[name])
		if seen[name].State == "" {
			t.Errorf("%s reported no status", name)
		}
	}
}
