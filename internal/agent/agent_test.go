package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/engine"
	"github.com/vanam-san/sysvira/internal/hub"
	"github.com/vanam-san/sysvira/internal/protocol"
	"github.com/vanam-san/sysvira/internal/sockets"
)

type server struct {
	*hub.Hub
	address string
	stop    func()
}

func startHub(t *testing.T, dir, address string) server {
	t.Helper()
	h, err := hub.Open(hub.Options{Dir: dir, Version: "2.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	address = listener.Addr().String()
	if err := h.Update(func(s *hub.Settings) error { s.Address = address; return nil }); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- h.Serve(ctx, listener) }()
	stopped := false
	stop := func() {
		if !stopped {
			stopped = true
			cancel()
			if err := <-done; err != nil {
				t.Error(err)
			}
			_ = h.Close()
		}
	}
	t.Cleanup(stop)
	return server{h, address, stop}
}

func newKey(t *testing.T, h server, uses int) string {
	t.Helper()
	key, err := h.CreateKey(t.Context(), hub.NewKey{Name: "Test", Uses: uses, Hours: 1, Ask: true}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out waiting: " + what)
}

func run(t *testing.T, dir string) (*Agent, func() error) {
	t.Helper()
	a, err := New(Options{Dir: dir, Version: "2.0.0", Status: filepath.Join(dir, "status.json"), Collector: engine.NewDemo(), Every: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return a, func() error {
		select {
		case err := <-done:
			return err
		case <-time.After(20 * time.Second):
			return errors.New("the agent didn't stop")
		}
	}
}

func TestConnectReportAskRemove(t *testing.T) {
	h, dir := startHub(t, t.TempDir(), "127.0.0.1:0"), t.TempDir()
	shares := protocol.Shares{Events: true, Apps: true, Connections: true}
	c, err := Request(t.Context(), dir, newKey(t, h, 1), "lab-03", "2.0.0", shares)
	if err != nil {
		t.Fatal(err)
	}
	waiting := h.Waiting()
	if len(waiting) != 1 || waiting[0].Code != c.Code || len(c.Code) != 6 || waiting[0].Name != "lab-03" {
		t.Fatalf("waiting = %+v, code %q", waiting, c.Code)
	}
	a, ended := run(t, dir)
	time.Sleep(300 * time.Millisecond)
	if list := h.Machines(); len(list) != 0 || a.Status().State != protocol.Waiting {
		t.Fatalf("the agent reported before it was accepted: %+v", list)
	}
	if err := h.Decide(t.Context(), c.ID, true, "admin"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "a complete reading", func() bool {
		list := h.Machines()
		return len(list) == 1 && list[0].Online && list[0].CPU != nil && list[0].Memory != nil && list[0].Down != nil && list[0].Busiest != "" && list[0].Disk != nil
	})
	eventually(t, "status", func() bool {
		s, err := ReadStatus(filepath.Join(dir, "status.json"))
		return err == nil && s.State == "connected" && s.LastSent > 0 && s.Running(time.Now())
	})

	answer, err := h.Ask(t.Context(), c.ID, protocol.Processes)
	if err != nil {
		t.Fatal(err)
	}
	if list := answer.(*engine.ProcessList); len(list.Rows) < 10 || list.Rows[0].Name == "" {
		t.Fatalf("processes = %+v", list)
	}
	if answer, err = h.Ask(t.Context(), c.ID, protocol.Connections); err != nil || len(answer.(*sockets.List).Rows) == 0 {
		t.Fatalf("connections = %+v, %v", answer, err)
	}
	if _, err := h.Ask(t.Context(), c.ID, protocol.Services); err == nil {
		t.Fatal("the hub got services that aren't shared")
	}
	// Even a hub that asks anyway gets nothing.
	if _, ok := a.list(t.Context(), protocol.Services); ok {
		t.Fatal("the agent gave out services that it doesn't share")
	}
	if _, ok := a.list(t.Context(), "commands"); ok {
		t.Fatal("the agent answered an unknown question")
	}

	if err := h.Remove(t.Context(), c.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := ended(); err != nil {
		t.Fatal(err)
	}
	if saved, err := Load(dir); err != nil || saved.State != protocol.Removed || saved.Certificate != "" {
		t.Fatalf("after removal: %+v, %v", saved, err)
	}
}

func TestKeepsReadingsWhileTheHubIsAway(t *testing.T) {
	hubDir, dir := t.TempDir(), t.TempDir()
	h := startHub(t, hubDir, "127.0.0.1:0")
	c, err := Request(t.Context(), dir, newKey(t, h, 1), "lab-03", "2.0.0", protocol.Shares{})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Decide(t.Context(), c.ID, true, "admin"); err != nil {
		t.Fatal(err)
	}
	a, _ := run(t, dir)
	eventually(t, "the first report", func() bool { return a.Status().LastSent > 0 })
	h.stop()
	eventually(t, "a backlog", func() bool { s := a.Status(); return s.State == "retrying" && s.Reason != "" })
	time.Sleep(time.Second)
	again := startHub(t, hubDir, h.address)
	eventually(t, "the backlog to arrive", func() bool {
		s := a.Status()
		list := again.Machines()
		return s.State == "connected" && s.Queued < 3 && len(list) == 1 && list[0].Online
	})
	if a.Status().Shares.Apps || again.Machines()[0].Busiest != "" {
		t.Fatal("app names were sent without being shared")
	}
}

func TestRejectedStaysBlocked(t *testing.T) {
	h, dir := startHub(t, t.TempDir(), "127.0.0.1:0"), t.TempDir()
	key := newKey(t, h, 5)
	c, err := Request(t.Context(), dir, key, "pc", "2.0.0", protocol.Shares{})
	if err != nil {
		t.Fatal(err)
	}
	// Asking twice is the same request.
	if again, err := Request(t.Context(), dir, key, "pc", "2.0.0", protocol.Shares{}); err != nil || again.ID != c.ID || again.Code != c.Code || again.Token == c.Token {
		t.Fatalf("second request = %+v, %v", again, err)
	}
	if err := h.Decide(t.Context(), c.ID, false, "admin"); err != nil {
		t.Fatal(err)
	}
	a, ended := run(t, dir)
	if err := ended(); err != nil || a.Status().State != protocol.Rejected {
		t.Fatalf("after rejection: %+v, %v", a.Status(), err)
	}
	if _, err := Request(t.Context(), dir, newKey(t, h, 1), "pc", "2.0.0", protocol.Shares{}); err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("a rejected computer asked again: %v", err)
	}
	if err := h.Unblock(t.Context(), c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := Request(t.Context(), dir, key, "pc", "2.0.0", protocol.Shares{}); err != nil {
		t.Fatal(err)
	}
}

func TestKeyLimitsAndIdentity(t *testing.T) {
	h := startHub(t, t.TempDir(), "127.0.0.1:0")
	key := newKey(t, h, 1)
	if _, err := Request(t.Context(), t.TempDir(), key, "one", "2.0.0", protocol.Shares{}); err != nil {
		t.Fatal(err)
	}
	if _, err := Request(t.Context(), t.TempDir(), key, "two", "2.0.0", protocol.Shares{}); err == nil || !strings.Contains(err.Error(), "already used") {
		t.Fatalf("a used key worked: %v", err)
	}
	parsed, _ := protocol.ParseKey(key)
	unknown := parsed
	unknown.Secret = protocol.Encode([]byte("0123456789abcdef"))
	if _, err := Request(t.Context(), t.TempDir(), unknown.String(), "x", "2.0.0", protocol.Shares{}); err == nil || !strings.Contains(err.Error(), "doesn't know") {
		t.Fatalf("an unknown key worked: %v", err)
	}
	// Someone else's server at the same address must not even see the secret.
	other := parsed
	other.Hub[0] ^= 1
	if _, err := Request(t.Context(), t.TempDir(), other.String(), "x", "2.0.0", protocol.Shares{}); err == nil || err.Error() != protocol.ErrIdentity.Error() {
		t.Fatalf("a different hub was trusted: %v", err)
	}
	// Reports need a certificate from an accepted agent.
	plain := newClient(Config{Hub: h.address, Authority: parsed.Hub}, nil)
	var refused hubError
	if err := plain.post(t.Context(), protocol.PathReport, protocol.Report{}, nil); !errors.As(err, &refused) || refused.status != http.StatusUnauthorized {
		t.Fatalf("a report without a certificate: %v", err)
	}
}

func TestShareEvent(t *testing.T) {
	everything := protocol.Shares{Events: true, Services: true, Apps: true}
	for _, test := range []struct {
		name   string
		event  domain.Event
		shares protocol.Shares
		detail string
		ok     bool
	}{
		{"nothing without events", domain.Event{Kind: "power"}, protocol.Shares{Apps: true}, "", false},
		{"process needs apps", domain.Event{Kind: "process"}, protocol.DefaultShares(), "", false},
		{"process", domain.Event{Kind: "process", Detail: "PID 1"}, everything, "PID 1", true},
		{"folder names", domain.Event{Kind: "folder"}, everything, "", false},
		{"log text", domain.Event{Kind: "system", Category: "System log", Detail: "/home/sam/secret.txt"}, everything, "", true},
		{"memory", domain.Event{Kind: "system", Category: "Memory", Detail: "31%"}, everything, "31%", true},
		{"busiest app", domain.Event{Kind: "high_cpu", Detail: "Highest: node"}, protocol.DefaultShares(), "", true},
	} {
		got, ok := shareEvent(test.event, test.shares)
		if ok != test.ok || ok && got.Detail != test.detail {
			t.Errorf("%s: %+v, %v", test.name, got, ok)
		}
	}
}

// TestNoCommandLines looks through everything an agent that shares all can
// send for the sample command lines.
func TestNoCommandLines(t *testing.T) {
	demo := engine.NewDemo()
	line, _ := demo.CommandLine(t.Context(), 4977, 0)
	if line == "" {
		t.Skip("no sample command line")
	}
	a := &Agent{config: Config{Shares: protocol.Shares{Events: true, Services: true, Apps: true, Connections: true}}}
	a.engine = engine.New(engine.Options{Collector: demo, OnEvent: a.onEvent, ByApp: true})
	a.engine.Start(t.Context())
	eventually(t, "a reading", func() bool { r, ok := a.reading(t.Context()); return ok && r.CPU != nil && len(r.Apps) > 0 })
	list, _ := a.list(t.Context(), protocol.Processes)
	a.mu.Lock()
	defer a.mu.Unlock()
	data, err := json.Marshal([]any{list, a.info(), a.events})
	if err != nil || strings.Contains(string(data), line) {
		t.Fatalf("a command line was found (%v)", err)
	}
}
