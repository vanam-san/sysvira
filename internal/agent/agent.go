package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/engine"
	"github.com/vanam-san/sysvira/internal/monitor"
	"github.com/vanam-san/sysvira/internal/protocol"
)

const (
	maxEvents = 500
	longest   = time.Minute // between tries while the hub is away
)

// client talks to one pinned hub.
type client struct {
	address string
	http    *http.Client
}

func newClient(c Config, own *tls.Certificate) *client {
	return &client{c.Hub, &http.Client{
		Timeout: 45 * time.Second,
		// A redirect could lead away from the pinned hub.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			TLSClientConfig: protocol.ClientTLS(c.Authority, own), TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 90 * time.Second,
			DialContext: (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		},
	}}
}

// hubError is an answer in which the hub refused something.
type hubError struct {
	status int
	protocol.Failure
}

func (e hubError) Error() string { return e.Failure.Error }

func (c *client) post(ctx context.Context, path string, body, into any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+c.address+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	limited := io.LimitReader(response.Body, 1<<20)
	if response.StatusCode >= 300 {
		failure := hubError{status: response.StatusCode}
		if json.NewDecoder(limited).Decode(&failure.Failure) != nil || failure.Failure.Error == "" {
			failure.Failure.Error = fmt.Sprintf("the server answered with status %d", response.StatusCode)
		}
		failure.Failure.Error = domain.Clean(failure.Failure.Error)
		return failure
	}
	if into == nil {
		_, _ = io.Copy(io.Discard, limited)
		return nil
	}
	return json.NewDecoder(limited).Decode(into)
}

// Reason explains a failed connection without raw error text.
func Reason(err error) string {
	var refused hubError
	var name *net.DNSError
	var timeout net.Error
	switch {
	case errors.As(err, &refused):
		return refused.Failure.Error
	case errors.Is(err, protocol.ErrIdentity):
		return protocol.ErrIdentity.Error()
	case errors.As(err, &name):
		return "the hub's name wasn't found on this network"
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, wsaRefused):
		return "the hub's computer answered, but no hub is running on that port"
	case errors.As(err, &timeout) && timeout.Timeout():
		return "no answer from the hub. Check the address and the firewall"
	}
	return "the hub can't be reached. Check the address and the firewall"
}

// wsaRefused is the Windows socket code for a refused connection.
const wsaRefused = syscall.Errno(10061)

// Request asks a hub to accept this computer and returns the code that a
// person compares on both sides.
func Request(ctx context.Context, dir, keyText, name, version string, shares protocol.Shares) (Config, error) {
	key, err := protocol.ParseKey(keyText)
	if err != nil {
		return Config{}, err
	}
	if name == "" {
		name, _ = os.Hostname()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Config{}, errors.New("could not create the agent's folder")
	}
	own, err := ownKey(dir)
	if err != nil {
		return Config{}, err
	}
	raw, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, own)
	if err != nil {
		return Config{}, err
	}
	c := Config{Hub: key.Address, Authority: key.Hub, State: protocol.Waiting, Name: name, Shares: shares, Asked: time.Now().UnixMilli()}
	var answer protocol.JoinResponse
	err = newClient(c, nil).post(ctx, protocol.PathJoin, protocol.JoinRequest{
		Version: protocol.Version, Secret: key.Secret, Request: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: raw})),
		Name: name, OS: systemName(ctx), Arch: runtime.GOARCH, App: version, Shares: shares,
	}, &answer)
	if err != nil {
		return Config{}, errors.New(Reason(err))
	}
	c.ID, c.Token, c.Code = answer.ID, answer.Token, answer.Code
	return c, c.save(dir)
}

func systemName(ctx context.Context) string {
	host := monitor.ReadHost(ctx)
	return host.OS
}

type Options struct {
	Dir     string
	Version string
	// Status is a file that others on this computer may read. Empty writes none.
	Status string
	// Collector replaces the real system in tests.
	Collector engine.Collector
	// Every replaces the reporting interval in tests.
	Every time.Duration
}

type Agent struct {
	options Options
	config  Config
	engine  *engine.Engine

	containers sync.Mutex // guards reader
	reader     monitor.ContainerReader

	mu       sync.Mutex
	status   Status
	readings []protocol.Reading
	events   []domain.Event
	lastRead int64
	failed   *protocol.ServiceCount
	disks    []monitor.DiskHealth
}

// New prepares an agent that was set up with Request.
func New(options Options) (*Agent, error) {
	c, err := Load(options.Dir)
	if err != nil {
		return nil, err
	}
	if options.Every == 0 {
		options.Every = protocol.ReportEvery
	}
	a := &Agent{options: options, config: c, disks: []monitor.DiskHealth{}}
	a.status = Status{State: c.State, Hub: c.Hub, Name: c.Name, Code: c.Code, Shares: c.Shares, Accepted: c.Decided}
	return a, nil
}

func (a *Agent) setStatus(change func(*Status)) {
	a.mu.Lock()
	change(&a.status)
	a.status.Queued, a.status.Events, a.status.Updated = len(a.readings), len(a.events), time.Now().UnixMilli()
	status := a.status
	a.mu.Unlock()
	if a.options.Status == "" {
		return
	}
	if data, err := json.Marshal(status); err == nil && config.WriteFile(a.options.Status, data) == nil {
		_ = os.Chmod(a.options.Status, 0o644)
	}
}

// Status returns the current state.
func (a *Agent) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.status
}

func (a *Agent) decided(state, certificate string) error {
	a.config.State, a.config.Certificate, a.config.Decided = state, certificate, time.Now().UnixMilli()
	if state != protocol.Accepted {
		a.config.Token = ""
	}
	return a.config.save(a.options.Dir)
}

// Run waits for approval and then reports until ctx ends. It also returns when
// the hub ended the connection for good, because trying again can't help.
func (a *Agent) Run(ctx context.Context) error {
	if a.config.State == protocol.Waiting {
		a.setStatus(func(s *Status) { s.State = protocol.Waiting })
		if err := a.wait(ctx); err != nil || ctx.Err() != nil {
			return err
		}
	}
	if a.config.State != protocol.Accepted {
		a.setStatus(func(s *Status) { s.State = a.config.State })
		return nil
	}
	own, err := a.config.certificate(a.options.Dir)
	if err != nil {
		return err
	}
	a.setStatus(func(s *Status) { s.State, s.Accepted = "connected", a.config.Decided })
	hub := newClient(a.config, own)

	settings := config.Defaults()
	settings.Notifications = false
	a.engine = engine.New(engine.Options{Settings: settings, Collector: a.options.Collector, ByApp: a.config.Shares.Apps, OnEvent: a.onEvent})
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.engine.Start(ctx)

	var wg sync.WaitGroup
	ready := make(chan struct{}, 1)
	wg.Go(func() { a.collect(ctx, ready) })
	wg.Go(func() { a.slow(ctx) })
	wg.Go(func() { a.answer(ctx, hub) })
	removed := a.send(ctx, hub, ready)
	cancel()
	wg.Wait()
	if removed {
		if err := a.decided(protocol.Removed, ""); err != nil {
			return err
		}
		a.setStatus(func(s *Status) { s.State, s.Reason = protocol.Removed, "someone removed this computer on the hub" })
	}
	return nil
}

func (a *Agent) wait(ctx context.Context) error {
	hub, pause := newClient(a.config, nil), 2*time.Second
	for ctx.Err() == nil {
		var answer protocol.StatusResponse
		err := hub.post(ctx, protocol.PathStatus, protocol.StatusRequest{ID: a.config.ID, Token: a.config.Token}, &answer)
		switch {
		case ctx.Err() != nil:
			return nil
		case err != nil:
			a.setStatus(func(s *Status) { s.Reason, s.Retry = Reason(err), time.Now().Add(pause).UnixMilli() })
			sleep(ctx, pause)
			pause = min(2*pause, longest)
			continue
		case answer.State != protocol.Waiting:
			switch answer.State {
			case protocol.Accepted, protocol.Rejected, protocol.Removed, protocol.Expired:
				a.setStatus(func(s *Status) { s.State, s.Reason, s.Retry = answer.State, "", 0 })
				return a.decided(answer.State, answer.Certificate)
			}
			return errors.New("the hub sent an answer this version doesn't know")
		}
		pause = 2 * time.Second
		a.setStatus(func(s *Status) { s.Reason, s.Retry = "", 0 })
	}
	return nil
}

func sleep(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// collect takes a reading at each interval and keeps a bounded backlog.
func (a *Agent) collect(ctx context.Context, ready chan<- struct{}) {
	for {
		sleep(ctx, a.options.Every)
		if ctx.Err() != nil {
			return
		}
		reading, ok := a.reading(ctx)
		if !ok {
			continue
		}
		a.mu.Lock()
		a.readings = append(a.readings, reading)
		if extra := len(a.readings) - protocol.Backlog; extra > 0 {
			a.readings = append([]protocol.Reading(nil), a.readings[extra:]...)
		}
		a.mu.Unlock()
		select {
		case ready <- struct{}{}:
		default:
		}
	}
}

// slow reads what changes rarely or is costly to read.
func (a *Agent) slow(ctx context.Context) {
	for round := 0; ctx.Err() == nil; round++ {
		if a.config.Shares.Services {
			if count := a.services(ctx); count != nil {
				a.mu.Lock()
				a.failed = count
				a.mu.Unlock()
			}
		}
		if round%10 == 0 {
			if disks, status := a.engine.DiskHealth(ctx); status.State == domain.Available || status.State == domain.Partial {
				a.mu.Lock()
				a.disks = disks
				a.mu.Unlock()
			}
		}
		sleep(ctx, time.Minute)
	}
}

// send delivers the backlog, oldest first. It returns true when the hub says
// that this agent was removed.
func (a *Agent) send(ctx context.Context, hub *client, ready <-chan struct{}) bool {
	pause := 5 * time.Second
	for {
		select {
		case <-ctx.Done():
			return false
		case <-ready:
		}
		for more := true; more && ctx.Err() == nil; {
			a.mu.Lock()
			readings := a.readings[:min(len(a.readings), protocol.MaxBatch)]
			events := a.events[:min(len(a.events), maxEvents)]
			last := int64(0)
			if len(readings) > 0 {
				last = readings[len(readings)-1].Time
			}
			report := protocol.Report{Info: a.info(), Readings: readings, Events: events, Sent: time.Now().UnixMilli()}
			sentEvents := map[[2]int64]bool{}
			for _, event := range events {
				sentEvents[eventKey(event)] = true
			}
			a.mu.Unlock()

			err := hub.post(ctx, protocol.PathReport, report, nil)
			var refused hubError
			if errors.As(err, &refused) && refused.status == http.StatusUnauthorized && refused.Code == protocol.CodeRemoved {
				return true
			}
			tooBig := errors.As(err, &refused) && refused.status == http.StatusBadRequest
			if err != nil && !tooBig {
				if ctx.Err() != nil {
					return false
				}
				a.setStatus(func(s *Status) {
					s.State, s.Reason, s.Retry = "retrying", Reason(err), time.Now().Add(pause).UnixMilli()
				})
				sleep(ctx, pause)
				pause = min(2*pause, longest)
				continue
			}
			pause = 5 * time.Second
			// A batch the hub can't read would block everything after it.
			a.mu.Lock()
			for len(a.readings) > 0 && a.readings[0].Time <= last {
				a.readings = a.readings[1:]
			}
			kept := []domain.Event{}
			for _, event := range a.events {
				if !sentEvents[eventKey(event)] {
					kept = append(kept, event)
				}
			}
			a.events = kept
			more = len(a.readings) > 0
			a.mu.Unlock()
			a.setStatus(func(s *Status) {
				s.State, s.Reason, s.Retry = "connected", "", 0
				if !tooBig {
					s.LastSent = time.Now().UnixMilli()
				} else {
					s.Reason = refused.Failure.Error
				}
			})
		}
	}
}

func eventKey(e domain.Event) [2]int64 { return [2]int64{e.Time, int64(e.ID)} }

// answer waits for the hub to ask for a list and sends it, if it is shared.
func (a *Agent) answer(ctx context.Context, hub *client) {
	for ctx.Err() == nil {
		var request protocol.Request
		if err := hub.post(ctx, protocol.PathNext, struct{}{}, &request); err != nil {
			sleep(ctx, 5*time.Second)
			continue
		}
		if request.ID == "" {
			continue
		}
		answer := protocol.Answer{ID: request.ID}
		list, ok := a.list(ctx, request.Kind)
		if ok {
			data, err := json.Marshal(list)
			answer.Data, ok = data, err == nil
		}
		answer.Refused = !ok
		if !ok {
			answer.Data = json.RawMessage("null")
		}
		_ = hub.post(ctx, protocol.PathAnswer, answer, nil)
	}
}
