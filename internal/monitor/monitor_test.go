package monitor

import (
	"testing"
	"time"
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
