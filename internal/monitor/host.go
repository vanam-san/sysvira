package monitor

import (
	"context"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/net"

	"github.com/vanam-san/sysvira/internal/domain"
)

type Counters struct {
	Name    string
	In, Out uint64
}

type Volume struct {
	Name, Device, Type  string
	Usage               Usage
	Inodes              *float64
	Status              domain.Status
	ReadOnly, Removable bool
}

type Interface struct {
	Name          string
	Up, Loopback  bool
	Addresses     []string
	Errors, Drops uint64
}

type Host struct {
	Name, OS, Version string
	Arch              string
	Uptime            time.Duration
	UptimeAvailable   bool
	Volumes           []Volume
	Disk, Network     []Counters
	Interfaces        []Interface
	Statuses          map[string]domain.Status
	At                time.Time
}

// ReadHost collects host facts, counters and mounted volumes. Every group has
// its own status so one failure doesn't hide the others.
func ReadHost(ctx context.Context) Host {
	result := Host{Arch: runtime.GOARCH, Statuses: map[string]domain.Status{}}
	name, _ := os.Hostname()
	result.Name = displayText(name)
	if info, err := host.InfoWithContext(ctx); err == nil {
		result.OS = strings.TrimSpace(domain.Clean(info.Platform + " " + info.PlatformVersion))
		result.Version = displayText(info.KernelVersion)
	}
	uptime, err := host.UptimeWithContext(ctx)
	if err == nil {
		result.Uptime, result.UptimeAvailable = time.Duration(uptime)*time.Second, true
	}
	result.Statuses["uptime"] = domain.StatusOf(err, "uptime")
	result.At = time.Now()

	counters, err := net.IOCountersWithContext(ctx, true)
	result.Statuses["network"] = domain.StatusOf(err, "network counters")
	byName := map[string]net.IOCountersStat{}
	for _, entry := range counters {
		result.Network = append(result.Network, Counters{entry.Name, entry.BytesRecv, entry.BytesSent})
		byName[entry.Name] = entry
	}
	if interfaces, err := net.InterfacesWithContext(ctx); err == nil {
		for _, entry := range interfaces {
			item := Interface{Name: domain.Clean(entry.Name), Addresses: []string{}}
			for _, flag := range entry.Flags {
				item.Up = item.Up || flag == "up"
				item.Loopback = item.Loopback || flag == "loopback"
			}
			for _, address := range entry.Addrs {
				item.Addresses = append(item.Addresses, address.Addr)
			}
			sort.Strings(item.Addresses)
			c := byName[entry.Name]
			item.Errors, item.Drops = c.Errin+c.Errout, c.Dropin+c.Dropout
			result.Interfaces = append(result.Interfaces, item)
		}
	}

	devices, err := disk.IOCountersWithContext(ctx)
	result.Statuses["disk"] = diskStatus(devices, err, driveNames(), func(name string) error {
		_, err := disk.IOCountersWithContext(ctx, name)
		return err
	})
	for name, entry := range devices {
		if wholeDisk(name) {
			result.Disk = append(result.Disk, Counters{name, entry.ReadBytes, entry.WriteBytes})
		}
	}

	partitions, err := disk.PartitionsWithContext(ctx, false)
	if len(partitions) > 0 {
		err = nil
	}
	result.Statuses["volumes"] = domain.StatusOf(err, "volumes")
	seen := map[string]bool{}
	for _, p := range partitions {
		if ctx.Err() != nil {
			break
		}
		if skipVolume(p.Device, p.Mountpoint, p.Fstype) || seen[p.Device] {
			continue
		}
		seen[p.Device] = true
		entry := Volume{Name: displayText(p.Mountpoint), Device: domain.Clean(p.Device), Type: domain.Clean(p.Fstype)}
		for _, option := range p.Opts {
			entry.ReadOnly = entry.ReadOnly || option == "ro"
		}
		usage, err := disk.UsageWithContext(ctx, p.Mountpoint)
		entry.Status = domain.StatusOf(err, "this volume")
		if err == nil && usage != nil {
			entry.Usage = Usage{Used: usage.Used, Total: usage.Total, Available: true}
			if usage.InodesTotal > 0 {
				entry.Inodes = domain.Ptr(usage.InodesUsedPercent)
			}
		}
		result.Volumes = append(result.Volumes, entry)
	}
	sort.Slice(result.Volumes, func(i, j int) bool { return result.Volumes[i].Name < result.Volumes[j].Name })
	return result
}

// diskStatus looks for drives that were left out because this account isn't
// allowed to read them. A read of all drives skips those without an error, and
// only asking for one by name tells why it's missing.
func diskStatus(found map[string]disk.IOCountersStat, err error, drives []string, ask func(name string) error) domain.Status {
	if err != nil {
		return domain.StatusOf(err, "disk activity")
	}
	var denied []string
	for _, name := range drives {
		if _, ok := found[name]; ok {
			continue
		}
		if status := domain.StatusOf(ask(name), "disk activity"); status.State == domain.Permission {
			if len(found) == 0 {
				return status
			}
			denied = append(denied, name)
		}
	}
	if len(denied) > 0 {
		return domain.Status{State: domain.Partial, Detail: "This account isn't allowed to read disk activity for " + strings.Join(denied, ", ") + "."}
	}
	return domain.OK()
}

// Rates turns two counter samples into bytes per second. Devices that are new
// or whose counters went backwards are left out rather than shown as zero.
func Rates(previous, current []Counters, elapsed time.Duration) []Counters {
	if elapsed <= 0 {
		return nil
	}
	baseline := make(map[string]Counters, len(previous))
	for _, entry := range previous {
		baseline[entry.Name] = entry
	}
	var rates []Counters
	for _, entry := range current {
		base, ok := baseline[entry.Name]
		if !ok || entry.In < base.In || entry.Out < base.Out {
			continue
		}
		rates = append(rates, Counters{displayText(entry.Name), uint64(float64(entry.In-base.In) / elapsed.Seconds()), uint64(float64(entry.Out-base.Out) / elapsed.Seconds())})
	}
	sort.Slice(rates, func(i, j int) bool {
		a, b := float64(rates[i].In)+float64(rates[i].Out), float64(rates[j].In)+float64(rates[j].Out)
		if a == b {
			return rates[i].Name < rates[j].Name
		}
		return a > b
	})
	return rates
}
