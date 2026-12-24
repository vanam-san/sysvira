package events

import (
	"fmt"
	"sync"
	"time"

	"github.com/vanam-san/sysvira/internal/domain"
)

// Hooks connects the operating system's own event sources to the engine.
type Hooks struct {
	// Emit records an event.
	Emit func(domain.Event)
	// Changed asks the engine to re-read something now, such as services.
	Changed func(what string)
	// Report publishes whether a source works on this computer.
	Report func(source string, status domain.Status)
}

// limiter drops repeats and caps a noisy source at a number of events a minute.
type limiter struct {
	mu      sync.Mutex
	window  time.Time
	count   int
	dropped int
	recent  map[string]time.Time
}

const maxPerMinute = 30

// allow reports whether to record an event. It also returns how many events the
// previous minute dropped.
func (l *limiter) allow(key string, now time.Time) (ok bool, dropped int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.window) >= time.Minute {
		dropped = l.dropped
		l.window, l.count, l.dropped = now, 0, 0
		for name, at := range l.recent {
			if now.Sub(at) > 5*time.Minute {
				delete(l.recent, name)
			}
		}
	}
	if l.recent == nil {
		l.recent = map[string]time.Time{}
	}
	if at, seen := l.recent[key]; seen && now.Sub(at) < 5*time.Minute {
		return false, dropped
	}
	if l.count >= maxPerMinute {
		l.dropped++
		return false, dropped
	}
	l.count++
	l.recent[key] = now
	return true, dropped
}

func (l *limiter) emit(hooks Hooks, event domain.Event) {
	ok, dropped := l.allow(event.Source+event.Title+event.Detail, time.Now())
	if dropped > 0 {
		hooks.Emit(domain.Event{Severity: domain.Info, Category: event.Category, Source: event.Source, Kind: event.Kind, Title: fmt.Sprintf("%d more log entries were skipped", dropped)})
	}
	if ok {
		hooks.Emit(event)
	}
}

func short(text string, limit int) string {
	text = domain.Clean(text)
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit-1]) + "…"
	}
	return text
}

func powerEvent(sleeping bool, source string) domain.Event {
	title := "Computer woke up"
	if sleeping {
		title = "Computer is going to sleep"
	}
	return domain.Event{Severity: domain.Info, Category: "Power", Source: source, Kind: "power", Title: title, Target: "Power"}
}

func sessionEvent(title, source string) domain.Event {
	return domain.Event{Severity: domain.Info, Category: "Sessions", Source: source, Kind: "session", Title: title, Target: "Session"}
}
