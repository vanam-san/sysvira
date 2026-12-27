// Package alerts keeps problems that need attention until they end.
//
// An event says that something happened once. An alert stays open while the
// problem lasts, can be acknowledged by a person, and resolves by itself when
// the reading is back to normal.
package alerts

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/domain"
)

type State string

const (
	Open         State = "open"
	Acknowledged State = "acknowledged"
	Resolved     State = "resolved"
)

const (
	// MaxResolved bounds how many ended alerts are kept.
	MaxResolved = 1000
	maxSteps    = 50
	maxNote     = 500
	// ReminderEvery is how often an open alert notifies again.
	ReminderEvery = 30 * time.Minute
	// TestLasts is how long a test alert stays before it resolves itself.
	TestLasts = 2 * time.Minute
	// testSettles is how long it stays after someone acknowledges it.
	testSettles = 5 * time.Second

	testKind = "test"
)

// Signal is the current state of one condition. Detectors send it after every
// reading, so alerts also end correctly after a restart.
type Signal struct {
	Active   bool
	Kind     string
	Target   string
	Severity domain.Severity
	Title    string
	Detail   string
	// Value is the reading as a percentage, or nil when there is none.
	Value *float64
}

// Step is one entry in an alert's history.
type Step struct {
	Time int64  `json:"time"`
	What string `json:"what"` // opened, worse, acknowledged, reminded or resolved
	By   string `json:"by"`
	Note string `json:"note"`
}

// Alert is one problem. Times are in Unix milliseconds, and zero means never.
type Alert struct {
	ID           uint64          `json:"id"`
	Machine      string          `json:"machine"`
	Kind         string          `json:"kind"`
	Target       string          `json:"target"`
	Severity     domain.Severity `json:"severity"`
	Title        string          `json:"title"`
	Detail       string          `json:"detail"`
	State        State           `json:"state"`
	Started      int64           `json:"started"`
	Acknowledged int64           `json:"acknowledged"`
	By           string          `json:"by"`
	Note         string          `json:"note"`
	Resolved     int64           `json:"resolved"`
	Reminded     int64           `json:"reminded"`
	// RemindAt is when to notify again about an acknowledged alert.
	RemindAt int64 `json:"remindAt"`
	// Peak is the furthest reading from normal.
	Peak   *float64 `json:"peak"`
	PeakAt int64    `json:"peakAt"`
	// Normal is since when the reading has been back to normal.
	Normal int64  `json:"normal"`
	Steps  []Step `json:"steps"`
}

// Reason says why a listener is told about an alert.
type Reason string

const (
	Opened   Reason = "opened"
	Worse    Reason = "worse"
	Reminder Reason = "reminder"
	Ended    Reason = "resolved"
	Seen     Reason = "acknowledged"
)

var (
	ErrNotFound = errors.New("this alert no longer exists")
	ErrResolved = errors.New("this alert is already resolved")
)

type key struct{ machine, kind, target string }

// Tracker owns every alert. It is safe for concurrent use.
type Tracker struct {
	path     string
	onChange func(Alert, Reason)

	mu       sync.Mutex
	reminder time.Duration
	settle   time.Duration
	next     uint64
	active   map[key]*Alert
	resolved []Alert // oldest first
	modified bool
}

// New loads saved alerts from path. An empty path keeps them in memory only.
// onChange runs without any lock held.
func New(path string, onChange func(Alert, Reason)) *Tracker {
	t := &Tracker{path: path, onChange: onChange, active: map[key]*Alert{}, reminder: ReminderEvery}
	if path == "" {
		return t
	}
	var saved []Alert
	if data, err := os.ReadFile(path); err != nil || json.Unmarshal(data, &saved) != nil {
		return t
	}
	for _, alert := range saved {
		t.next = max(t.next, alert.ID)
		if alert.State == Resolved {
			t.resolved = append(t.resolved, alert)
		} else {
			t.active[alert.key()] = &alert
		}
	}
	t.trim()
	return t
}

// Configure sets how often open alerts notify again, where zero means never,
// and how long a reading must be normal before its alert resolves.
func (t *Tracker) Configure(reminder, settle time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reminder, t.settle = reminder, settle
}

func (a *Alert) key() key { return key{a.Machine, a.Kind, a.Target} }

func (a *Alert) step(now time.Time, what, by, note string) {
	a.Steps = append(a.Steps, Step{now.UnixMilli(), what, by, note})
	if extra := len(a.Steps) - maxSteps; extra > 0 {
		// Keep the first step, which says when the problem began.
		a.Steps = append(a.Steps[:1:1], a.Steps[extra+1:]...)
	}
}

func (a *Alert) clone() Alert {
	copied := *a
	copied.Steps = slices.Clone(a.Steps)
	return copied
}

func rank(s domain.Severity) int {
	return slices.Index([]domain.Severity{domain.Info, domain.Warning, domain.Critical}, s)
}

type change struct {
	alert  Alert
	reason Reason
}

func (t *Tracker) tell(changes ...change) {
	if t.onChange == nil {
		return
	}
	for _, c := range changes {
		t.onChange(c.alert, c.reason)
	}
}

// Observe applies a condition's current state.
func (t *Tracker) Observe(machine string, s Signal, now time.Time) {
	t.mu.Lock()
	id := key{machine, s.Kind, s.Target}
	alert := t.active[id]
	var changed []change
	switch {
	case !s.Active && alert != nil && t.settle > 0 && alert.Normal == 0:
		alert.Normal, t.modified = now.UnixMilli(), true
	case !s.Active && alert != nil && now.UnixMilli()-alert.Normal < t.settle.Milliseconds():
	case !s.Active && alert != nil:
		changed = append(changed, t.end(alert, s.Detail, now))
	case s.Active && alert == nil:
		t.next++
		alert = &Alert{ID: t.next, Machine: machine, Kind: s.Kind, Target: s.Target, Severity: s.Severity, Title: s.Title, Detail: s.Detail, State: Open, Started: now.UnixMilli(), Reminded: now.UnixMilli()}
		alert.measure(s, now)
		alert.step(now, "opened", "", s.Detail)
		t.active[id], t.modified = alert, true
		changed = append(changed, change{alert.clone(), Opened})
	case s.Active:
		alert.Normal = 0
		alert.measure(s, now)
		if alert.Title != s.Title || alert.Detail != s.Detail {
			alert.Title, alert.Detail, t.modified = s.Title, s.Detail, true
		}
		// Severity only rises, so a reading that hovers at a limit can't flap.
		if rank(s.Severity) > rank(alert.Severity) {
			alert.Severity, alert.State, alert.Reminded = s.Severity, Open, now.UnixMilli()
			alert.Acknowledged, alert.By, alert.Note, alert.RemindAt = 0, "", "", 0
			alert.step(now, "worse", "", s.Detail)
			changed = append(changed, change{alert.clone(), Worse})
		}
	}
	t.mu.Unlock()
	t.tell(changed...)
}

func (a *Alert) measure(s Signal, now time.Time) {
	// A battery gets worse as it goes down. Everything else goes up.
	if s.Value != nil && (a.Peak == nil || (*s.Value > *a.Peak) != (a.Kind == "battery") && *s.Value != *a.Peak) {
		value := *s.Value
		a.Peak, a.PeakAt = &value, now.UnixMilli()
	}
}

func (t *Tracker) end(alert *Alert, detail string, now time.Time) change {
	alert.State, alert.Resolved = Resolved, now.UnixMilli()
	alert.step(now, "resolved", "", detail)
	delete(t.active, alert.key())
	t.resolved = append(t.resolved, alert.clone())
	t.trim()
	t.modified = true
	return change{alert.clone(), Ended}
}

func (t *Tracker) trim() {
	if extra := len(t.resolved) - MaxResolved; extra > 0 {
		t.resolved = slices.Clone(t.resolved[extra:])
	}
}

// endWhere resolves every active alert that matches.
func (t *Tracker) endWhere(detail string, now time.Time, match func(*Alert) bool) {
	t.mu.Lock()
	var changed []change
	for _, alert := range t.active {
		if match(alert) {
			changed = append(changed, t.end(alert, detail, now))
		}
	}
	t.mu.Unlock()
	t.tell(changed...)
}

// Present resolves alerts about things that are gone, such as a removed drive.
func (t *Tracker) Present(machine, kind string, targets map[string]bool, now time.Time) {
	t.EndOthers(machine, kind, targets, "No longer present", now)
}

// EndOthers resolves alerts of a kind whose target isn't in the list.
func (t *Tracker) EndOthers(machine, kind string, targets map[string]bool, detail string, now time.Time) {
	t.endWhere(detail, now, func(a *Alert) bool {
		return a.Machine == machine && a.Kind == kind && !targets[a.Target]
	})
}

// EndAll resolves every alert of a machine.
func (t *Tracker) EndAll(machine, detail string, now time.Time) {
	t.endWhere(detail, now, func(a *Alert) bool { return a.Machine == machine })
}

// Disable resolves alerts whose rule was turned off.
func (t *Tracker) Disable(machine, kind string, now time.Time) {
	t.endWhere("The rule was turned off", now, func(a *Alert) bool { return a.Machine == machine && a.Kind == kind })
}

// Forget removes everything about a machine.
func (t *Tracker) Forget(machine string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id := range t.active {
		if id.machine == machine {
			delete(t.active, id)
		}
	}
	t.resolved = slices.DeleteFunc(t.resolved, func(a Alert) bool { return a.Machine == machine })
	t.modified = true
}

// Acknowledge records that a person is looking at an alert. It stops reminders
// and changes nothing on the computer. again asks for one more notification
// after that time if the problem is still there, and zero means never.
func (t *Tracker) Acknowledge(id uint64, by, note string, again time.Duration, now time.Time) (Alert, error) {
	note = domain.Clean(note)
	if runes := []rune(note); len(runes) > maxNote {
		note = string(runes[:maxNote])
	}
	t.mu.Lock()
	var alert *Alert
	for _, item := range t.active {
		if item.ID == id {
			alert = item
		}
	}
	if alert == nil {
		known := slices.ContainsFunc(t.resolved, func(a Alert) bool { return a.ID == id })
		t.mu.Unlock()
		if known {
			return Alert{}, ErrResolved
		}
		return Alert{}, ErrNotFound
	}
	alert.State, alert.Acknowledged, alert.By, alert.Note = Acknowledged, now.UnixMilli(), by, note
	alert.RemindAt = 0
	if again > 0 {
		alert.RemindAt = now.Add(again).UnixMilli()
	}
	alert.step(now, "acknowledged", by, note)
	t.modified = true
	result := alert.clone()
	t.mu.Unlock()
	t.tell(change{result, Seen})
	return result, nil
}

// Test opens a harmless alert, so people can check that notifications arrive.
// It resolves by itself.
func (t *Tracker) Test(machine, by string, now time.Time) Alert {
	t.Observe(machine, Signal{Active: true, Kind: testKind, Target: testKind, Severity: domain.Warning, Title: "Test alert", Detail: "Sent by " + by + ". Nothing is wrong."}, now)
	t.mu.Lock()
	defer t.mu.Unlock()
	if alert := t.active[key{machine, testKind, testKind}]; alert != nil {
		return alert.clone()
	}
	return Alert{}
}

// Tick sends reminders and ends test alerts. Call it about once a second to
// once a minute.
func (t *Tracker) Tick(now time.Time) {
	t.mu.Lock()
	var changed []change
	for _, alert := range t.active {
		if alert.Kind == testKind && (now.UnixMilli()-alert.Started >= TestLasts.Milliseconds() || alert.State == Acknowledged && now.UnixMilli()-alert.Acknowledged >= testSettles.Milliseconds()) {
			changed = append(changed, t.end(alert, "The test is finished", now))
		} else if alert.State == Open && t.reminder > 0 && now.UnixMilli()-alert.Reminded >= t.reminder.Milliseconds() || alert.RemindAt > 0 && now.UnixMilli() >= alert.RemindAt {
			alert.Reminded, alert.RemindAt, t.modified = now.UnixMilli(), 0, true
			changed = append(changed, change{alert.clone(), Reminder})
		}
	}
	t.mu.Unlock()
	t.tell(changed...)
}

// List returns active alerts, most severe first, then resolved ones, newest
// first.
func (t *Tracker) List() []Alert {
	t.mu.Lock()
	defer t.mu.Unlock()
	result := make([]Alert, 0, len(t.active)+len(t.resolved))
	for _, alert := range t.active {
		result = append(result, alert.clone())
	}
	slices.SortFunc(result, func(a, b Alert) int {
		if a.State != b.State {
			return map[State]int{Open: 0, Acknowledged: 1}[a.State] - map[State]int{Open: 0, Acknowledged: 1}[b.State]
		}
		if a.Severity != b.Severity {
			return rank(b.Severity) - rank(a.Severity)
		}
		return int(b.ID) - int(a.ID)
	})
	for i := len(t.resolved) - 1; i >= 0; i-- {
		result = append(result, t.resolved[i].clone())
	}
	return result
}

// Add puts a finished or running alert in place. Sample data uses it.
func (t *Tracker) Add(alert Alert) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.next++
	alert.ID = t.next
	if alert.State == Resolved {
		t.resolved = append(t.resolved, alert)
	} else {
		t.active[alert.key()] = &alert
	}
}

// Save writes the alerts if they changed since the last save.
func (t *Tracker) Save() error {
	t.mu.Lock()
	if t.path == "" || !t.modified {
		t.mu.Unlock()
		return nil
	}
	all := slices.Clone(t.resolved)
	for _, alert := range t.active {
		all = append(all, *alert)
	}
	data, err := json.Marshal(all)
	t.modified = false
	t.mu.Unlock()
	if err == nil {
		err = config.WriteFile(t.path, data)
	}
	if err != nil {
		t.mu.Lock()
		t.modified = true
		t.mu.Unlock()
	}
	return err
}
