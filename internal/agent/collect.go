package agent

import (
	"context"
	"maps"
	"time"

	"github.com/vanam-san/sysvira/internal/apps"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/inventory"
	"github.com/vanam-san/sysvira/internal/monitor"
	"github.com/vanam-san/sysvira/internal/protocol"
	"github.com/vanam-san/sysvira/internal/sockets"
)

const (
	appsEach       = 8 // per kind of use, before "Other"
	maxFailed      = 50
	maxConnections = 5000
)

// mean averages the values that are present.
func mean(values []*float64) *float64 {
	sum, count := 0.0, 0
	for _, value := range values {
		if value != nil {
			sum += *value
			count++
		}
	}
	if count == 0 {
		return nil
	}
	return domain.Ptr(sum / float64(count))
}

// reading averages the samples since the last reading, so short peaks between
// reports still count.
func (a *Agent) reading(ctx context.Context) (protocol.Reading, bool) {
	view := a.engine.Overview(1)
	if !view.Ready {
		return protocol.Reading{}, false
	}
	s := view.Series
	from := 0
	for from < len(s.Times) && s.Times[from] <= a.lastRead {
		from++
	}
	if from == len(s.Times) {
		return protocol.Reading{}, false
	}
	a.lastRead = s.Times[len(s.Times)-1]
	r := protocol.Reading{
		Time: time.Now().UnixMilli(), CPU: mean(s.CPU[from:]), GPU: mean(s.GPU[from:]), Down: mean(s.Down[from:]), Up: mean(s.Up[from:]), Read: mean(s.Read[from:]), Write: mean(s.Write[from:]),
	}
	if view.Memory != nil {
		r.Memory, r.Total = domain.Ptr(float64(view.Memory.Used)), domain.Ptr(float64(view.Memory.Total))
	}
	if len(view.Load) > 0 {
		r.Load = &view.Load[0]
	}
	for _, sensor := range view.Hardware.Sensors {
		if sensor.Kind == "temperature" && (r.Hot == nil || sensor.Value > *r.Hot) {
			r.Hot = domain.Ptr(sensor.Value)
		}
	}
	if a.config.Shares.Apps {
		r.Apps, _ = a.engine.Apps(appsEach)
	}
	if a.config.Shares.Containers {
		if list, status := a.readContainers(ctx); status.State == domain.Available {
			for _, c := range list {
				if c.CPU != nil || c.Memory != nil {
					r.Containers = append(r.Containers, apps.App{Name: c.Name, CPU: c.CPU, Memory: c.Memory, Network: c.Network, Disk: c.Disk, Processes: 1})
				}
			}
			r.Containers = apps.Top(r.Containers, apps.Totals{}, appsEach)
		}
	}
	return r, true
}

func (a *Agent) readContainers(ctx context.Context) ([]monitor.ContainerUse, domain.Status) {
	a.containers.Lock()
	defer a.containers.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return a.reader.Read(ctx)
}

// info needs a.mu.
func (a *Agent) info() protocol.Info {
	view := a.engine.Overview(0)
	info := protocol.Info{
		Name: a.config.Name, OS: view.Host.OS, Kernel: view.Host.Version, Arch: view.Host.Arch, System: view.Host.System, App: a.options.Version, Cores: len(view.Cores), Uptime: view.Host.Uptime,
		Load: view.Load, Swap: view.Swap, Processes: view.Processes, Volumes: view.Volumes, Sensors: view.Hardware.Sensors, GPUs: view.Hardware.GPUs, Battery: view.Hardware.Battery,
		Disks: a.disks, Interfaces: view.Interfaces, Services: a.failed, Statuses: maps.Clone(view.Statuses), Shares: a.config.Shares,
	}
	if !a.config.Shares.Connections {
		for i := range info.Interfaces {
			info.Interfaces[i].Addresses = []string{}
		}
	}
	if a.config.Shares.Apps {
		_, info.Statuses["traffic"] = a.engine.Apps(1)
	}
	return info
}

func (a *Agent) services(ctx context.Context) *protocol.ServiceCount {
	group := a.engine.Services(ctx)
	if group.Status.State != domain.Available && group.Status.State != domain.Partial {
		return nil
	}
	count := &protocol.ServiceCount{Total: len(group.Items), Failed: []inventory.Item{}}
	for _, item := range group.Items {
		switch item.State {
		case "running":
			count.Running++
		case "failed":
			if len(count.Failed) < maxFailed {
				count.Failed = append(count.Failed, item)
			}
		}
	}
	return count
}

func (a *Agent) onEvent(event domain.Event, _ bool) {
	event, ok := shareEvent(event, a.config.Shares)
	if !ok {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, event)
	if extra := len(a.events) - maxEvents; extra > 0 {
		a.events = append([]domain.Event(nil), a.events[extra:]...)
	}
}

// shareEvent removes what this computer doesn't share from an event.
func shareEvent(event domain.Event, shares protocol.Shares) (domain.Event, bool) {
	if !shares.Events {
		return event, false
	}
	switch event.Kind {
	case "folder", "test": // names a folder
		return event, false
	case "process", "port": // name an app
		if !shares.Apps {
			return event, false
		}
	case "service":
		if !shares.Services {
			return event, false
		}
	case "high_cpu", "high_mem": // can name the busiest app
		if !shares.Apps {
			event.Detail, event.PID = "", 0
		}
	case "system":
		// Log text can hold paths, arguments and addresses.
		if event.Category != "Memory" {
			event.Detail = ""
		}
	}
	return event, true
}

// list returns a live list, or false when it isn't shared.
func (a *Agent) list(ctx context.Context, kind string) (any, bool) {
	shares := a.config.Shares
	switch {
	case kind == protocol.Processes && shares.Apps:
		return a.engine.Processes(), true
	case kind == protocol.Connections && shares.Connections:
		list := a.engine.Sockets()
		rows := make([]sockets.Socket, min(len(list.Rows), maxConnections))
		copy(rows, list.Rows)
		if !shares.Apps {
			for i := range rows {
				rows[i].Process, rows[i].PID, rows[i].User = "", 0, ""
			}
		}
		return sockets.List{Rows: rows, Status: list.Status}, true
	case kind == protocol.Containers && shares.Containers:
		rows, status := a.readContainers(ctx)
		if rows == nil {
			rows = []monitor.ContainerUse{}
		}
		return protocol.ContainerList{Rows: rows, Status: status}, true
	case kind == protocol.Services && shares.Services:
		ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		return a.engine.Inventory(ctx), true
	}
	return nil, false
}
