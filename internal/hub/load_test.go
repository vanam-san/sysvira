package hub

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vanam-san/sysvira/internal/agent"
	"github.com/vanam-san/sysvira/internal/engine"
	"github.com/vanam-san/sysvira/internal/protocol"
)

// TestManyAgents backs the size in the specification with real agents over
// TLS. It uses much CPU time, so it runs only with SYSVIRA_LOAD=1.
func TestManyAgents(t *testing.T) {
	if os.Getenv("SYSVIRA_LOAD") == "" {
		t.Skip("set SYSVIRA_LOAD=1 to run it")
	}
	const count = 50
	dir := t.TempDir()
	h, err := Open(Options{Dir: dir, Version: "2.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Update(func(s *Settings) error { s.Address = listener.Addr().String(); return nil }); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, count+1)
	go func() { done <- h.Serve(ctx, listener) }()
	running := 1
	t.Cleanup(func() {
		cancel()
		for range running {
			<-done
		}
		_ = h.Close()
	})
	key, err := h.CreateKey(ctx, NewKey{Name: "Test", Uses: count, Hours: 1, Ask: true}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	agents := make([]*agent.Agent, count)
	for i := range agents {
		if i%10 == 0 {
			h.joins = newLimiter(20, time.Minute) // one address may ask 20 times a minute
		}
		home := t.TempDir()
		c, err := agent.Request(ctx, home, key, fmt.Sprintf("lab-%02d", i), "2.0.0", protocol.Shares{Events: true, Services: true, Apps: true, Connections: true, Containers: true})
		if err != nil {
			t.Fatal(i, err)
		}
		if err := h.Decide(ctx, c.ID, true, "admin"); err != nil {
			t.Fatal(err)
		}
		// Ten times as often as real agents.
		if agents[i], err = agent.New(agent.Options{Dir: home, Version: "2.0.0", Status: filepath.Join(home, "status.json"), Collector: engine.NewDemo(), Every: time.Second}); err != nil {
			t.Fatal(err)
		}
		running++
		go func() { done <- agents[i].Run(ctx) }()
	}
	time.Sleep(5 * time.Second)
	local, err := OpenLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	var worst time.Duration
	var state struct{ Machines []struct{ ID string } }
	for end := time.Now().Add(25 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		start := time.Now()
		if err := local.Do(ctx, "GET", "state", nil, &state); err != nil {
			t.Fatal(err)
		}
		if err := local.Do(ctx, "GET", "machines/"+state.Machines[0].ID+"?range=1h", nil, nil); err != nil {
			t.Fatal(err)
		}
		worst = max(worst, time.Since(start))
	}
	for i, a := range agents {
		if s := a.Status(); s.State != "connected" || s.Queued > 5 {
			t.Errorf("agent %d is behind: %+v", i, s)
		}
	}
	t.Logf("%d machines, slowest page %v", len(state.Machines), worst)
	if len(state.Machines) != count || worst > time.Second {
		t.Error("the hub can't keep up")
	}
}
