package events

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	var l limiter
	start := time.Unix(1000, 0)
	if ok, _ := l.allow("same", start); !ok {
		t.Fatal("first event was dropped")
	}
	if ok, _ := l.allow("same", start.Add(time.Second)); ok {
		t.Fatal("repeat was recorded")
	}
	allowed := 0
	for i := range 100 {
		if ok, _ := l.allow(string(rune('a'+i)), start.Add(2*time.Second)); ok {
			allowed++
		}
	}
	if allowed != maxPerMinute-1 {
		t.Fatalf("allowed %d", allowed)
	}
	if ok, dropped := l.allow("later", start.Add(2*time.Minute)); !ok || dropped != 71 {
		t.Fatalf("allow() = %v, %d", ok, dropped)
	}
}
