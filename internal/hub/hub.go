// Package hub receives readings from agents that a person accepted, keeps
// their history and serves the web interface.
package hub

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/vanam-san/sysvira/internal/alerts"
	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/events"
	"github.com/vanam-san/sysvira/internal/protocol"
)

const (
	// onlineFor is how long after its last report a machine counts as online.
	onlineFor  = 35 * time.Second
	maxNotices = 200
	localFile  = "local.json"
)

type Options struct {
	// Dir holds the database, certificates and alerts.
	Dir     string
	Version string
	// Web is the built interface.
	Web fs.FS
	// Demo signs everyone in and never accepts agents. It must only listen on
	// this computer.
	Demo bool
}

type Hub struct {
	options Options
	db      *sql.DB
	ca      *authority
	alerts  *alerts.Tracker
	started time.Time
	local   string // hash of the token that lets the command line in
	logins  *limiter
	joins   *limiter
	hashing chan struct{} // bounds costly password checks

	mu       sync.RWMutex
	settings Settings
	machines map[string]*live
	notices  []Notice
	noticeID uint64
}

// live is a machine with what only matters while the hub runs.
type live struct {
	machine // guarded by Hub.mu

	last     *protocol.Reading // guarded by Hub.mu
	received time.Time         // guarded by Hub.mu

	detect   sync.Mutex
	detector events.Detector

	ask     sync.Mutex
	queue   []protocol.Request
	wake    chan struct{}
	waiting map[string]chan protocol.Answer
}

// Notice is something the interface shows as a notification.
type Notice struct {
	ID       uint64 `json:"id"`
	Time     int64  `json:"time"`
	Kind     string `json:"kind"` // request or alert
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Target   string `json:"target"` // request or alert ID
}

// Open prepares a hub. Call Close when done.
func Open(options Options) (*Hub, error) {
	if err := os.MkdirAll(options.Dir, 0o700); err != nil {
		return nil, errors.New("could not create the hub's folder")
	}
	ca, err := openAuthority(options.Dir)
	if err != nil {
		return nil, err
	}
	db, err := openStore(options.Dir)
	if err != nil {
		return nil, err
	}
	h := &Hub{options: options, db: db, ca: ca, started: time.Now(), machines: map[string]*live{}, logins: newLimiter(10, time.Minute), joins: newLimiter(20, time.Minute), hashing: make(chan struct{}, 2)}
	fail := func(err error) (*Hub, error) {
		_ = db.Close()
		return nil, err
	}
	if h.settings, err = loadSettings(db); err != nil {
		return fail(err)
	}
	h.alerts = alerts.New(filepath.Join(options.Dir, "alerts.json"), h.onAlert)
	h.configureAlerts(h.settings)
	list, err := loadMachines(db)
	if err != nil {
		return fail(errors.New("could not read the hub's machines"))
	}
	for _, m := range list {
		h.machines[m.ID] = h.newLive(m)
	}
	return h, nil
}

func (h *Hub) Close() error {
	_ = h.alerts.Save()
	return h.db.Close()
}

func (h *Hub) configureAlerts(s Settings) {
	h.alerts.Configure(time.Duration(s.ReminderMinutes)*time.Minute, time.Duration(s.SettleSeconds)*time.Second)
}

func (h *Hub) newLive(m machine) *live {
	l := &live{machine: m, wake: make(chan struct{}, 1), waiting: map[string]chan protocol.Answer{}}
	id := m.ID
	l.detector = events.Detector{
		Emit:    func(domain.Event) {}, // agents send their own events
		Rules:   func() map[string]config.Rule { return h.rules(id) },
		Alert:   func(s alerts.Signal) { h.alerts.Observe(id, s, time.Now()) },
		Present: func(kind string, targets map[string]bool) { h.alerts.Present(id, kind, targets, time.Now()) },
	}
	return l
}

// rules returns the hub's rules with one machine's own limits on top.
func (h *Hub) rules(id string) map[string]config.Rule {
	h.mu.RLock()
	defer h.mu.RUnlock()
	result := make(map[string]config.Rule, len(h.settings.Rules))
	for name, rule := range h.settings.Rules {
		result[name] = rule
	}
	if l := h.machines[id]; l != nil {
		for name, rule := range l.Rules {
			result[name] = rule
		}
	}
	return result
}

func (h *Hub) Settings() Settings {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.settings
}

// Update changes the settings with one function, so two people can't undo each
// other's change.
func (h *Hub) Update(change func(*Settings) error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	next := h.settings
	if err := change(&next); err != nil {
		return err
	}
	next = next.normalize()
	if err := saveSettings(h.db, next); err != nil {
		return err
	}
	h.settings = next
	h.configureAlerts(next)
	return nil
}

// Run serves until ctx ends.
func (h *Hub) Run(ctx context.Context, listen string) error {
	listener, err := net.Listen("tcp", listen)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", listen, err)
	}
	return h.Serve(ctx, listener)
}

func (h *Hub) Serve(ctx context.Context, listener net.Listener) error {
	if err := h.openLocal(listener); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	server := &http.Server{
		Handler: h.Handler(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute, WriteTimeout: 2 * time.Minute, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10,
		// Failed handshakes are everyday noise on a network port.
		ErrorLog: log.New(discard{}, "", 0),
		// Long questions end when the hub stops.
		BaseContext: func(net.Listener) context.Context { return ctx },
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS12, ClientAuth: tls.VerifyClientCertIfGiven, ClientCAs: h.ca.pool(),
			GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
				return h.ca.serverCertificate(h.Settings().Address)
			},
		},
	}
	go h.work(ctx)
	go func() {
		<-ctx.Done()
		stop, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		_ = server.Shutdown(stop)
	}()
	if err := server.ServeTLS(listener, "", ""); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

// work watches for quiet machines and tidies up.
func (h *Hub) work(ctx context.Context) {
	tick, clean := time.NewTicker(5*time.Second), time.NewTicker(10*time.Minute)
	defer tick.Stop()
	defer clean.Stop()
	h.clean(ctx)
	for {
		select {
		case <-ctx.Done():
			_ = h.alerts.Save()
			return
		case <-clean.C:
			h.clean(ctx)
		case now := <-tick.C:
			h.checkContact(now)
			h.alerts.Tick(now)
			if err := h.alerts.Save(); err != nil {
				log.Print("could not save alerts: ", err)
			}
		}
	}
}

func (h *Hub) clean(ctx context.Context) {
	if h.options.Demo {
		return
	}
	now := time.Now()
	if err := tidy(ctx, h.db, h.Settings(), now); err != nil && ctx.Err() == nil {
		log.Print("could not tidy the database: ", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, l := range h.machines {
		if l.State == protocol.Waiting && h.expired(l, now) {
			if _, err := h.db.ExecContext(ctx, "DELETE FROM machines WHERE id = ?", id); err == nil {
				delete(h.machines, id)
			}
		}
	}
}

// expired needs h.mu.
func (h *Hub) expired(l *live, now time.Time) bool {
	return now.UnixMilli()-l.Asked > (time.Duration(h.settings.AskHours) * time.Hour).Milliseconds()
}

// checkContact opens an alert for each accepted machine that went quiet.
func (h *Hub) checkContact(now time.Time) {
	type state struct {
		id   string
		seen time.Time
	}
	var list []state
	h.mu.RLock()
	for id, l := range h.machines {
		if l.State != protocol.Accepted {
			continue
		}
		seen := time.UnixMilli(l.Seen)
		// After a restart, agents need a moment to come back.
		if !h.options.Demo && seen.Before(h.started) {
			seen = h.started
		}
		list = append(list, state{id, seen})
	}
	h.mu.RUnlock()
	for _, m := range list {
		rule := h.rules(m.id)["offline"]
		if !rule.Enabled {
			continue
		}
		quiet := now.Sub(m.seen)
		signal := alerts.Signal{Active: quiet >= time.Duration(rule.Seconds)*time.Second, Kind: "offline", Target: "machine", Severity: domain.Critical, Title: "Machine is offline", Detail: "No contact for more than " + domain.Span(time.Duration(rule.Seconds)*time.Second)}
		if !signal.Active {
			if quiet > onlineFor {
				continue // not back yet
			}
			signal.Detail = "The machine is back"
		}
		h.alerts.Observe(m.id, signal, now)
	}
}

func (h *Hub) onAlert(alert alerts.Alert, reason alerts.Reason) {
	if reason == alerts.Seen || alert.Kind != "test" && !h.rules(alert.Machine)[alert.Kind].Notify {
		return
	}
	title, detail := alert.Title, alert.Detail
	switch reason {
	case alerts.Reminder:
		title = "Still open: " + title
	case alerts.Ended:
		title = "Resolved: " + title
		detail = "Lasted " + domain.Span(time.Duration(alert.Resolved-alert.Started)*time.Millisecond)
	}
	h.mu.RLock()
	if l := h.machines[alert.Machine]; l != nil {
		detail = l.Name + " · " + detail
	}
	h.mu.RUnlock()
	h.notify(Notice{Kind: "alert", Severity: string(alert.Severity), Title: title, Detail: detail, Target: fmt.Sprint(alert.ID)})
}

func (h *Hub) notify(n Notice) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.noticeID++
	n.ID, n.Time = h.noticeID, time.Now().UnixMilli()
	h.notices = append(h.notices, n)
	if extra := len(h.notices) - maxNotices; extra > 0 {
		h.notices = append([]Notice(nil), h.notices[extra:]...)
	}
}

func random(size int) string {
	data := make([]byte, size)
	_, _ = rand.Read(data) // never fails since Go 1.24
	return protocol.Encode(data)
}

// hash is for random secrets only. Passwords use a slow hash.
func hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return protocol.Encode(sum[:])
}

// newCode returns six random digits.
func newCode() string {
	for {
		var data [4]byte
		_, _ = rand.Read(data[:])
		if n := binary.BigEndian.Uint32(data[:]); n < 4_294_000_000 {
			return fmt.Sprintf("%06d", n%1_000_000)
		}
	}
}

// limiter slows down guessing. It counts tries per address and minute.
type limiter struct {
	mu     sync.Mutex
	most   int
	window time.Duration
	reset  time.Time
	tries  map[string]int
}

func newLimiter(most int, window time.Duration) *limiter {
	return &limiter{most: most, window: window, tries: map[string]int{}}
}

func (l *limiter) allow(who string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := time.Now(); now.After(l.reset) || len(l.tries) > 10_000 {
		l.reset, l.tries = now.Add(l.window), map[string]int{}
	}
	l.tries[who]++
	return l.tries[who] <= l.most
}
