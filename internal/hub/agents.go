package hub

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/vanam-san/sysvira/internal/alerts"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/engine"
	"github.com/vanam-san/sysvira/internal/monitor"
	"github.com/vanam-san/sysvira/internal/protocol"
	"github.com/vanam-san/sysvira/internal/sockets"
)

const (
	maxWaiting     = 100
	maxMachines    = 500
	maxText        = 500
	maxBatchEvents = 500
	maxListRows    = 5000
)

// failure is an error that is safe to show, with its HTTP status.
type failure struct {
	status int
	code   string
	text   string
}

func (f failure) Error() string { return f.text }

func refuse(status int, code, text string) error { return failure{status, code, text} }

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, err error) {
	var f failure
	if !errors.As(err, &f) {
		f = failure{http.StatusInternalServerError, "", "something went wrong on the hub"}
	}
	writeJSON(w, f.status, protocol.Failure{Error: f.text, Code: f.code})
}

// decode reads a bounded JSON body.
func decode(w http.ResponseWriter, r *http.Request, limit int64, into any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	if err := decoder.Decode(into); err != nil {
		return refuse(http.StatusBadRequest, "", "the message isn't valid")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return refuse(http.StatusBadRequest, "", "the message isn't valid")
	}
	return nil
}

func remoteAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return ""
	}
	return host
}

// tame makes untrusted values safe to store and show: text loses control
// characters and gets a length limit, and lists get a size limit.
func tame(value reflect.Value, rows int) {
	switch value.Kind() {
	case reflect.Pointer:
		if !value.IsNil() {
			tame(value.Elem(), rows)
		}
	case reflect.Struct:
		for i := range value.NumField() {
			if value.Field(i).CanSet() {
				tame(value.Field(i), rows)
			}
		}
	case reflect.Slice:
		if value.Type().Elem().Kind() == reflect.Uint8 {
			return
		}
		if value.IsNil() {
			// The interface expects lists, never null.
			value.Set(reflect.MakeSlice(value.Type(), 0, 0))
		}
		if value.Len() > rows {
			value.Set(value.Slice(0, rows))
		}
		for i := range value.Len() {
			tame(value.Index(i), rows)
		}
	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String {
			return
		}
		next := reflect.MakeMap(value.Type())
		for i, key := range value.MapKeys() {
			if i >= rows {
				break
			}
			item := reflect.New(value.Type().Elem()).Elem()
			item.Set(value.MapIndex(key))
			tame(item, rows)
			next.SetMapIndex(reflect.ValueOf(short(key.String())).Convert(value.Type().Key()), item)
		}
		value.Set(next)
	case reflect.String:
		value.SetString(short(value.String()))
	}
}

func short(text string) string {
	text = domain.Clean(text)
	if runes := []rune(text); len(runes) > maxText {
		return string(runes[:maxText])
	}
	return text
}

// NewKey describes a key to create.
type NewKey struct {
	Name  string `json:"name"`
	Uses  int    `json:"uses"`
	Hours int    `json:"hours"`
	// Ask is false when every agent with the key is accepted at once.
	Ask bool `json:"ask"`
}

// CreateKey returns the key text. It can't be shown again, because the hub
// keeps only a hash.
func (h *Hub) CreateKey(ctx context.Context, given NewKey, by string) (string, error) {
	given.Name = short(given.Name)
	if given.Name == "" {
		given.Name = "New machines"
	}
	if given.Uses < 1 || given.Uses > 100 {
		return "", refuse(http.StatusBadRequest, "", "a key can be used for 1 to 100 machines")
	}
	if given.Hours < 1 || given.Hours > 24*30 {
		return "", refuse(http.StatusBadRequest, "", "a key can last from 1 hour to 30 days")
	}
	key := protocol.Key{Address: h.Settings().Address, Secret: random(16), Hub: h.ca.fingerprint()}
	text, now := key.String(), time.Now()
	_, err := h.db.ExecContext(ctx, "INSERT INTO keys (name, hash, hint, uses, until, ask, created, created_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		given.Name, hash(key.Secret), text[len(text)-4:], given.Uses, now.Add(time.Duration(given.Hours)*time.Hour).UnixMilli(), given.Ask, now.UnixMilli(), by)
	return text, err
}

func (h *Hub) handleJoin(w http.ResponseWriter, r *http.Request) error {
	if !h.joins.allow(remoteAddress(r)) {
		return refuse(http.StatusTooManyRequests, "", "too many tries. Wait a minute")
	}
	var request protocol.JoinRequest
	if err := decode(w, r, 32<<10, &request); err != nil {
		return err
	}
	if request.Version != protocol.Version {
		return refuse(http.StatusBadRequest, protocol.CodeVersion, "this agent and the hub have different versions. Update the older one")
	}
	tame(reflect.ValueOf(&request.Shares), 10)
	_, publicKey, err := parseRequest(request.Request)
	if err != nil {
		return refuse(http.StatusBadRequest, "", err.Error())
	}
	now, token := time.Now(), random(32)

	h.mu.Lock()
	defer h.mu.Unlock()
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var key struct {
		id, until     int64
		uses, used    int
		ask, revoked  bool
		name, creator string
	}
	err = tx.QueryRowContext(r.Context(), "SELECT id, until, uses, used, ask, revoked, name, created_by FROM keys WHERE hash = ?", hash(strings.ToLower(request.Secret))).
		Scan(&key.id, &key.until, &key.uses, &key.used, &key.ask, &key.revoked, &key.name, &key.creator)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return refuse(http.StatusForbidden, protocol.CodeKey, "the hub doesn't know this key. Create a new one on the hub")
	case err != nil:
		return err
	case key.revoked:
		return refuse(http.StatusForbidden, protocol.CodeKey, "this key was revoked. Create a new one on the hub")
	case now.UnixMilli() > key.until:
		return refuse(http.StatusForbidden, protocol.CodeKey, "this key has expired. Create a new one on the hub")
	}

	var known *live
	waiting, total := 0, 0
	for _, l := range h.machines {
		if l.PublicKey == publicKey {
			known = l
		}
		if l.State == protocol.Waiting {
			waiting++
		}
		total++
	}
	if known != nil {
		switch known.State {
		case protocol.Rejected:
			return refuse(http.StatusForbidden, protocol.CodeBlocked, "the hub rejected this computer. Someone must unblock it on the hub first")
		case protocol.Waiting, protocol.Accepted:
			// The agent asked before and lost the answer.
			if _, err := tx.ExecContext(r.Context(), "UPDATE machines SET token = ? WHERE id = ?", hash(token), known.ID); err != nil {
				return err
			}
			if err := tx.Commit(); err != nil {
				return err
			}
			known.Token = hash(token)
			writeJSON(w, http.StatusOK, protocol.JoinResponse{ID: known.ID, Token: token, Code: known.Code})
			return nil
		}
	}
	if key.used >= key.uses {
		return refuse(http.StatusForbidden, protocol.CodeKey, fmt.Sprintf("this key was already used on %d of %d machines. Create a new one on the hub", key.used, key.uses))
	}
	if waiting >= maxWaiting || total >= maxMachines {
		return refuse(http.StatusTooManyRequests, "", "too many machines are waiting. Answer them on the hub first")
	}
	m := machine{
		ID: random(10), Name: short(request.Name), OS: short(request.OS), Arch: short(request.Arch), App: short(request.App), Address: remoteAddress(r),
		State: protocol.Waiting, PublicKey: publicKey, Request: request.Request, Token: hash(token), Code: newCode(), KeyName: key.name, Asked: now.UnixMilli(), Shares: request.Shares,
	}
	if m.Name == "" {
		m.Name = m.Address
	}
	if known != nil {
		// Its access was removed earlier. It keeps its history.
		m.ID = known.ID
		_, err = tx.ExecContext(r.Context(), "UPDATE machines SET name = ?, os = ?, arch = ?, app = ?, address = ?, state = ?, request = ?, certificate = '', token = ?, code = ?, key_name = ?, asked = ?, decided = 0, decided_by = '' WHERE id = ?",
			m.Name, m.OS, m.Arch, m.App, m.Address, m.State, m.Request, m.Token, m.Code, m.KeyName, m.Asked, m.ID)
		m.Rules, m.Info, m.Seen = known.Rules, known.Info, known.Seen
	} else {
		err = insertMachine(r.Context(), tx, m)
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(r.Context(), "UPDATE keys SET used = used + 1 WHERE id = ?", key.id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	h.machines[m.ID] = h.newLive(m)
	if key.ask {
		go h.notify(Notice{Kind: "request", Severity: "info", Title: m.Name + " wants to connect", Detail: "Code " + m.Code[:3] + " " + m.Code[3:], Target: m.ID})
	} else if err := h.decide(r.Context(), m.ID, true, "the key “"+key.name+"”"); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, protocol.JoinResponse{ID: m.ID, Token: token, Code: m.Code})
	return nil
}

// handleStatus answers an agent that waits for a person. It holds the question
// open, so the agent learns about a decision quickly.
func (h *Hub) handleStatus(w http.ResponseWriter, r *http.Request) error {
	var request protocol.StatusRequest
	if err := decode(w, r, 4<<10, &request); err != nil {
		return err
	}
	deadline := time.Now().Add(protocol.WaitForRequest)
	for {
		response := protocol.StatusResponse{State: protocol.Expired}
		h.mu.RLock()
		if l := h.machines[request.ID]; l != nil && subtle.ConstantTimeCompare([]byte(l.Token), []byte(hash(request.Token))) == 1 && (l.State != protocol.Waiting || !h.expired(l, time.Now())) {
			response = protocol.StatusResponse{State: l.State, Certificate: l.Certificate}
		}
		h.mu.RUnlock()
		if response.State != protocol.Waiting || time.Now().After(deadline) {
			writeJSON(w, http.StatusOK, response)
			return nil
		}
		select {
		case <-r.Context().Done():
			return nil
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// Decide accepts or rejects a waiting machine.
func (h *Hub) Decide(ctx context.Context, id string, accept bool, by string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.decide(ctx, id, accept, by)
}

// decide needs h.mu.
func (h *Hub) decide(ctx context.Context, id string, accept bool, by string) error {
	l := h.machines[id]
	if l == nil || l.State != protocol.Waiting || h.expired(l, time.Now()) {
		return refuse(http.StatusNotFound, "", "this request is no longer waiting")
	}
	state, certificate := protocol.Rejected, ""
	if accept {
		request, _, err := parseRequest(l.Request)
		if err != nil {
			return err
		}
		if certificate, err = h.ca.signAgent(request, id); err != nil {
			return err
		}
		state = protocol.Accepted
	}
	now := time.Now().UnixMilli()
	if _, err := h.db.ExecContext(ctx, "UPDATE machines SET state = ?, certificate = ?, decided = ?, decided_by = ?, seen = ? WHERE id = ?", state, certificate, now, by, now, id); err != nil {
		return err
	}
	l.State, l.Certificate, l.Decided, l.DecidedBy, l.Seen = state, certificate, now, by, now
	return nil
}

// Remove ends a machine's access at once.
func (h *Hub) Remove(ctx context.Context, id string, deleteHistory bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	l := h.machines[id]
	if l == nil || l.State == protocol.Waiting {
		return refuse(http.StatusNotFound, "", "this machine isn't on the hub")
	}
	var err error
	if deleteHistory {
		_, err = h.db.ExecContext(ctx, "DELETE FROM machines WHERE id = ?", id)
	} else {
		_, err = h.db.ExecContext(ctx, "UPDATE machines SET state = ?, certificate = '', decided = ? WHERE id = ?", protocol.Removed, time.Now().UnixMilli(), id)
	}
	if err != nil {
		return err
	}
	if deleteHistory {
		delete(h.machines, id)
		h.alerts.Forget(id)
		return nil
	}
	l.State, l.Certificate, l.Decided, l.last = protocol.Removed, "", time.Now().UnixMilli(), nil
	go h.alerts.EndAll(id, "The machine was removed", time.Now())
	return nil
}

// Unblock forgets a rejected machine, so it may ask again.
func (h *Hub) Unblock(ctx context.Context, id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if l := h.machines[id]; l == nil || l.State != protocol.Rejected {
		return refuse(http.StatusNotFound, "", "this machine isn't blocked")
	}
	if _, err := h.db.ExecContext(ctx, "DELETE FROM machines WHERE id = ?", id); err != nil {
		return err
	}
	delete(h.machines, id)
	return nil
}

// agent returns the machine that a verified certificate belongs to.
func (h *Hub) agent(r *http.Request) (*live, error) {
	denied := refuse(http.StatusUnauthorized, protocol.CodeRemoved, "the hub doesn't accept this agent")
	if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
		return nil, denied
	}
	certificate := r.TLS.VerifiedChains[0][0]
	h.mu.RLock()
	defer h.mu.RUnlock()
	l := h.machines[certificate.Subject.CommonName]
	if l == nil || l.State != protocol.Accepted || l.PublicKey != keyHash(certificate.RawSubjectPublicKeyInfo) {
		return nil, denied
	}
	return l, nil
}

func (h *Hub) handleReport(w http.ResponseWriter, r *http.Request) error {
	l, err := h.agent(r)
	if err != nil {
		return err
	}
	var report protocol.Report
	if err := decode(w, r, 8<<20, &report); err != nil {
		return err
	}
	if len(report.Readings) > protocol.MaxBatch || len(report.Events) > maxBatchEvents {
		return refuse(http.StatusBadRequest, "", "the report is too long")
	}
	tame(reflect.ValueOf(&report), max(maxBatchEvents, protocol.MaxBatch))
	if err := h.Ingest(r.Context(), l.ID, report, remoteAddress(r), time.Now()); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Ingest stores a report and checks the rules.
func (h *Hub) Ingest(ctx context.Context, id string, report protocol.Report, address string, now time.Time) error {
	// A wrong clock on the agent would put readings in the future or the past.
	shift := now.UnixMilli() - report.Sent
	if shift > -5000 && shift < 5000 {
		shift = 0
	}
	shift -= shift % 1000
	oldest, newest := now.Add(-rawLasts+10*time.Minute).UnixMilli(), now.Add(10*time.Second).UnixMilli()
	readings := slices.DeleteFunc(report.Readings, func(p protocol.Reading) bool { return p.Time+shift < oldest || p.Time+shift > newest })
	for i := range readings {
		readings[i].Time += shift
	}
	info, err := json.Marshal(report.Info)
	if err != nil {
		return err
	}
	shares, err := json.Marshal(report.Info.Shares)
	if err != nil {
		return err
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := saveReadings(ctx, tx, id, readings); err != nil {
		return err
	}
	for _, event := range report.Events {
		origin := fmt.Sprintf("%d-%d", event.Time, event.ID)
		event.Time = min(event.Time+shift, now.UnixMilli())
		switch event.Severity {
		case domain.Info, domain.Warning, domain.Critical:
		default:
			event.Severity = domain.Info
		}
		data, err := json.Marshal(event)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO events (machine, time, severity, data, origin) VALUES (?, ?, ?, ?, ?)", id, event.Time, event.Severity, string(data), origin); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE machines SET name = ?, os = ?, arch = ?, app = ?, address = ?, seen = ?, shares = ?, info = ? WHERE id = ?",
		report.Info.Name, report.Info.OS, report.Info.Arch, report.Info.App, address, now.UnixMilli(), string(shares), string(info), id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	h.mu.Lock()
	l := h.machines[id]
	if l == nil || l.State != protocol.Accepted {
		h.mu.Unlock()
		return refuse(http.StatusUnauthorized, protocol.CodeRemoved, "the hub doesn't accept this agent")
	}
	l.Name, l.OS, l.Arch, l.App, l.Address = report.Info.Name, report.Info.OS, report.Info.Arch, report.Info.App, address
	l.Info, l.Shares, l.Seen, l.received = report.Info, report.Info.Shares, now.UnixMilli(), now
	fresh := false
	for i := range readings {
		if l.last == nil || readings[i].Time >= l.last.Time {
			l.last, fresh = &readings[i], true
		}
	}
	var last protocol.Reading
	if l.last != nil {
		last = *l.last
	}
	h.mu.Unlock()
	// Old readings that arrive late say nothing about now.
	h.check(l, report.Info, last, fresh && now.UnixMilli()-last.Time < onlineFor.Milliseconds(), now)
	return nil
}

func (h *Hub) check(l *live, info protocol.Info, last protocol.Reading, fresh bool, now time.Time) {
	l.detect.Lock()
	defer l.detect.Unlock()
	if fresh {
		var topCPU, topMemory string
		var cpu, memory float64
		for _, app := range last.Apps {
			if app.Name == "Other" {
				continue
			}
			if app.CPU != nil && *app.CPU > cpu {
				cpu, topCPU = *app.CPU, app.Name
			}
			if app.Memory != nil && *app.Memory > memory {
				memory, topMemory = *app.Memory, app.Name
			}
		}
		l.detector.Load("high_cpu", "CPU", last.CPU, topCPU, now)
		if last.Memory != nil && last.Total != nil && *last.Total > 0 {
			l.detector.Load("high_mem", "Memory", domain.Ptr(100**last.Memory / *last.Total), topMemory, now)
		}
	}
	if info.Statuses["volumes"].State == domain.Available {
		volumes := make([]monitor.Volume, 0, len(info.Volumes))
		for _, v := range info.Volumes {
			volumes = append(volumes, monitor.Volume{Name: v.Name, ReadOnly: v.ReadOnly, Usage: monitor.Usage{Used: v.Usage.Used, Total: v.Usage.Total}})
		}
		l.detector.Volumes(volumes)
	}
	l.detector.Battery(info.Battery)
	rules := h.rules(l.ID)
	if info.Services != nil && rules["service"].Enabled {
		failed := map[string]bool{}
		for _, item := range info.Services.Failed {
			failed[item.ID] = true
			h.alerts.Observe(l.ID, alerts.Signal{Active: true, Kind: "service", Target: item.ID, Severity: domain.Warning, Title: item.Name + " failed", Detail: item.Detail}, now)
		}
		h.alerts.EndOthers(l.ID, "service", failed, "The service recovered", now)
	}
	if len(info.Disks) > 0 && rules["health"].Enabled {
		bad := map[string]bool{}
		for _, disk := range info.Disks {
			if disk.Health == "" || disk.Health == "healthy" || disk.Health == "unknown" {
				continue
			}
			bad[disk.Name] = true
			severity := domain.Critical
			if disk.Health == "warning" {
				severity = domain.Warning
			}
			h.alerts.Observe(l.ID, alerts.Signal{Active: true, Kind: "health", Target: disk.Name, Severity: severity, Title: disk.Name + " may be failing", Detail: "The drive reports: " + disk.Health}, now)
		}
		h.alerts.EndOthers(l.ID, "health", bad, "The drive reports no problem", now)
	}
}

// handleNext holds an agent's question open until someone looks at a list.
func (h *Hub) handleNext(w http.ResponseWriter, r *http.Request) error {
	l, err := h.agent(r)
	if err != nil {
		return err
	}
	timer := time.NewTimer(protocol.WaitForRequest)
	defer timer.Stop()
	for {
		l.ask.Lock()
		if len(l.queue) > 0 {
			next := l.queue[0]
			l.queue = l.queue[1:]
			l.ask.Unlock()
			writeJSON(w, http.StatusOK, next)
			return nil
		}
		l.ask.Unlock()
		select {
		case <-l.wake:
		case <-timer.C:
			writeJSON(w, http.StatusOK, protocol.Request{})
			return nil
		case <-r.Context().Done():
			return nil
		}
	}
}

func (h *Hub) handleAnswer(w http.ResponseWriter, r *http.Request) error {
	l, err := h.agent(r)
	if err != nil {
		return err
	}
	var answer protocol.Answer
	if err := decode(w, r, 8<<20, &answer); err != nil {
		return err
	}
	l.ask.Lock()
	reply := l.waiting[answer.ID]
	delete(l.waiting, answer.ID)
	l.ask.Unlock()
	if reply != nil {
		reply <- answer
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// list types by kind. Anything else in an answer is dropped.
func listFor(kind string) any {
	switch kind {
	case protocol.Processes:
		return &engine.ProcessList{}
	case protocol.Connections:
		return &sockets.List{}
	case protocol.Containers:
		return &protocol.ContainerList{}
	case protocol.Services:
		return &protocol.Inventory{}
	}
	return nil
}

func shared(s protocol.Shares, kind string) bool {
	switch kind {
	case protocol.Processes:
		return s.Apps
	case protocol.Connections:
		return s.Connections
	case protocol.Containers:
		return s.Containers
	case protocol.Services:
		return s.Services
	}
	return false
}

// Ask gets a live list from an agent.
func (h *Hub) Ask(ctx context.Context, id, kind string) (any, error) {
	into := listFor(kind)
	h.mu.RLock()
	l := h.machines[id]
	var known, online, allowed bool
	if l != nil && l.State == protocol.Accepted {
		known, online, allowed = true, time.Since(l.received) < onlineFor, shared(l.Shares, kind)
	}
	h.mu.RUnlock()
	switch {
	case !known || into == nil:
		return nil, refuse(http.StatusNotFound, "", "this machine isn't on the hub")
	case !allowed:
		return nil, refuse(http.StatusForbidden, "notshared", "this machine doesn't share this")
	case !online:
		return nil, refuse(http.StatusServiceUnavailable, "offline", "this machine is offline")
	}
	if h.options.Demo {
		return h.demoList(kind)
	}
	request, reply := protocol.Request{ID: random(10), Kind: kind}, make(chan protocol.Answer, 1)
	l.ask.Lock()
	if len(l.queue) >= 20 {
		l.ask.Unlock()
		return nil, refuse(http.StatusServiceUnavailable, "", "this machine is busy. Try again")
	}
	l.queue = append(l.queue, request)
	l.waiting[request.ID] = reply
	l.ask.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
	defer func() {
		l.ask.Lock()
		defer l.ask.Unlock()
		delete(l.waiting, request.ID)
		l.queue = slices.DeleteFunc(l.queue, func(q protocol.Request) bool { return q.ID == request.ID })
	}()
	select {
	case answer := <-reply:
		if answer.Refused {
			return nil, refuse(http.StatusForbidden, "notshared", "this machine doesn't share this")
		}
		if err := json.Unmarshal(answer.Data, into); err != nil {
			return nil, refuse(http.StatusBadGateway, "", "the machine sent an answer the hub can't read")
		}
		tame(reflect.ValueOf(into), maxListRows)
		return into, nil
	case <-time.After(15 * time.Second):
		return nil, refuse(http.StatusGatewayTimeout, "offline", "the machine didn't answer in time")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
