package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vanam-san/sysvira/internal/apps"
	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/monitor"
)

func wait(t *testing.T, what string, ready func() bool) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ready() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func start(t *testing.T, collector Collector, dir string) *Engine {
	t.Helper()
	settings := config.Defaults()
	settings.RefreshMillis = 500
	settings.Path = filepath.Join(dir, "config.yaml")
	e := New(Options{Settings: settings, Collector: collector, DataDir: dir})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	e.Start(ctx)
	return e
}

func TestDemoFillsEveryView(t *testing.T) {
	e := start(t, NewDemo(), t.TempDir())
	wait(t, "rates", func() bool {
		o := e.Overview(5)
		return o.CPU != nil && len(o.Networks) > 0 && len(o.TopCPU) == 5 && o.TopCPU[0].CPU != nil && len(e.Sockets().Rows) > 5
	})
	o := e.Overview(5)
	if *o.CPU < 0 || *o.CPU > 100 || len(o.Cores) != demoCores || len(o.Volumes) != 3 {
		t.Fatalf("unexpected overview: %+v", o)
	}
	if len(o.Series.Times) != len(o.Series.CPU) || len(o.Series.Times) != len(o.Series.Down) {
		t.Fatal("history lists have different lengths")
	}
	for i := range o.Series.Times {
		if o.Series.CPU[i] == nil || o.Series.Down[i] == nil || o.Series.Read[i] == nil {
			t.Fatalf("sample history has a hole at %d of %d", i, len(o.Series.Times))
		}
	}
	row := o.TopCPU[0]
	if detail := e.Inspect(t.Context(), row.PID, row.Started); !detail.Available || len(detail.CPUHistory) == 0 {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	if view := e.Timeline(); len(view.Events) < 10 || len(view.Sources) != 6 {
		t.Fatalf("unexpected timeline: %d events, %d sources", len(view.Events), len(view.Sources))
	}
	// A missing list would reach the interface as null and break it.
	data, err := json.Marshal([]any{o, e.Processes(), e.Sockets(), e.Health(t.Context()), e.Inventory(t.Context()), e.Timeline()})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"rows", "volumes", "sensors", "gpus", "events", "disks", "containers", "items"} {
		if strings.Contains(string(data), `"`+name+`":null`) {
			t.Errorf("%s is null", name)
		}
	}
}

func TestApps(t *testing.T) {
	e := New(Options{Settings: config.Defaults(), Collector: NewDemo(), ByApp: true})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	e.Start(ctx)
	wait(t, "apps", func() bool {
		list, status := e.Apps(3)
		return status.State == domain.Available && slices.ContainsFunc(list[:len(list)-1], func(a apps.App) bool { return a.CPU != nil && a.Network != nil && *a.Network > 0 })
	})
	list, _ := e.Apps(3)
	last := list[len(list)-1]
	if last.Name != "Other" || last.CPU == nil || last.Network == nil || last.Disk == nil {
		t.Fatalf("unexpected rest: %+v", last)
	}
}

// deniedDrive is a computer with a drive that this account can't read.
type deniedDrive struct{ Collector }

func (d deniedDrive) Host(ctx context.Context) monitor.Host {
	host := d.Collector.Host(ctx)
	host.Statuses["disk"] = domain.Status{State: domain.Partial, Detail: "This account isn't allowed to read disk activity for Q:."}
	return host
}

func TestReportHidesPersonalDetails(t *testing.T) {
	e := start(t, deniedDrive{NewDemo()}, t.TempDir())
	wait(t, "overview", func() bool { return e.Overview(5).Ready && len(e.Sockets().Rows) > 0 })
	if detail := e.Overview(5).Statuses["disk"].Detail; !strings.Contains(detail, "Q:") {
		t.Fatalf("the app doesn't name the drive: %q", detail)
	}
	report := e.Report(t.Context(), "test")
	page, err := report.HTML()
	if err != nil {
		t.Fatal(err)
	}
	data, err := report.JSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"sample-pc", "192.0.2", "2001:db8", "/home", "Sample Wi-Fi", "\"sam\"", "Q:"} {
		if strings.Contains(string(page)+string(data), private) {
			t.Errorf("the report contains %q", private)
		}
	}
}

func TestLiveEngineReadsThisComputer(t *testing.T) {
	e := start(t, Live{}, t.TempDir())
	wait(t, "live readings", func() bool {
		o := e.Overview(5)
		return o.CPU != nil && o.Memory != nil && len(e.Processes().Rows) > 0
	})
	for name, status := range e.Overview(5).Statuses {
		t.Logf("%s: %s %s", name, status.State, status.Detail)
	}
}

func TestSettingsPersistAndRulesApply(t *testing.T) {
	dir := t.TempDir()
	e := start(t, NewDemo(), dir)
	settings := e.Settings()
	settings.Theme = "dark"
	settings.Rules["device"] = config.Rule{}
	if _, err := e.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load(filepath.Join(dir, "config.yaml"))
	if err != nil || loaded.Theme != "dark" || loaded.Rules["device"].Enabled {
		t.Fatalf("settings weren't saved: %+v, %v", loaded, err)
	}
}

func TestScanJob(t *testing.T) {
	root, data := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "f"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := New(Options{Settings: config.Defaults(), Collector: NewDemo(), DataDir: data})
	if _, err := e.ListFolder(""); err == nil {
		t.Fatal("listing worked before a scan")
	}
	if err := e.StartScan(root, false); err != nil {
		t.Fatal(err)
	}
	wait(t, "scan", func() bool { return e.Scan().State == "done" })
	if list, err := e.ListFolder(""); err != nil || list.Size != 5 {
		t.Fatalf("unexpected listing: %+v, %v", list, err)
	}
	if err := e.StartDuplicates(); err != nil {
		t.Fatal(err)
	}
	wait(t, "duplicates", func() bool { return e.Duplicates().State == "done" })
	if saved := e.SavedScans(); len(saved) != 1 || !saved[0].Complete {
		t.Fatalf("unexpected saved scans: %+v", saved)
	}
}

func TestSourceRecoveryIsRecorded(t *testing.T) {
	e := New(Options{Settings: config.Defaults(), Collector: NewDemo()})
	e.report("log", domain.OK())
	e.report("log", domain.Status{State: domain.Unavailable})
	e.report("log", domain.OK())
	if got := e.Timeline().Events; len(got) != 2 || got[0].Title != "A data source recovered: log" {
		t.Fatalf("unexpected events: %+v", got)
	}
}
