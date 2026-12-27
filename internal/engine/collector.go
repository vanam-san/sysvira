package engine

import (
	"context"

	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/events"
	"github.com/vanam-san/sysvira/internal/inventory"
	"github.com/vanam-san/sysvira/internal/monitor"
	"github.com/vanam-san/sysvira/internal/sockets"
)

// Collector is everything the engine reads from the computer. Live reads the
// real system; Demo returns sample data for tests and screenshots.
type Collector interface {
	Metrics(context.Context) monitor.Metrics
	Host(context.Context) monitor.Host
	Processes(context.Context) monitor.Processes
	Hardware(context.Context) monitor.Hardware
	Sockets(context.Context, sockets.Owner) sockets.List
	Traffic(context.Context) (sockets.Traffic, domain.Status)
	Services(context.Context) inventory.Group
	Inventory(context.Context) inventory.Inventory
	Health(context.Context) ([]monitor.DiskHealth, domain.Status)
	Containers(context.Context) ([]monitor.Container, domain.Status)
	Inspect(ctx context.Context, pid int32, started int64) monitor.Inspection
	CommandLine(ctx context.Context, pid int32, started int64) (string, domain.Status)
	WhoUses(ctx context.Context, path string) ([]monitor.FileUser, domain.Status)
	Watch(context.Context, events.Hooks)
}

// Live reads the real system.
type Live struct{}

func (Live) Metrics(ctx context.Context) monitor.Metrics     { return monitor.ReadMetrics(ctx) }
func (Live) Host(ctx context.Context) monitor.Host           { return monitor.ReadHost(ctx) }
func (Live) Processes(ctx context.Context) monitor.Processes { return monitor.ReadProcesses(ctx) }
func (Live) Hardware(ctx context.Context) monitor.Hardware   { return monitor.ReadHardware(ctx) }
func (Live) Sockets(ctx context.Context, owner sockets.Owner) sockets.List {
	return sockets.Read(ctx, owner)
}
func (Live) Traffic(ctx context.Context) (sockets.Traffic, domain.Status) {
	return sockets.ReadTraffic(ctx)
}
func (Live) Services(ctx context.Context) inventory.Group      { return inventory.Services(ctx) }
func (Live) Inventory(ctx context.Context) inventory.Inventory { return inventory.Read(ctx) }
func (Live) Health(ctx context.Context) ([]monitor.DiskHealth, domain.Status) {
	return monitor.ReadDiskHealth(ctx)
}
func (Live) Containers(ctx context.Context) ([]monitor.Container, domain.Status) {
	return monitor.ReadContainers(ctx)
}
func (Live) Inspect(ctx context.Context, pid int32, started int64) monitor.Inspection {
	return monitor.Inspect(ctx, pid, started)
}
func (Live) CommandLine(ctx context.Context, pid int32, started int64) (string, domain.Status) {
	return monitor.CommandLine(ctx, pid, started)
}
func (Live) WhoUses(ctx context.Context, path string) ([]monitor.FileUser, domain.Status) {
	return monitor.WhoUses(ctx, path)
}
func (Live) Watch(ctx context.Context, hooks events.Hooks) { events.Watch(ctx, hooks) }
