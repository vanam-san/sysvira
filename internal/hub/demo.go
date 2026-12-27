package hub

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/vanam-san/sysvira/internal/alerts"
	"github.com/vanam-san/sysvira/internal/apps"
	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/engine"
	"github.com/vanam-san/sysvira/internal/inventory"
	"github.com/vanam-san/sysvira/internal/monitor"
	"github.com/vanam-san/sysvira/internal/protocol"
)

// Sample machines for screenshots and interface tests. Names, addresses and
// numbers are invented.
type sample struct {
	id, name, os, kernel, system, address, app string
	uptime                                     time.Duration
	cpu, memory, total, down, up, read, write  float64
	volumes                                    []engine.VolumeView
	apps                                       []string
	containers                                 []string
	shares                                     protocol.Shares
	offline                                    bool
}

func drive(name, kind string, percent, total float64) engine.VolumeView {
	return engine.VolumeView{Name: name, Type: kind, Usage: domain.Usage{Used: uint64(percent / 100 * total * (1 << 30)), Total: uint64(total * (1 << 30))}, Status: domain.OK()}
}

func samples() []sample {
	all := protocol.Shares{Events: true, Services: true, Apps: true, Connections: true, Containers: true}
	day := 24 * time.Hour
	return []sample{
		{"web01", "web-01", "Ubuntu 24.04", "6.8.0", "linux", "192.0.2.11", "2.0.0", 41 * day, 93.5, 58, 16, 9.2e6, 2.4e7, 1.2e6, 3.1e6, []engine.VolumeView{drive("/", "ext4", 46, 200), drive("/srv", "xfs", 31, 500)}, []string{"node", "nginx", "postgres", "redis-server", "containerd"}, []string{"shop-web", "shop-worker", "cache"}, all, false},
		{"db01", "db-01", "Fedora 45", "6.17.4", "linux", "192.0.2.12", "2.0.0", 12 * day, 31, 71, 64, 2.1e6, 5.4e6, 1.8e7, 2.6e7, []engine.VolumeView{drive("/", "btrfs", 38, 120), drive("/data", "xfs", 97.4, 1000)}, []string{"postgres", "pgbouncer", "restic", "node_exporter", "journald"}, nil, all, false},
		{"nas01", "nas-01", "Ubuntu 26.04", "7.0.0", "linux", "192.0.2.13", "2.0.0", 88 * day, 12, 92, 16, 3.8e7, 6.1e6, 2.2e7, 3.4e7, []engine.VolumeView{drive("/", "ext4", 22, 60), drive("/tank", "zfs", 64, 16000)}, []string{"restic", "smbd", "zfs", "syncthing", "smartd"}, []string{"photos", "media"}, all, false},
		{"build", "build-win", "Windows 11 Pro", "10.0.26200", "windows", "192.0.2.21", "1.9.0", 3 * day, 47, 55, 32, 4.4e6, 7e5, 1.6e7, 2.9e7, []engine.VolumeView{drive(`C:\`, "NTFS", 72, 950)}, []string{"compiler", "test-runner", "git", "MsMpEng", "explorer"}, nil, all, false},
		{"office", "office-pc", "Windows 11 Pro", "10.0.26200", "windows", "192.0.2.22", "2.0.0", 6 * time.Hour, 18, 43, 16, 1.1e6, 1.6e5, 9e5, 1.3e6, []engine.VolumeView{drive(`C:\`, "NTFS", 51, 475)}, nil, nil, protocol.DefaultShares(), false},
		{"kiosk", "kiosk-07", "Windows 10 Pro", "10.0.19045", "windows", "192.0.2.77", "2.0.0", 0, 9, 38, 8, 2e5, 4e4, 2e5, 3e5, []engine.VolumeView{drive(`C:\`, "NTFS", 34, 118)}, nil, nil, protocol.Shares{}, true},
	}
}

func wave(t, shift float64) float64 {
	return 0.55*math.Sin(t/610+shift) + 0.3*math.Sin(t/137+shift*2.1) + 0.15*math.Sin(t/41+shift*3.7)
}

// appShares split a total between apps. The rest is "Other".
var appShares = []float64{0.42, 0.21, 0.13, 0.08, 0.05}

func (s sample) reading(at time.Time, n int) protocol.Reading {
	t := float64(at.Unix() % 1_000_000)
	shift := float64(n) * 1.7
	// People and jobs are busier by day.
	daily := 0.12 * math.Sin(2*math.Pi*float64(at.Hour()*60+at.Minute())/1440-1.8)
	around := func(mean, spread, extra float64) *float64 {
		return domain.Ptr(math.Max(0, mean*(1+spread*wave(t, shift+extra)+daily*spread)))
	}
	cpu := math.Min(99, *around(s.cpu, 0.35, 0))
	if s.name == "web-01" {
		// Quiet until six minutes ago, and then above the limit.
		cpu = 48 + 14*wave(t, shift)
		if time.Since(at) < 6*time.Minute+30*time.Second {
			cpu = 94.5 + 2*wave(t, shift)
		}
	}
	memory := s.memory / 100 * s.total * (1 << 30)
	if s.name != "nas-01" || time.Since(at) > 45*time.Minute {
		memory *= 1 + 0.05*wave(t/4, shift)
		if s.name == "nas-01" {
			memory *= 0.72
		}
	}
	r := protocol.Reading{Time: at.UnixMilli(), CPU: &cpu, Memory: &memory, Total: domain.Ptr(s.total * (1 << 30)), Down: around(s.down, 0.6, 1), Up: around(s.up, 0.6, 2), Read: around(s.read, 0.7, 3), Write: around(s.write, 0.7, 4), Hot: domain.Ptr(48 + 9*wave(t, shift))}
	if s.system == "linux" {
		r.Load = domain.Ptr(cpu / 100 * 8)
	}
	split := func(names []string, part float64) []apps.App {
		if len(names) == 0 {
			return nil
		}
		list, left := []apps.App{}, [4]float64{part, part, part, part}
		for i, name := range names {
			var share [4]float64
			for k := range share {
				share[k] = part * appShares[(i+k*(i%2))%len(appShares)] * (1 + 0.35*wave(t, shift+float64(i*4+k)))
				left[k] -= share[k]
			}
			list = append(list, apps.App{Name: name, CPU: domain.Ptr(cpu * share[0]), Memory: domain.Ptr(memory * share[1]), Network: domain.Ptr((*r.Down + *r.Up) * share[2]), Disk: domain.Ptr((*r.Read + *r.Write) * share[3]), Processes: 1 + (7*i+n)%9, Connections: (23 * (i + n)) % 60})
		}
		return append(list, apps.App{Name: apps.Other, CPU: domain.Ptr(cpu * max(0, left[0])), Memory: domain.Ptr(memory * max(0, left[1])), Network: domain.Ptr((*r.Down + *r.Up) * max(0, left[2])), Disk: domain.Ptr((*r.Read + *r.Write) * max(0, left[3])), Processes: 94, Connections: 12})
	}
	r.Apps, r.Containers = split(s.apps, 1), split(s.containers, 0.6)
	return r
}

func (s sample) info(now time.Time, started time.Time) protocol.Info {
	info := protocol.Info{
		Name: s.name, OS: s.os, Kernel: s.kernel, Arch: "amd64", System: s.system, App: s.app, Cores: 8, Uptime: domain.Ptr(int64((s.uptime + now.Sub(started)).Seconds())), Load: []float64{}, Swap: &domain.Usage{Used: 1 << 29, Total: 8 << 30}, Processes: domain.Ptr(159),
		Volumes: s.volumes, Sensors: []monitor.Sensor{{Name: "CPU package", Kind: "temperature", Value: math.Round(50 + 8*wave(float64(now.Unix()%1_000_000), 1)), High: 95}, {Name: "NVMe drive", Kind: "temperature", Value: 41, High: 84}},
		GPUs: []monitor.GPU{}, Disks: []monitor.DiskHealth{{Name: "Sample NVMe drive", Health: "healthy"}}, Interfaces: []engine.InterfaceView{{Name: "eth0", Up: true, Addresses: []string{s.address}}},
		Services: &protocol.ServiceCount{Running: 47, Total: 131, Failed: []inventory.Item{}}, Statuses: map[string]domain.Status{"volumes": domain.OK(), "traffic": domain.OK()}, Shares: s.shares,
	}
	if s.system == "linux" {
		info.Load = []float64{2.3, 1.9, 1.7}
	}
	if s.name == "build-win" {
		info.Statuses["traffic"] = domain.Status{State: domain.Permission, Detail: "Windows shows traffic for each app only to administrators."}
	}
	return info
}

// StartDemo fills an empty hub with invented machines and keeps them moving.
func (h *Hub) StartDemo(ctx context.Context) error {
	if !h.options.Demo || len(h.machines) > 0 {
		return errors.New("sample data needs an empty folder")
	}
	now := time.Now()
	list := samples()
	if err := h.Update(func(s *Settings) error { s.Address = "hub.example.lan:8443"; return nil }); err != nil {
		return err
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for n, s := range list {
		m := machine{ID: s.id, Name: s.name, OS: s.os, Arch: "amd64", App: s.app, Address: s.address, State: protocol.Accepted, PublicKey: s.id, Token: s.id, Code: "000000", KeyName: "First machines", Asked: now.Add(-40 * 24 * time.Hour).UnixMilli(), Shares: s.shares}
		if err := insertMachine(ctx, tx, m); err != nil {
			return err
		}
		m.Decided, m.DecidedBy, m.Seen, m.Info = m.Asked, "admin", now.UnixMilli(), s.info(now, now)
		until := now
		if s.offline {
			until = now.Add(-12 * time.Minute)
			m.Seen = until.UnixMilli()
		}
		for _, level := range []struct {
			level      int
			step, last time.Duration
		}{{levelRaw, protocol.ReportEvery, time.Hour + 10*time.Minute}, {levelDetail, detailStep, 7*24*time.Hour + time.Hour}, {levelLong, longStep, 30*24*time.Hour + time.Hour}} {
			for at := now.Add(-level.last).Truncate(level.step); at.Before(until); at = at.Add(level.step) {
				if err := insertSample(ctx, tx, s.id, level.level, s.reading(at, n)); err != nil {
					return err
				}
			}
		}
		if s.name == "db-01" {
			m.Rules = map[string]config.Rule{"disk": {Enabled: true, Notify: true, Threshold: 95, Critical: 97}}
		}
		l := h.newLive(m)
		h.machines[s.id] = l
		if !s.offline {
			l.received = now
			reading := s.reading(now, n)
			l.last = &reading
		}
	}
	// The request is real, so accepting it works like on a real hub.
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	raw, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		return err
	}
	request := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: raw}))
	for _, m := range []machine{
		{ID: "lab03", Request: request, Name: "lab-03", OS: "Ubuntu 24.04", Arch: "amd64", App: "2.0.0", Address: "192.0.2.43", State: protocol.Waiting, PublicKey: "lab", Token: "lab", Code: "482913", KeyName: "Lab machines", Asked: now.Add(-20 * time.Second).UnixMilli(), Shares: protocol.Shares{Events: true, Services: true, Apps: true}},
		{ID: "unknown", Name: "unknown-pc", OS: "Windows 11 Home", Arch: "amd64", App: "2.0.0", Address: "192.0.2.99", State: protocol.Rejected, PublicKey: "unknown", Token: "unknown", Code: "000000", KeyName: "Lab machines", Asked: now.Add(-4 * time.Hour).UnixMilli()},
	} {
		if err := insertMachine(ctx, tx, m); err != nil {
			return err
		}
		if m.State == protocol.Rejected {
			m.Decided, m.DecidedBy = m.Asked+60_000, "admin"
		}
		h.machines[m.ID] = h.newLive(m)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO people (name, role, password, created) VALUES ('admin', 'everything', 'x', 0), ('wallboard', 'see', 'x', 0)"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO keys (name, hash, hint, uses, used, until, ask, created, created_by) VALUES ('Lab machines', 'x', '7q4m', 5, 2, ?, 1, ?, 'admin')", now.Add(48*time.Minute).UnixMilli(), now.Add(-12*time.Minute).UnixMilli()); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	h.demoAlerts(now)
	for i, e := range []struct {
		machine string
		ago     time.Duration
		event   domain.Event
	}{
		{"web01", 7 * time.Minute, domain.Event{Severity: domain.Info, Category: "Processes", Source: "Sysvira", Kind: "process", Title: "node started", Detail: "PID 48120, user deploy", PID: 48120}},
		{"web01", 8 * time.Minute, domain.Event{Severity: domain.Info, Category: "Services", Source: "Sysvira", Kind: "service", Title: "shop-web is now running", Detail: "Shop front end", Target: "shop-web.service"}},
		{"kiosk", 14 * time.Minute, domain.Event{Severity: domain.Info, Category: "Power", Source: "Windows", Kind: "power", Title: "Computer is going to sleep"}},
		{"db01", 61 * time.Minute, domain.Event{Severity: domain.Critical, Category: "Storage", Source: "Sysvira", Kind: "disk", Title: "/data is 97% full", Detail: "26 GiB free", Target: "/data"}},
		{"nas01", 68 * time.Minute, domain.Event{Severity: domain.Warning, Category: "Performance", Source: "Sysvira", Kind: "high_mem", Title: "Memory use is high", Detail: "Above 90% for 30 s. Highest: restic"}},
		{"nas01", 70 * time.Minute, domain.Event{Severity: domain.Info, Category: "Services", Source: "Sysvira", Kind: "service", Title: "backup is now running", Detail: "Nightly backup", Target: "backup.service"}},
		{"build", 95 * time.Minute, domain.Event{Severity: domain.Warning, Category: "System log", Source: "System log", Kind: "system", Title: "DistributedCOM logged a warning"}},
		{"office", 6 * time.Hour, domain.Event{Severity: domain.Info, Category: "Power", Source: "Windows", Kind: "power", Title: "Computer started"}},
		{"db01", 26 * time.Hour, domain.Event{Severity: domain.Info, Category: "Devices", Source: "kernel", Kind: "device", Title: "Sample SSD connected"}},
	} {
		e.event.ID, e.event.Time = uint64(i+1), now.Add(-e.ago).UnixMilli()
		report := protocol.Report{Sent: now.UnixMilli(), Info: h.machines[e.machine].Info, Events: []domain.Event{e.event}}
		received, seen := h.machines[e.machine].received, h.machines[e.machine].Seen
		if err := h.Ingest(ctx, e.machine, report, h.machines[e.machine].Address, now); err != nil {
			return err
		}
		h.machines[e.machine].received, h.machines[e.machine].Seen = received, seen
	}
	go func() {
		ticker := time.NewTicker(protocol.ReportEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case at := <-ticker.C:
				for n, s := range list {
					if !s.offline {
						_ = h.Ingest(ctx, s.id, protocol.Report{Sent: at.UnixMilli(), Info: s.info(at, now), Readings: []protocol.Reading{s.reading(at, n)}}, s.address, at)
					}
				}
			}
		}
	}()
	return nil
}

func (h *Hub) demoAlerts(now time.Time) {
	ago := func(minutes int) int64 { return now.Add(-time.Duration(minutes) * time.Minute).UnixMilli() }
	step := func(minutes int, what, by, note string) alerts.Step {
		return alerts.Step{Time: ago(minutes), What: what, By: by, Note: note}
	}
	for _, a := range []alerts.Alert{
		{Machine: "db01", Kind: "disk", Target: "/data", Severity: domain.Critical, Title: "/data is 97% full", Detail: "26 GiB free", State: alerts.Open, Started: ago(61), Steps: []alerts.Step{step(61, "opened", "", "26 GiB free")}},
		{Machine: "nas01", Kind: "high_mem", Target: "Memory", Severity: domain.Warning, Title: "Memory use is high", Detail: "Above 90% for 30 s. Highest: restic", State: alerts.Acknowledged, Started: ago(44), Acknowledged: ago(38), By: "admin", Note: "Backup running", Reminded: ago(38), Steps: []alerts.Step{step(44, "opened", "", "Above 90% for 30 s. Highest: restic"), step(38, "acknowledged", "admin", "Backup running")}},
		{Machine: "build", Kind: "high_cpu", Target: "CPU", Severity: domain.Warning, Title: "CPU use is high", Detail: "Above 90% for 5 min. Highest: compiler", State: alerts.Resolved, Started: ago(260), Resolved: ago(231), Steps: []alerts.Step{step(260, "opened", "", "Above 90% for 5 min. Highest: compiler"), step(231, "resolved", "", "Now 52%")}},
		{Machine: "nas01", Kind: "high_mem", Target: "Memory", Severity: domain.Warning, Title: "Memory use is high", Detail: "Above 90% for 30 s. Highest: restic", State: alerts.Resolved, Started: ago(1509), Acknowledged: ago(1506), By: "admin", Resolved: ago(1440), Steps: []alerts.Step{step(1509, "opened", "", "Above 90% for 30 s. Highest: restic"), step(1506, "acknowledged", "admin", "Backup running"), step(1440, "resolved", "", "Now 61%")}},
	} {
		h.alerts.Add(a)
	}
	h.alerts.Observe("web01", alerts.Signal{Active: true, Kind: "high_cpu", Target: "CPU", Severity: domain.Warning, Title: "CPU use is high", Detail: "Above 90% for 5 min. Highest: node"}, now.Add(-90*time.Second))
	h.checkContact(now)
}

// demoList answers for a sample machine with the app's own sample data.
func (h *Hub) demoList(kind string) (any, error) {
	demo, ctx := engine.NewDemo(), context.Background()
	names, users := map[int32]string{}, map[int32]string{}
	processes := demo.Processes(ctx)
	for _, p := range processes.Rows {
		names[p.PID], users[p.PID] = p.Name, p.User
	}
	switch kind {
	case protocol.Processes:
		list := engine.ProcessList{Rows: []engine.ProcessRow{}, Status: domain.OK()}
		t := float64(time.Now().Unix() % 1_000_000)
		for i, p := range processes.Rows {
			memory := p.Bytes
			list.Rows = append(list.Rows, engine.ProcessRow{PID: p.PID, Parent: p.Parent, Name: p.Name, User: p.User, State: p.State, Threads: p.Threads, CPU: domain.Ptr(math.Abs(4 * wave(t, float64(i)))), Memory: &memory, Read: domain.Ptr(math.Abs(9e4 * wave(t, float64(i)+1))), Write: domain.Ptr(math.Abs(5e4 * wave(t, float64(i)+2))), Started: p.Started})
		}
		return list, nil
	case protocol.Connections:
		list := demo.Sockets(ctx, func(pid int32) (string, string) { return names[pid], users[pid] })
		t := float64(time.Now().Unix() % 1_000_000)
		for i := range list.Rows {
			if row := &list.Rows[i]; row.State == "established" {
				row.Down, row.Up = domain.Ptr(math.Abs(6e5*wave(t, float64(i)))), domain.Ptr(math.Abs(9e4*wave(t, float64(i)+1)))
			}
		}
		return list, nil
	case protocol.Services:
		return demo.Inventory(ctx), nil
	case protocol.Containers:
		mb := func(n float64) *float64 { return domain.Ptr(n * (1 << 20)) }
		return protocol.ContainerList{Status: domain.OK(), Rows: []monitor.ContainerUse{
			{ID: "3f1c", Name: "shop-web", Image: "example/shop:4.2", State: "running", Health: "healthy", CPU: domain.Ptr(31.4), Memory: mb(812), Network: mb(11.2), Disk: mb(0.3)},
			{ID: "7ab2", Name: "shop-worker", Image: "example/shop:4.2", State: "running", CPU: domain.Ptr(12.8), Memory: mb(420), Network: mb(1.1), Disk: mb(0.9)},
			{ID: "c04e", Name: "cache", Image: "valkey/valkey:9", State: "running", Health: "healthy", CPU: domain.Ptr(1.2), Memory: mb(96), Network: mb(2.4), Disk: mb(0)},
			{ID: "e91d", Name: "report-export", Image: "example/reports:1.8", State: "exited"},
		}}, nil
	}
	return nil, refuse(http.StatusNotFound, "", "this machine doesn't have this list")
}
