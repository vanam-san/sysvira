package events

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/inventory"
	"github.com/vanam-san/sysvira/internal/monitor"
	"github.com/vanam-san/sysvira/internal/sockets"
)

// Detector turns successive snapshots into events. The first snapshot of each
// kind is a baseline. It isn't safe for concurrent use.
type Detector struct {
	Emit  func(domain.Event)
	Rules func() map[string]config.Rule

	processes  map[int32]monitor.Process
	interfaces map[string]monitor.Interface
	ports      map[string]sockets.Socket
	volumes    map[string]monitor.Volume
	full       map[string]bool
	services   map[string]inventory.Item
	battery    *monitor.Battery
	batteryLow bool
	high       map[string]*exceeded
	folders    map[string]uint64
}

type exceeded struct {
	since    time.Time
	reported bool
}

// maxPerTick stops a build or script from flooding the timeline.
const maxPerTick = 20

func (d *Detector) emit(severity domain.Severity, category, kind, title, detail, target string, pid int32) {
	if rule, ok := d.Rules()[kind]; ok && !rule.Enabled {
		return
	}
	d.Emit(domain.Event{Severity: severity, Category: category, Source: "Sysvira", Kind: kind, Title: title, Detail: detail, Target: target, PID: pid})
}

func (d *Detector) Processes(rows []monitor.Process) {
	next := make(map[int32]monitor.Process, len(rows))
	var started, exited []monitor.Process
	for _, row := range rows {
		next[row.PID] = row
		if before, ok := d.processes[row.PID]; !ok || before.Started != row.Started {
			started = append(started, row)
		}
	}
	for pid, row := range d.processes {
		if now, ok := next[pid]; !ok || now.Started != row.Started {
			exited = append(exited, row)
		}
	}
	first := d.processes == nil
	d.processes = next
	if first {
		return
	}
	slices.SortFunc(exited, func(a, b monitor.Process) int { return int(a.PID) - int(b.PID) })
	d.report(started, "started")
	d.report(exited, "exited")
}

func (d *Detector) report(rows []monitor.Process, verb string) {
	for i, row := range rows {
		if i == maxPerTick {
			d.emit(domain.Info, "Processes", "process", fmt.Sprintf("%d more processes %s", len(rows)-i, verb), "", "", 0)
			return
		}
		detail := "PID " + strconv.Itoa(int(row.PID))
		if row.User != "" {
			detail += ", user " + row.User
		}
		d.emit(domain.Info, "Processes", "process", row.Name+" "+verb, detail, row.Name, row.PID)
	}
}

// Load watches total CPU and memory. top names the busiest process.
func (d *Detector) Load(kind, label string, percent *float64, top string, now time.Time) {
	rule := d.Rules()[kind]
	if d.high == nil {
		d.high = map[string]*exceeded{}
	}
	if percent == nil {
		return
	}
	current := d.high[kind]
	if *percent < float64(rule.Threshold) {
		if current != nil && current.reported {
			d.emit(domain.Info, "Performance", kind, label+" use is back to normal", fmt.Sprintf("Now %.0f%%", *percent), label, 0)
		}
		delete(d.high, kind)
		return
	}
	if current == nil {
		current = &exceeded{since: now}
		d.high[kind] = current
	}
	if held := now.Sub(current.since); !current.reported && held >= time.Duration(rule.Seconds)*time.Second {
		current.reported = true
		detail := fmt.Sprintf("Above %d%% for %s", rule.Threshold, domain.Span(held))
		if top != "" {
			detail += ". Highest: " + top
		}
		d.emit(domain.Warning, "Performance", kind, label+" use is high", detail, label, 0)
	}
}

func (d *Detector) Interfaces(rows []monitor.Interface) {
	next := make(map[string]monitor.Interface, len(rows))
	for _, row := range rows {
		next[row.Name] = row
		if d.interfaces == nil {
			continue
		}
		before, ok := d.interfaces[row.Name]
		switch {
		case !ok:
			d.emit(domain.Info, "Network", "network", row.Name+" was added", "", row.Name, 0)
		case before.Up && !row.Up:
			d.emit(domain.Warning, "Network", "network", row.Name+" disconnected", "", row.Name, 0)
		case !before.Up && row.Up:
			d.emit(domain.Info, "Network", "network", row.Name+" connected", "", row.Name, 0)
		case !slices.Equal(before.Addresses, row.Addresses):
			d.emit(domain.Info, "Network", "network", row.Name+" changed address", "", row.Name, 0)
		}
	}
	for name := range d.interfaces {
		if _, ok := next[name]; !ok {
			d.emit(domain.Info, "Network", "network", name+" was removed", "", name, 0)
		}
	}
	d.interfaces = next
}

func (d *Detector) Ports(rows []sockets.Socket) {
	next := map[string]sockets.Socket{}
	for _, row := range rows {
		if row.Listening() {
			// IPv4 and IPv6 listeners on one port count as one.
			next[strconv.Itoa(int(row.LocalPort))+"|"+strconv.Itoa(int(row.PID))] = row
		}
	}
	name := func(row sockets.Socket) string {
		if row.Process == "" {
			return "an unknown process"
		}
		return row.Process
	}
	if d.ports != nil {
		for key, row := range next {
			if _, ok := d.ports[key]; !ok {
				d.emit(domain.Info, "Network", "port", fmt.Sprintf("Port %d opened by %s", row.LocalPort, name(row)), "Listening on "+row.LocalIP, strconv.Itoa(int(row.LocalPort)), row.PID)
			}
		}
		for key, row := range d.ports {
			if _, ok := next[key]; !ok {
				d.emit(domain.Info, "Network", "port", fmt.Sprintf("Port %d closed by %s", row.LocalPort, name(row)), "", strconv.Itoa(int(row.LocalPort)), row.PID)
			}
		}
	}
	d.ports = next
}

func (d *Detector) Volumes(rows []monitor.Volume) {
	limit := float64(d.Rules()["disk"].Threshold)
	if d.full == nil {
		d.full = map[string]bool{}
	}
	next := make(map[string]monitor.Volume, len(rows))
	for _, row := range rows {
		next[row.Name] = row
		if _, ok := d.volumes[row.Name]; !ok && d.volumes != nil {
			d.emit(domain.Info, "Storage", "drive", row.Name+" was connected", "", row.Name, 0)
		}
		if row.Usage.Total == 0 || row.ReadOnly {
			continue
		}
		percent := 100 * float64(row.Usage.Used) / float64(row.Usage.Total)
		switch {
		case percent >= limit && !d.full[row.Name]:
			d.full[row.Name] = true
			severity := domain.Warning
			if percent >= 97 {
				severity = domain.Critical
			}
			d.emit(severity, "Storage", "disk", fmt.Sprintf("%s is %.0f%% full", row.Name, percent), "", row.Name, 0)
		// The gap stops repeated events when use hovers at the limit.
		case percent < limit-2 && d.full[row.Name]:
			delete(d.full, row.Name)
			d.emit(domain.Info, "Storage", "disk", row.Name+" has free space again", fmt.Sprintf("Now %.0f%% full", percent), row.Name, 0)
		}
	}
	for name := range d.volumes {
		if _, ok := next[name]; !ok {
			delete(d.full, name)
			d.emit(domain.Info, "Storage", "drive", name+" was disconnected", "", name, 0)
		}
	}
	d.volumes = next
}

func (d *Detector) Battery(now monitor.Battery) {
	if !now.Present {
		return
	}
	if d.battery != nil && d.battery.PluggedIn != now.PluggedIn {
		title := "Charger disconnected"
		if now.PluggedIn {
			title = "Charger connected"
		}
		d.emit(domain.Info, "Power", "power", title, "", "Battery", 0)
	}
	if now.Percent != nil {
		limit := float64(d.Rules()["battery"].Threshold)
		if *now.Percent <= limit && !now.PluggedIn && !d.batteryLow {
			d.batteryLow = true
			d.emit(domain.Warning, "Power", "battery", fmt.Sprintf("Battery is at %.0f%%", *now.Percent), "", "Battery", 0)
		}
		if now.PluggedIn || *now.Percent > limit+3 {
			d.batteryLow = false
		}
	}
	d.battery = &now
}

func (d *Detector) Services(group inventory.Group) {
	if len(group.Items) == 0 {
		return
	}
	next := make(map[string]inventory.Item, len(group.Items))
	count := 0
	for _, item := range group.Items {
		next[item.ID] = item
		before, ok := d.services[item.ID]
		if d.services == nil || count >= maxPerTick || ok && before.State == item.State {
			continue
		}
		count++
		severity, title := domain.Info, item.Name+" is now "+item.State
		if !ok {
			title = item.Name + " was added"
		}
		if item.State == "failed" {
			severity = domain.Warning
		}
		d.emit(severity, "Services", "service", title, item.Detail, item.ID, 0)
	}
	for id, item := range d.services {
		if _, ok := next[id]; !ok && count < maxPerTick {
			count++
			d.emit(domain.Info, "Services", "service", item.Name+" was removed", item.Detail, id, 0)
		}
	}
	d.services = next
}

// Folder compares a watched folder's size with the last reported size.
func (d *Detector) Folder(path string, size uint64) {
	if d.folders == nil {
		d.folders = map[string]uint64{}
	}
	before, ok := d.folders[path]
	if !ok || size < before {
		d.folders[path] = size
		return
	}
	limit := float64(d.Rules()["folder"].Threshold)
	grown := size - before
	if grown >= 10<<20 && float64(grown) >= float64(before)*limit/100 {
		d.folders[path] = size
		d.emit(domain.Warning, "Storage", "folder", "A watched folder grew quickly", fmt.Sprintf("%s grew by %d MiB", path, grown>>20), path, 0)
	}
}
