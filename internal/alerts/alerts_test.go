package alerts

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vanam-san/sysvira/internal/domain"
)

var start = time.UnixMilli(1_700_000_000_000)

func disk(active bool, severity domain.Severity) Signal {
	return Signal{Active: active, Kind: "disk", Target: "/data", Severity: severity, Title: "/data is full", Detail: "now"}
}

func newTracker(path string) (*Tracker, func() string) {
	var seen []string
	t := New(path, func(_ Alert, r Reason) { seen = append(seen, string(r)) })
	return t, func() string { out := strings.Join(seen, " "); seen = nil; return out }
}

func TestLifeOfAnAlert(t *testing.T) {
	tracker, told := newTracker("")
	tracker.Observe("a", disk(true, domain.Warning), start)
	tracker.Observe("a", disk(true, domain.Warning), start.Add(time.Second))
	if got := told(); got != "opened" {
		t.Fatalf("told %q", got)
	}
	alert, err := tracker.Acknowledge(tracker.List()[0].ID, "sam", " on it\n", 0, start.Add(time.Minute))
	if err != nil || alert.State != Acknowledged || alert.By != "sam" || alert.Note != "on it" {
		t.Fatalf("unexpected alert: %+v, %v", alert, err)
	}
	tracker.Tick(start.Add(2 * ReminderEvery))
	if got := told(); got != "acknowledged" {
		t.Fatalf("an acknowledged alert sent a reminder: %q", got)
	}
	// It got worse, so the acknowledgement no longer covers it.
	tracker.Observe("a", disk(true, domain.Critical), start.Add(3*ReminderEvery))
	if got := tracker.List()[0]; told() != "worse" || got.State != Open || got.By != "" {
		t.Fatalf("unexpected alert: %+v", got)
	}
	// A lower severity isn't a new problem and doesn't lower the alert.
	tracker.Observe("a", disk(true, domain.Warning), start.Add(3*ReminderEvery+time.Second))
	if got := tracker.List()[0]; got.Severity != domain.Critical {
		t.Fatalf("severity dropped: %+v", got)
	}
	tracker.Tick(start.Add(4*ReminderEvery + time.Second))
	tracker.Observe("a", disk(false, ""), start.Add(5*ReminderEvery))
	if got := told(); got != "reminder resolved" {
		t.Fatalf("told %q", got)
	}
	got := tracker.List()
	if len(got) != 1 || got[0].State != Resolved || len(got[0].Steps) != 4 {
		t.Fatalf("unexpected list: %+v", got)
	}
	if _, err := tracker.Acknowledge(got[0].ID, "sam", "", 0, start); !errors.Is(err, ErrResolved) {
		t.Fatalf("acknowledged a resolved alert: %v", err)
	}
	if _, err := tracker.Acknowledge(99, "sam", "", 0, start); !errors.Is(err, ErrNotFound) {
		t.Fatalf("acknowledged an unknown alert: %v", err)
	}
}

func TestAlertsSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alerts.json")
	first, _ := newTracker(path)
	first.Observe("a", disk(true, domain.Warning), start)
	first.Observe("b", disk(true, domain.Warning), start)
	if err := first.Save(); err != nil {
		t.Fatal(err)
	}
	second, told := newTracker(path)
	second.Observe("a", disk(true, domain.Warning), start.Add(time.Hour))
	second.Observe("b", disk(false, ""), start.Add(time.Hour))
	if got := told(); got != "resolved" {
		t.Fatalf("told %q", got)
	}
	second.Observe("c", disk(true, domain.Warning), start.Add(time.Hour))
	if list := second.List(); len(list) != 3 || list[0].ID != 3 {
		t.Fatalf("IDs were reused: %+v", list)
	}
}

func TestGoneDisabledAndForgotten(t *testing.T) {
	tracker, told := newTracker("")
	tracker.Observe("a", disk(true, domain.Warning), start)
	tracker.Present("b", "disk", nil, start)
	tracker.Present("a", "disk", map[string]bool{"/data": true}, start)
	if got := told(); got != "opened" {
		t.Fatalf("told %q", got)
	}
	tracker.Present("a", "disk", map[string]bool{"/": true}, start)
	tracker.Observe("a", disk(true, domain.Warning), start)
	tracker.Disable("a", "disk", start)
	if got := told(); got != "resolved opened resolved" {
		t.Fatalf("told %q", got)
	}
	tracker.Forget("a")
	if list := tracker.List(); len(list) != 0 {
		t.Fatalf("unexpected list: %+v", list)
	}
}

func TestTestAlertEndsByItself(t *testing.T) {
	tracker, told := newTracker("")
	first := tracker.Test("", "sam", start)
	if again := tracker.Test("", "sam", start); again.ID != first.ID {
		t.Fatal("two test alerts are open")
	}
	tracker.Tick(start.Add(TestLasts - time.Second))
	tracker.Tick(start.Add(TestLasts))
	if got := told(); got != "opened resolved" {
		t.Fatalf("told %q", got)
	}
}

func TestListsStayBounded(t *testing.T) {
	tracker, _ := newTracker("")
	for i := range MaxResolved + 20 {
		at := start.Add(time.Duration(i) * time.Second)
		tracker.Observe("a", disk(true, domain.Warning), at)
		tracker.Observe("a", disk(false, ""), at)
	}
	if list := tracker.List(); len(list) != MaxResolved || list[0].ID != MaxResolved+20 {
		t.Fatalf("%d alerts, newest %d", len(list), list[0].ID)
	}
	tracker.Observe("a", disk(true, domain.Warning), start)
	for i := range 200 {
		tracker.Tick(start.Add(time.Duration(i) * ReminderEvery))
		_, _ = tracker.Acknowledge(tracker.List()[0].ID, "sam", "", 0, start)
	}
	if steps := tracker.List()[0].Steps; len(steps) != maxSteps || steps[0].What != "opened" {
		t.Fatalf("%d steps, first %q", len(steps), steps[0].What)
	}
}

func TestSettleSnoozeAndPeak(t *testing.T) {
	tracker, told := newTracker("")
	tracker.Configure(0, time.Minute)
	signal := disk(true, domain.Warning)
	for i, value := range []float64{91, 96, 93} {
		signal.Value = &value
		tracker.Observe("a", signal, start.Add(time.Duration(i)*time.Second))
	}
	if got := tracker.List()[0]; got.Peak == nil || *got.Peak != 96 || got.PeakAt != start.Add(time.Second).UnixMilli() {
		t.Fatalf("unexpected peak: %+v", got)
	}
	// A short dip doesn't end the alert.
	tracker.Observe("a", disk(false, ""), start.Add(10*time.Second))
	tracker.Observe("a", signal, start.Add(20*time.Second))
	tracker.Observe("a", disk(false, ""), start.Add(2*time.Minute))
	if _, err := tracker.Acknowledge(1, "sam", "", time.Hour, start.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	tracker.Observe("a", signal, start.Add(3*time.Minute))
	tracker.Tick(start.Add(time.Hour))
	if got := told(); got != "opened acknowledged" {
		t.Fatalf("told %q", got)
	}
	tracker.Tick(start.Add(63 * time.Minute))
	tracker.Tick(start.Add(64 * time.Minute))
	tracker.Observe("a", disk(false, ""), start.Add(70*time.Minute))
	tracker.Observe("a", disk(false, ""), start.Add(71*time.Minute))
	if got := told(); got != "reminder resolved" {
		t.Fatalf("told %q", got)
	}
}
