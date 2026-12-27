// Package domain holds the types shared by collectors and both user interfaces.
package domain

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"
	"unicode"
)

// State says how much of a capability is usable on this computer.
type State string

const (
	Available   State = "available"
	Partial     State = "partial"
	Unsupported State = "unsupported"
	Permission  State = "permission_required"
	Unavailable State = "temporarily_unavailable"
)

// Status reports a capability's state with an optional explanation.
type Status struct {
	State  State  `json:"state"`
	Detail string `json:"detail"`
}

func OK() Status { return Status{State: Available} }

// StatusOf maps a collector error to a status without exposing raw error text,
// which can contain paths or arguments.
func StatusOf(err error, what string) Status {
	switch {
	case err == nil:
		return OK()
	case errors.Is(err, fs.ErrPermission) || errors.Is(err, os.ErrPermission) || mentionsDenied(err):
		return Status{Permission, "This account isn't allowed to read " + what + "."}
	case errors.Is(err, errors.ErrUnsupported) || strings.Contains(err.Error(), "not implemented"):
		return Status{Unsupported, "This system doesn't report " + what + "."}
	default:
		return Status{Unavailable, "Couldn't read " + what + "."}
	}
}

func mentionsDenied(err error) bool {
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "access is denied") || strings.Contains(text, "access denied") || strings.Contains(text, "permission denied")
}

// Usage is an amount used out of a total, in bytes.
type Usage struct {
	Used  uint64 `json:"used"`
	Total uint64 `json:"total"`
}

func (u Usage) Percent() float64 {
	if u.Total == 0 {
		return 0
	}
	return 100 * float64(u.Used) / float64(u.Total)
}

type Severity string

const (
	Info     Severity = "info"
	Warning  Severity = "warning"
	Critical Severity = "critical"
)

// Event is one entry in the timeline. Time is in Unix milliseconds.
type Event struct {
	ID       uint64   `json:"id"`
	Time     int64    `json:"time"`
	Severity Severity `json:"severity"`
	Category string   `json:"category"`
	Source   string   `json:"source"`
	Kind     string   `json:"kind"`
	Title    string   `json:"title"`
	Detail   string   `json:"detail"`
	Target   string   `json:"target"`
	PID      int32    `json:"pid"`
}

// Clean replaces control and formatting characters in text from the system.
func Clean(value string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return ' '
		}
		return r
	}, value))
}

// Ptr returns a pointer to value, used for readings that can be missing.
func Ptr[T any](value T) *T { return &value }

// Span writes a duration the way people read it, such as "2 h 5 min".
func Span(d time.Duration) string {
	switch {
	case d < time.Second:
		return "less than a second"
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	case d < time.Hour:
		return join(int(d.Minutes()), "min", int(d.Seconds())%60, "s")
	case d < 24*time.Hour:
		return join(int(d.Hours()), "h", int(d.Minutes())%60, "min")
	}
	return join(int(d.Hours())/24, "d", int(d.Hours())%24, "h")
}

func join(big int, bigUnit string, small int, smallUnit string) string {
	if small == 0 {
		return fmt.Sprintf("%d %s", big, bigUnit)
	}
	return fmt.Sprintf("%d %s %d %s", big, bigUnit, small, smallUnit)
}

// Bytes writes a size with binary units.
func Bytes(value uint64) string {
	if value < 1024 {
		return fmt.Sprintf("%d B", value)
	}
	size, units := float64(value)/1024, []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	i := 0
	for ; size >= 1024 && i < len(units)-1; i++ {
		size /= 1024
	}
	return fmt.Sprintf("%.1f %s", size, units[i])
}
