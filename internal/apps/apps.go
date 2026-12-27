// Package apps groups processes into the apps people recognise and keeps the
// biggest ones.
package apps

import (
	"path"
	"slices"
	"strings"

	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/monitor"
	"github.com/vanam-san/sysvira/internal/sockets"
)

// Other holds everything that isn't listed by itself, including use that the
// system couldn't match to a process.
const Other = "Other"

// App is what a group of processes uses. CPU is a share of the whole computer,
// and rates are bytes a second. Nil means the reading isn't available.
type App struct {
	Name        string   `json:"name"`
	CPU         *float64 `json:"cpu"`
	Memory      *float64 `json:"memory"`
	Network     *float64 `json:"network"`
	Disk        *float64 `json:"disk"`
	Processes   int      `json:"processes"`
	Connections int      `json:"connections"`
}

// Totals are the readings for the whole computer.
type Totals struct{ CPU, Memory, Network, Disk *float64 }

// Name returns the app a process belongs to. Copies of one program share a
// name, and helpers such as "postgres: writer" join their program.
func Name(process string) string {
	name, _, _ := strings.Cut(process, ":")
	if strings.HasPrefix(name, "kworker/") {
		name = "kworker"
	}
	name = strings.TrimSpace(name)
	if lower := strings.ToLower(name); strings.HasSuffix(lower, ".exe") {
		name = name[:len(name)-4]
	}
	if base := path.Base(name); base != "." && base != "/" {
		name = base
	}
	if name == "" {
		return "unavailable"
	}
	return name
}

func add(total **float64, value float64) {
	if *total == nil {
		*total = new(float64)
	}
	**total += value
}

// Group adds up processes by app. measured says whether the system counts
// network traffic for each connection.
func Group(rows []monitor.Process, cores int, connections []sockets.Socket, measured bool) []App {
	byName := map[string]*App{}
	owner := make(map[int32]*App, len(rows))
	for _, row := range rows {
		name := Name(row.Name)
		// Windows and Linux differ in letter case for one program.
		id := strings.ToLower(name)
		app := byName[id]
		if app == nil {
			app = &App{Name: name}
			byName[id] = app
		}
		owner[row.PID] = app
		app.Processes++
		if row.CPUAvailable {
			add(&app.CPU, row.CPU/float64(max(1, cores)))
		}
		if row.MemoryAvailable {
			add(&app.Memory, float64(row.Bytes))
		}
		if row.RatesAvailable {
			add(&app.Disk, row.ReadRate+row.WriteRate)
		}
		if measured {
			add(&app.Network, 0)
		}
	}
	for _, row := range connections {
		app := owner[row.PID]
		if app == nil || row.Listening() || row.RemoteIP == "" {
			continue
		}
		app.Connections++
		// Interface totals leave out loopback traffic, so this does too.
		if row.Down != nil && row.Up != nil && !row.Local() {
			add(&app.Network, *row.Down+*row.Up)
		}
	}
	result := make([]App, 0, len(byName))
	for _, app := range byName {
		result = append(result, *app)
	}
	return result
}

var metrics = []func(*App) **float64{
	func(a *App) **float64 { return &a.CPU },
	func(a *App) **float64 { return &a.Memory },
	func(a *App) **float64 { return &a.Network },
	func(a *App) **float64 { return &a.Disk },
}

func value(p *float64) float64 {
	if p == nil {
		return -1
	}
	return *p
}

// Top keeps the biggest apps of each reading and folds the rest into Other.
// With totals, Other also covers use that no process accounts for.
func Top(list []App, totals Totals, each int) []App {
	keep := map[string]bool{}
	for _, metric := range metrics {
		sorted := slices.Clone(list)
		slices.SortFunc(sorted, func(a, b App) int {
			x, y := value(*metric(&a)), value(*metric(&b))
			switch {
			case x > y:
				return -1
			case x < y:
				return 1
			}
			return strings.Compare(a.Name, b.Name)
		})
		for _, app := range sorted[:min(each, len(sorted))] {
			if value(*metric(&app)) > 0 {
				keep[app.Name] = true
			}
		}
	}
	delete(keep, Other)
	other := App{Name: Other}
	result := []App{}
	for _, app := range list {
		if keep[app.Name] {
			result = append(result, app)
			continue
		}
		other.Processes += app.Processes
		other.Connections += app.Connections
		for _, metric := range metrics {
			if v := *metric(&app); v != nil {
				add(metric(&other), *v)
			}
		}
	}
	for i, total := range []*float64{totals.CPU, totals.Memory, totals.Network, totals.Disk} {
		if total == nil {
			continue
		}
		rest := *total
		for _, app := range result {
			if v := *metrics[i](&app); v != nil {
				rest -= *v
			}
		}
		*metrics[i](&other) = domain.Ptr(max(0, rest))
	}
	slices.SortFunc(result, func(a, b App) int {
		if x, y := value(a.CPU), value(b.CPU); x != y {
			if x > y {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return append(result, other)
}
