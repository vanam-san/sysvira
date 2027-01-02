package monitor

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/disk"

	"github.com/vanam-san/sysvira/internal/domain"
)

func TestRatesSkipNewAndResetCounters(t *testing.T) {
	before := []Counters{{Name: "valid", In: 100, Out: 50}, {Name: "reset", In: 100, Out: 100}}
	after := []Counters{{Name: "valid", In: 300, Out: 150}, {Name: "reset", In: 10, Out: 100}, {Name: "new", In: 999, Out: 999}}
	got := Rates(before, after, 2*time.Second)
	if len(got) != 1 || got[0] != (Counters{Name: "valid", In: 100, Out: 50}) {
		t.Fatalf("unexpected rates: %+v", got)
	}
}

func TestCPUPercent(t *testing.T) {
	previous := CPUTimes{total: 100, idle: 70}
	for _, tc := range []struct {
		name    string
		current CPUTimes
		want    float64
		valid   bool
	}{
		{"normal sample", CPUTimes{total: 120, idle: 85}, 25, true},
		{"all idle", CPUTimes{total: 120, idle: 90}, 0, true},
		{"no elapsed ticks", previous, 0, false},
		{"counter reset", CPUTimes{total: 10, idle: 5}, 0, false},
		{"idle counter decreased", CPUTimes{total: 120, idle: 60}, 0, false},
		{"idle increased faster than total", CPUTimes{total: 110, idle: 90}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, valid := CPUPercent(previous, tc.current)
			if got != tc.want || valid != tc.valid {
				t.Errorf("CPUPercent() = %v, %v; want %v, %v", got, valid, tc.want, tc.valid)
			}
		})
	}
}

func TestDiskStatusNamesDeniedDrives(t *testing.T) {
	drives := map[string]error{"C:": nil, "D:": &fs.PathError{Op: "open", Path: "D:", Err: fs.ErrPermission}, "E:": nil}
	ask := func(name string) error { return drives[name] }
	read := func(names ...string) map[string]disk.IOCountersStat {
		found := map[string]disk.IOCountersStat{}
		for _, name := range names {
			found[name] = disk.IOCountersStat{Name: name}
		}
		return found
	}
	for _, tc := range []struct {
		name   string
		found  map[string]disk.IOCountersStat
		err    error
		drives []string
		want   domain.State
	}{
		{"all read", read("C:"), nil, []string{"C:"}, domain.Available},
		{"a drive without counters", read("C:"), nil, []string{"C:", "E:"}, domain.Available},
		{"one denied", read("C:"), nil, []string{"C:", "D:", "E:"}, domain.Partial},
		{"none readable", read(), nil, []string{"D:", "E:"}, domain.Permission},
		{"no drive list", read("sda"), nil, nil, domain.Available},
		{"failed read", read(), errors.New("broken"), []string{"D:"}, domain.Unavailable},
	} {
		got := diskStatus(tc.found, tc.err, tc.drives, ask)
		if got.State != tc.want {
			t.Errorf("%s: got %+v, want %s", tc.name, got, tc.want)
		}
		if tc.want == domain.Partial && !strings.Contains(got.Detail, "for D:.") {
			t.Errorf("%s: the drive isn't named: %q", tc.name, got.Detail)
		}
	}
}
