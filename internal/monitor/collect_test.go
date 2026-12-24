package monitor

import (
	"context"
	"os"
	"testing"
)

// These run the real collectors on the host and check structure, not values.
func TestReadProcessesIncludesThisProcess(t *testing.T) {
	result := ReadProcesses(context.Background())
	if !result.Ready {
		t.Fatalf("processes unavailable: %+v", result.Status)
	}
	for _, row := range result.Rows {
		if int(row.PID) == os.Getpid() {
			if row.Bytes == 0 || row.Threads == 0 || row.Started == 0 || row.Parent == 0 {
				t.Fatalf("incomplete row: %+v", row)
			}
			inspection := Inspect(context.Background(), row.PID, row.Started)
			if !inspection.Available || inspection.Executable == "" || len(inspection.Threads) == 0 {
				t.Fatalf("incomplete inspection: %+v", inspection)
			}
			if Inspect(context.Background(), row.PID, row.Started+60_000).Available {
				t.Fatal("a reused PID was treated as the same process")
			}
			return
		}
	}
	t.Fatal("this process is missing")
}

func TestHostAndHardwareReportStatuses(t *testing.T) {
	host := ReadHost(context.Background())
	for _, name := range []string{"network", "disk", "volumes", "uptime"} {
		if host.Statuses[name].State == "" {
			t.Errorf("%s has no status", name)
		}
	}
	hardware := ReadHardware(context.Background())
	for _, name := range []string{"sensors", "gpu", "wifi"} {
		if hardware.Statuses[name].State == "" {
			t.Errorf("%s has no status", name)
		}
	}
}
