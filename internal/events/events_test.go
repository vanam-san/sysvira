package events

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vanam-san/sysvira/internal/alerts"
	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/inventory"
	"github.com/vanam-san/sysvira/internal/monitor"
	"github.com/vanam-san/sysvira/internal/sockets"
)

func newDetector() (*Detector, func() []string) {
	var titles []string
	rules := config.Defaults().Rules
	d := &Detector{Emit: func(e domain.Event) { titles = append(titles, e.Title) }, Rules: func() map[string]config.Rule { return rules }}
	return d, func() []string { out := titles; titles = nil; return out }
}

func expect(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("events = %q, want %q", got, want)
	}
}

func TestProcessEvents(t *testing.T) {
	d, take := newDetector()
	d.Processes([]monitor.Process{{PID: 1, Name: "a", Started: 1}, {PID: 2, Name: "b", Started: 1}})
	expect(t, take())
	// PID 2 is reused by another program.
	d.Processes([]monitor.Process{{PID: 1, Name: "a", Started: 1}, {PID: 2, Name: "c", Started: 9}})
	expect(t, take(), "c started", "b exited")
	var many []monitor.Process
	for i := range int32(50) {
		many = append(many, monitor.Process{PID: 100 + i, Name: "job", Started: 5})
	}
	d.Processes(append(many, monitor.Process{PID: 1, Name: "a", Started: 1}, monitor.Process{PID: 2, Name: "c", Started: 9}))
	if got := take(); len(got) != maxPerTick+1 || got[maxPerTick] != "30 more processes started" {
		t.Fatalf("burst wasn't summarised: %q", got)
	}
}

func TestLoadNeedsTheFullDuration(t *testing.T) {
	d, take := newDetector()
	start := time.Unix(0, 0)
	d.Load("high_cpu", "CPU", domain.Ptr(95.0), "build", start)
	d.Load("high_cpu", "CPU", domain.Ptr(95.0), "build", start.Add(30*time.Second))
	expect(t, take())
	d.Load("high_cpu", "CPU", nil, "", start.Add(40*time.Second))
	d.Load("high_cpu", "CPU", domain.Ptr(95.0), "build", start.Add(61*time.Second))
	d.Load("high_cpu", "CPU", domain.Ptr(95.0), "build", start.Add(90*time.Second))
	expect(t, take(), "CPU use is high")
	d.Load("high_cpu", "CPU", domain.Ptr(5.0), "", start.Add(95*time.Second))
	expect(t, take(), "CPU use is back to normal")
}

func TestVolumesHaveHysteresis(t *testing.T) {
	d, take := newDetector()
	at := func(used uint64) []monitor.Volume {
		return []monitor.Volume{{Name: "D:", Usage: monitor.Usage{Used: used, Total: 100, Available: true}}}
	}
	d.Volumes(at(91))
	d.Volumes(at(89))
	d.Volumes(at(91))
	expect(t, take(), "D: is 91% full")
	d.Volumes(at(50))
	expect(t, take(), "D: has free space again")
	d.Volumes(nil)
	expect(t, take(), "D: was disconnected")
}

func TestNetworkBatteryAndServices(t *testing.T) {
	d, take := newDetector()
	d.Ports(nil)
	d.Ports([]sockets.Socket{{State: "listening", LocalPort: 80, PID: 3, Process: "web", LocalIP: "0.0.0.0"}, {State: "listening", LocalPort: 80, PID: 3, Process: "web", LocalIP: "::"}})
	expect(t, take(), "Port 80 opened by web")
	d.Interfaces([]monitor.Interface{{Name: "eth0", Up: true}})
	d.Interfaces([]monitor.Interface{{Name: "eth0"}})
	expect(t, take(), "eth0 disconnected")
	d.Battery(monitor.Battery{Present: true, PluggedIn: true, Percent: domain.Ptr(50.0)})
	d.Battery(monitor.Battery{Present: true, Percent: domain.Ptr(15.0)})
	d.Battery(monitor.Battery{Present: true, Percent: domain.Ptr(14.0)})
	expect(t, take(), "Charger disconnected", "Battery is at 15%")
	d.Services(inventory.Group{Items: []inventory.Item{{ID: "x", Name: "x", State: "running"}}})
	d.Services(inventory.Group{Items: []inventory.Item{{ID: "x", Name: "x", State: "failed"}}})
	expect(t, take(), "x is now failed")
	d.Folder("/data", 100<<20)
	d.Folder("/data", 105<<20)
	d.Folder("/data", 130<<20)
	expect(t, take(), "A watched folder grew quickly")
}

func TestDisabledRuleStaysQuiet(t *testing.T) {
	d, take := newDetector()
	d.Rules()["process"] = config.Rule{}
	d.Processes([]monitor.Process{})
	d.Processes([]monitor.Process{{PID: 1, Name: "a"}})
	expect(t, take())
}

func TestStoreIsBoundedAndSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.json")
	store := NewStore(path, nil)
	for range MaxEvents + 700 {
		store.Add(domain.Event{Title: "x"})
	}
	store.Add(domain.Event{Title: "last"})
	if got := store.List(); len(got) != MaxEvents || got[0].Title != "last" {
		t.Fatalf("stored %d events, newest %q", len(got), got[0].Title)
	}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	if got := NewStore(path, nil).List(); len(got) != MaxEvents || got[0].Title != "last" {
		t.Fatalf("reloaded %d events", len(got))
	}
}

func TestAlertsFollowTheReading(t *testing.T) {
	d, take := newDetector()
	tracker := alerts.New("", nil)
	now := time.Unix(1000, 0)
	d.Alert = func(s alerts.Signal) { tracker.Observe("", s, now) }
	d.Present = func(kind string, targets map[string]bool) { tracker.Present("", kind, targets, now) }
	state := func() string {
		var out []string
		for _, a := range tracker.List() {
			out = append(out, a.Kind+" "+string(a.State)+" "+string(a.Severity))
		}
		return strings.Join(out, ", ")
	}
	volume := func(used uint64) []monitor.Volume {
		return []monitor.Volume{{Name: "/data", Usage: monitor.Usage{Used: used, Total: 100}}}
	}
	for _, step := range []struct {
		used uint64
		want string
	}{{80, ""}, {91, "disk open warning"}, {98, "disk open critical"}, {96, "disk open critical"}, {89, "disk open critical"}, {80, "disk resolved critical"}} {
		d.Volumes(volume(step.used))
		if got := state(); got != step.want {
			t.Fatalf("at %d%%: %q, want %q", step.used, got, step.want)
		}
	}
	expect(t, take(), "/data is 91% full", "/data is 98% full", "/data has free space again")
	// An alert saved before a restart ends when its drive is gone.
	tracker.Observe("", alerts.Signal{Active: true, Kind: "disk", Target: "/old", Severity: domain.Warning}, now)
	d.Volumes(volume(80))
	if got := state(); got != "disk resolved warning, disk resolved critical" {
		t.Fatalf("unexpected alerts: %q", got)
	}
	d.Services(inventory.Group{Items: []inventory.Item{{ID: "a", Name: "a", State: "failed"}}})
	if got := state(); !strings.HasPrefix(got, "service open warning") {
		t.Fatalf("unexpected alerts: %q", got)
	}
	d.Services(inventory.Group{Items: []inventory.Item{{ID: "a", Name: "a", State: "running"}}})
	if got := state(); !strings.HasPrefix(got, "service resolved") {
		t.Fatalf("unexpected alerts: %q", got)
	}
}
