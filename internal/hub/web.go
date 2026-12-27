package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vanam-san/sysvira/internal/alerts"
	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/protocol"
)

type handler func(http.ResponseWriter, *http.Request, Person) (any, error)

// Handler serves agents, the interface and its data.
func (h *Hub) Handler() http.Handler {
	mux := http.NewServeMux()
	if !h.options.Demo {
		for path, handle := range map[string]func(http.ResponseWriter, *http.Request) error{
			protocol.PathJoin: h.handleJoin, protocol.PathStatus: h.handleStatus, protocol.PathReport: h.handleReport, protocol.PathNext: h.handleNext, protocol.PathAnswer: h.handleAnswer,
		} {
			mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
				if err := handle(w, r); err != nil {
					writeError(w, err)
				}
			})
		}
	}
	api := http.NewServeMux()
	add := func(pattern string, need Role, handle handler) {
		api.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			person, ok := h.who(r)
			if need != "" && !ok {
				writeError(w, refuse(http.StatusUnauthorized, "signin", "sign in first"))
				return
			}
			if person.Role.rank() < need.rank() {
				writeError(w, refuse(http.StatusForbidden, "", "you aren't allowed to do this"))
				return
			}
			result, err := handle(w, r, person)
			if err != nil {
				writeError(w, err)
				return
			}
			if result == nil {
				result = struct{}{}
			}
			writeJSON(w, http.StatusOK, result)
		})
	}
	add("GET /api/session", "", h.handleSession)
	add("POST /api/login", "", h.handleLogin)
	add("POST /api/logout", "", h.handleLogout)
	add("POST /api/welcome", "", h.handleWelcome)

	add("GET /api/state", See, h.handleState)
	add("GET /api/machines/{id}", See, h.handleMachine)
	add("GET /api/machines/{id}/list/{kind}", See, h.handleList)
	add("GET /api/events", See, h.handleEvents)
	add("GET /api/alerts", See, h.handleAlerts)
	add("GET /api/alerts/{id}", See, h.handleAlert)
	add("GET /api/rules", See, h.handleRules)

	add("POST /api/alerts/{id}/acknowledge", Acknowledge, h.handleAcknowledge)

	add("POST /api/alerts/test", Everything, h.handleTest)
	add("PUT /api/rules/{kind}", Everything, h.handleSetRule)
	add("DELETE /api/rules/{kind}", Everything, h.handleResetRule)
	add("GET /api/agents", Everything, h.handleAgents)
	add("POST /api/agents/{id}/{action}", Everything, h.handleAgentAction)
	add("POST /api/keys", Everything, h.handleNewKey)
	add("DELETE /api/keys/{id}", Everything, h.handleRevokeKey)
	add("GET /api/settings", Everything, h.handleSettings)
	add("PUT /api/settings", Everything, h.handleSaveSettings)
	add("POST /api/people", Everything, h.handleAddPerson)
	add("POST /api/people/{id}/link", Everything, h.handlePersonLink)
	add("DELETE /api/people/{id}", Everything, h.handleRemovePerson)
	api.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, refuse(http.StatusNotFound, "", "this doesn't exist"))
	})
	// Browsers say where a request comes from, so other sites can't act with
	// a signed-in person's cookie.
	mux.Handle("/api/", noStore(http.NewCrossOriginProtection().Handler(api)))
	mux.Handle("/", h.pages())
	return secure(mux)
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Cross-Origin-Opener-Policy", "same-origin")
		header.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func (h *Hub) pages() http.Handler {
	if h.options.Web == nil {
		return http.NotFoundHandler()
	}
	files := http.FileServerFS(h.options.Web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, h.options.Web, "hub.html")
			return
		}
		// The desktop app's own page is built into the same folder.
		name := strings.TrimPrefix(r.URL.Path, "/")
		if info, err := fs.Stat(h.options.Web, name); err != nil || info.IsDir() || strings.HasSuffix(name, ".html") {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

func (h *Hub) handleSession(_ http.ResponseWriter, r *http.Request, person Person) (any, error) {
	view := map[string]any{"signedIn": person.Role != "", "name": person.Name, "role": person.Role, "address": h.Settings().Address, "demo": h.options.Demo}
	if person.Role != "" {
		view["version"] = h.options.Version
	}
	return view, nil
}

// Summary is what the list of machines shows.
type Summary struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	OS       string            `json:"os"`
	App      string            `json:"app"`
	Address  string            `json:"address"`
	Online   bool              `json:"online"`
	Seen     int64             `json:"seen"`
	Uptime   *int64            `json:"uptime"`
	CPU      *float64          `json:"cpu"`
	Memory   *float64          `json:"memory"` // percent
	Disk     *float64          `json:"disk"`   // fullest drive, percent
	Volume   string            `json:"volume"`
	Down     *float64          `json:"down"`
	Up       *float64          `json:"up"`
	Busiest  string            `json:"busiest"`
	Shares   protocol.Shares   `json:"shares"`
	Decided  int64             `json:"decided"`
	By       string            `json:"by"`
	Alerts   int               `json:"alerts"` // active
	Open     int               `json:"open"`
	Severity domain.Severity   `json:"severity"`
	Note     string            `json:"note"`
	Changed  map[string]bool   `json:"changed"` // rules with own limits
	Info     *protocol.Info    `json:"info,omitempty"`
	Last     *protocol.Reading `json:"last,omitempty"`
}

// summary needs h.mu.
func (h *Hub) summary(l *live, active []alerts.Alert, now time.Time) Summary {
	s := Summary{ID: l.ID, Name: l.Name, OS: l.OS, App: l.App, Address: l.Address, Online: now.Sub(l.received) < onlineFor, Seen: l.Seen, Shares: l.Shares, Decided: l.Decided, By: l.DecidedBy, Changed: map[string]bool{}}
	for name := range l.Rules {
		s.Changed[name] = true
	}
	if s.Online {
		s.Uptime = l.Info.Uptime
		if l.last != nil {
			s.CPU, s.Down, s.Up = l.last.CPU, l.last.Down, l.last.Up
			if l.last.Memory != nil && l.last.Total != nil && *l.last.Total > 0 {
				s.Memory = domain.Ptr(100 * *l.last.Memory / *l.last.Total)
			}
			top := 0.0
			for _, app := range l.last.Apps {
				if app.CPU != nil && *app.CPU > top && app.Name != "Other" {
					top, s.Busiest = *app.CPU, app.Name
				}
			}
		}
		for _, v := range l.Info.Volumes {
			if percent := v.Usage.Percent(); v.Usage.Total > 0 && !v.ReadOnly && (s.Disk == nil || percent > *s.Disk) {
				s.Disk, s.Volume = &percent, v.Name
			}
		}
	}
	worst := -1
	for _, a := range active {
		if a.Machine != l.ID {
			continue
		}
		s.Alerts++
		score := 0
		if a.State == alerts.Open {
			s.Open++
			score += 10
		}
		if a.Severity == domain.Critical {
			score++
		}
		if score > worst {
			worst, s.Severity, s.Note = score, a.Severity, a.Title
			if a.State == alerts.Acknowledged {
				s.Note += ", acknowledged"
			}
		}
	}
	return s
}

func (h *Hub) activeAlerts() []alerts.Alert {
	return slices.DeleteFunc(h.alerts.List(), func(a alerts.Alert) bool { return a.State == alerts.Resolved })
}

// Waiting is a request that a person has to answer.
type Waiting struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	OS      string          `json:"os"`
	Arch    string          `json:"arch"`
	App     string          `json:"app"`
	Address string          `json:"address"`
	Key     string          `json:"key"`
	Code    string          `json:"code"`
	Asked   int64           `json:"asked"`
	Shares  protocol.Shares `json:"shares"`
}

func (h *Hub) handleState(_ http.ResponseWriter, r *http.Request, person Person) (any, error) {
	after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
	active, now := h.activeAlerts(), time.Now()
	h.mu.RLock()
	defer h.mu.RUnlock()
	machines, waiting, notices := []Summary{}, []Waiting{}, []Notice{}
	for _, l := range h.machines {
		switch l.State {
		case protocol.Accepted:
			machines = append(machines, h.summary(l, active, now))
		case protocol.Waiting:
			if person.Role == Everything && !h.expired(l, now) {
				waiting = append(waiting, Waiting{l.ID, l.Name, l.OS, l.Arch, l.App, l.Address, l.KeyName, l.Code, l.Asked, l.Shares})
			}
		}
	}
	slices.SortFunc(machines, func(a, b Summary) int {
		return strings.Compare(strings.ToLower(a.Name)+a.ID, strings.ToLower(b.Name)+b.ID)
	})
	slices.SortFunc(waiting, func(a, b Waiting) int { return int(a.Asked - b.Asked) })
	for _, n := range h.notices {
		if n.ID > after && (n.Kind != "request" || person.Role == Everything) {
			notices = append(notices, n)
		}
	}
	return map[string]any{"time": now.UnixMilli(), "machines": machines, "requests": waiting, "notices": notices, "notice": h.noticeID, "started": h.started.UnixMilli()}, nil
}

// accepted returns a machine that people may look at.
func (h *Hub) accepted(id string) (*live, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if l := h.machines[id]; l != nil && l.State == protocol.Accepted {
		return l, nil
	}
	return nil, refuse(http.StatusNotFound, "", "this machine isn't on the hub")
}

func (h *Hub) handleMachine(_ http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	l, err := h.accepted(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	s, ok := spans[r.URL.Query().Get("range")]
	if !ok {
		s = spans["1h"]
	}
	now := time.Now()
	history, err := readHistory(r.Context(), h.db, l.ID, s, r.URL.Query().Get("app"), now)
	if err != nil {
		return nil, err
	}
	active := h.activeAlerts()
	h.mu.RLock()
	defer h.mu.RUnlock()
	view := h.summary(l, active, now)
	info := l.Info
	view.Info, view.Last = &info, l.last
	return map[string]any{"machine": view, "history": history, "alerts": slices.DeleteFunc(active, func(a alerts.Alert) bool { return a.Machine != l.ID })}, nil
}

func (h *Hub) handleList(_ http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	return h.Ask(r.Context(), r.PathValue("id"), r.PathValue("kind"))
}

// EventRow is an event with the machine it came from.
type EventRow struct {
	domain.Event
	Row     int64  `json:"row"`
	Machine string `json:"machine"`
}

func (h *Hub) handleEvents(_ http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	q := r.URL.Query()
	query, args := "SELECT e.id, e.machine, e.data FROM events e JOIN machines m ON m.id = e.machine WHERE m.state = 'accepted'", []any{}
	if id := q.Get("machine"); id != "" {
		query, args = query+" AND e.machine = ?", append(args, id)
	}
	switch q.Get("severity") {
	case "warning":
		query += " AND e.severity IN ('warning', 'critical')"
	case "critical":
		query += " AND e.severity = 'critical'"
	}
	if text := q.Get("q"); text != "" {
		query, args = query+" AND instr(lower(e.data), lower(?)) > 0", append(args, short(text))
	}
	if before, err := strconv.ParseInt(q.Get("before"), 10, 64); err == nil {
		query, args = query+" AND e.time < ?", append(args, before)
	}
	rows, err := h.db.QueryContext(r.Context(), query+" ORDER BY e.time DESC, e.id DESC LIMIT 501", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []EventRow{}
	for rows.Next() {
		var row EventRow
		var data string
		if err := rows.Scan(&row.Row, &row.Machine, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &row.Event); err != nil {
			return nil, err
		}
		list = append(list, row)
	}
	more := len(list) > 500
	return map[string]any{"events": list[:min(len(list), 500)], "more": more}, rows.Err()
}

// AlertRow is an alert with its machine's name.
type AlertRow struct {
	alerts.Alert
	MachineName string `json:"machineName"`
}

func (h *Hub) alertRows() []AlertRow {
	list := h.alerts.List()
	h.mu.RLock()
	defer h.mu.RUnlock()
	rows := make([]AlertRow, 0, len(list))
	for _, a := range list {
		name := "a removed machine"
		if l := h.machines[a.Machine]; l != nil {
			name = l.Name
		} else if a.Machine == "" {
			name = "this hub"
		}
		rows = append(rows, AlertRow{a, name})
	}
	return rows
}

func (h *Hub) handleAlerts(http.ResponseWriter, *http.Request, Person) (any, error) {
	return h.alertRows(), nil
}

// handleAlert returns one alert with the reading around it.
func (h *Hub) handleAlert(_ http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	id, _ := strconv.ParseUint(r.PathValue("id"), 10, 64)
	var found *AlertRow
	week, times := time.Now().Add(-7*24*time.Hour).UnixMilli(), 0
	rows := h.alertRows()
	for i := range rows {
		if rows[i].ID == id {
			found = &rows[i]
		}
	}
	if found == nil {
		return nil, refuse(http.StatusNotFound, "", "this alert doesn't exist any more")
	}
	for _, a := range rows {
		if a.Machine == found.Machine && a.Kind == found.Kind && a.Target == found.Target && a.Started >= week {
			times++
		}
	}
	end := time.Now()
	if found.Resolved > 0 {
		end = time.UnixMilli(found.Resolved)
	}
	started := time.UnixMilli(found.Started)
	level, step := levelDetail, detailStep
	switch lasted := end.Sub(started); {
	case lasted < time.Hour && time.Since(started) < rawLasts-10*time.Minute:
		level, step = levelRaw, protocol.ReportEvery
	case lasted > 3*24*time.Hour || time.Since(started) > 7*24*time.Hour:
		level, step = levelLong, longStep
	}
	margin := max(end.Sub(started)/4, 6*step)
	points := [][2]*float64{}
	if found.Machine != "" && (found.Kind == "high_cpu" || found.Kind == "high_mem") {
		list, err := readSamples(r.Context(), h.db, found.Machine, level, started.Add(-margin).UnixMilli(), end.Add(margin).UnixMilli())
		if err != nil {
			return nil, err
		}
		for _, p := range list {
			value := p.CPU
			if found.Kind == "high_mem" {
				value = nil
				if p.Memory != nil && p.Total != nil && *p.Total > 0 {
					value = domain.Ptr(100 * *p.Memory / *p.Total)
				}
			}
			points = append(points, [2]*float64{domain.Ptr(float64(p.Time)), value})
		}
	}
	return map[string]any{"alert": found, "week": times, "points": points, "rule": h.rules(found.Machine)[found.Kind]}, nil
}

func (h *Hub) handleAcknowledge(w http.ResponseWriter, r *http.Request, person Person) (any, error) {
	id, _ := strconv.ParseUint(r.PathValue("id"), 10, 64)
	var given struct {
		Note    string
		Minutes int
	}
	if err := decode(w, r, 8<<10, &given); err != nil {
		return nil, err
	}
	again := time.Duration(min(max(given.Minutes, 0), 7*24*60)) * time.Minute
	alert, err := h.alerts.Acknowledge(id, person.Name, short(given.Note), again, time.Now())
	if err != nil {
		return nil, refuse(http.StatusConflict, "", err.Error())
	}
	_ = h.alerts.Save()
	return alert, nil
}

func (h *Hub) handleTest(w http.ResponseWriter, r *http.Request, person Person) (any, error) {
	var given struct{ Machine string }
	if err := decode(w, r, 1<<10, &given); err != nil {
		return nil, err
	}
	if given.Machine != "" {
		if _, err := h.accepted(given.Machine); err != nil {
			return nil, err
		}
	}
	return h.alerts.Test(given.Machine, person.Name, time.Now()), nil
}

func (h *Hub) handleRules(_ http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	s := h.Settings()
	view := map[string]any{"rules": s.Rules, "own": map[string]config.Rule{}, "reminderMinutes": s.ReminderMinutes, "settleSeconds": s.SettleSeconds}
	if id := r.URL.Query().Get("machine"); id != "" {
		l, err := h.accepted(id)
		if err != nil {
			return nil, err
		}
		h.mu.RLock()
		defer h.mu.RUnlock()
		if l.Rules != nil {
			own := map[string]config.Rule{}
			for name, rule := range l.Rules {
				own[name] = rule
			}
			view["own"] = own
		}
	}
	return view, nil
}

// setRules replaces a machine's own rules.
func (h *Hub) setRules(ctx context.Context, id string, change func(map[string]config.Rule)) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	l := h.machines[id]
	if l == nil || l.State != protocol.Accepted {
		return refuse(http.StatusNotFound, "", "this machine isn't on the hub")
	}
	next := map[string]config.Rule{}
	for name, rule := range l.Rules {
		next[name] = rule
	}
	change(next)
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if _, err := h.db.ExecContext(ctx, "UPDATE machines SET rules = ? WHERE id = ?", string(data), id); err != nil {
		return err
	}
	l.Rules = next
	return nil
}

func (h *Hub) handleSetRule(w http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	var rule config.Rule
	if err := decode(w, r, 4<<10, &rule); err != nil {
		return nil, err
	}
	kind, defaults := r.PathValue("kind"), defaultRules()
	if _, ok := defaults[kind]; !ok {
		return nil, refuse(http.StatusNotFound, "", "this rule doesn't exist")
	}
	rule = config.CheckRules(map[string]config.Rule{kind: rule}, map[string]config.Rule{kind: defaults[kind]})[kind]
	id := r.URL.Query().Get("machine")
	var err error
	if id != "" {
		err = h.setRules(r.Context(), id, func(rules map[string]config.Rule) { rules[kind] = rule })
	} else {
		err = h.Update(func(s *Settings) error {
			next := map[string]config.Rule{}
			for name, old := range s.Rules {
				next[name] = old
			}
			next[kind] = rule
			s.Rules = next
			return nil
		})
	}
	h.applyRules()
	return rule, err
}

func (h *Hub) handleResetRule(_ http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	err := h.setRules(r.Context(), r.URL.Query().Get("machine"), func(rules map[string]config.Rule) { delete(rules, r.PathValue("kind")) })
	h.applyRules()
	return nil, err
}

// applyRules ends alerts whose rule was turned off.
func (h *Hub) applyRules() {
	h.mu.RLock()
	ids := make([]string, 0, len(h.machines))
	for id := range h.machines {
		ids = append(ids, id)
	}
	h.mu.RUnlock()
	for _, id := range ids {
		for kind, rule := range h.rules(id) {
			if !rule.Enabled {
				h.alerts.Disable(id, kind, time.Now())
			}
		}
	}
}

// Agent is a machine that was accepted, rejected or removed.
type Agent struct {
	Summary
	State string `json:"state"`
	Key   string `json:"key"`
	Newer bool   `json:"newer"` // the hub has a newer version
}

type KeyView struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Hint    string `json:"hint"`
	Uses    int    `json:"uses"`
	Used    int    `json:"used"`
	Until   int64  `json:"until"`
	Ask     bool   `json:"ask"`
	Created int64  `json:"created"`
	By      string `json:"by"`
}

func (h *Hub) handleAgents(_ http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	rows, err := h.db.QueryContext(r.Context(), "SELECT id, name, hint, uses, used, until, ask, created, created_by FROM keys WHERE revoked = 0 AND until > ? ORDER BY created DESC", time.Now().UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := []KeyView{}
	for rows.Next() {
		var k KeyView
		if err := rows.Scan(&k.ID, &k.Name, &k.Hint, &k.Uses, &k.Used, &k.Until, &k.Ask, &k.Created, &k.By); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	now := time.Now()
	h.mu.RLock()
	defer h.mu.RUnlock()
	list := []Agent{}
	for _, l := range h.machines {
		if l.State != protocol.Waiting {
			list = append(list, Agent{h.summary(l, nil, now), l.State, l.KeyName, older(l.App, h.options.Version)})
		}
	}
	slices.SortFunc(list, func(a, b Agent) int {
		return strings.Compare(strings.ToLower(a.Name)+a.ID, strings.ToLower(b.Name)+b.ID)
	})
	return map[string]any{"agents": list, "keys": keys}, nil
}

// older compares versions such as 1.9.0 and 2.0.0. Unknown versions are never
// called old.
func older(a, b string) bool {
	parse := func(v string) (parts [3]int, ok bool) {
		v, _, _ = strings.Cut(strings.TrimPrefix(v, "v"), "-")
		n, err := fmt.Sscanf(v, "%d.%d.%d", &parts[0], &parts[1], &parts[2])
		return parts, err == nil && n == 3
	}
	x, ok1 := parse(a)
	y, ok2 := parse(b)
	return ok1 && ok2 && slices.Compare(x[:], y[:]) < 0
}

func (h *Hub) handleAgentAction(w http.ResponseWriter, r *http.Request, person Person) (any, error) {
	id := r.PathValue("id")
	switch r.PathValue("action") {
	case "accept":
		return nil, h.Decide(r.Context(), id, true, person.Name)
	case "reject":
		return nil, h.Decide(r.Context(), id, false, person.Name)
	case "unblock":
		return nil, h.Unblock(r.Context(), id)
	case "remove":
		var given struct{ History bool }
		if err := decode(w, r, 1<<10, &given); err != nil {
			return nil, err
		}
		return nil, h.Remove(r.Context(), id, given.History)
	}
	return nil, refuse(http.StatusNotFound, "", "this doesn't exist")
}

func (h *Hub) handleNewKey(w http.ResponseWriter, r *http.Request, person Person) (any, error) {
	var given NewKey
	if err := decode(w, r, 4<<10, &given); err != nil {
		return nil, err
	}
	key, err := h.CreateKey(r.Context(), given, person.Name)
	return map[string]string{"key": key}, err
}

func (h *Hub) handleRevokeKey(_ http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	_, err := h.db.ExecContext(r.Context(), "UPDATE keys SET revoked = 1 WHERE id = ?", r.PathValue("id"))
	return nil, err
}

func (h *Hub) handleSettings(_ http.ResponseWriter, r *http.Request, person Person) (any, error) {
	people, err := h.people(r.Context())
	if err != nil {
		return nil, err
	}
	sum := h.ca.fingerprint()
	return map[string]any{"settings": h.Settings(), "people": people, "me": person.ID, "fingerprint": protocol.FormatFingerprint(sum[:])}, nil
}

func (h *Hub) handleSaveSettings(w http.ResponseWriter, r *http.Request, _ Person) (any, error) {
	next := h.Settings()
	// Decoding into the current settings keeps what wasn't sent.
	rules := next.Rules
	next.Rules = nil
	if err := decode(w, r, 16<<10, &next); err != nil {
		return nil, err
	}
	next.Rules = rules
	next.Address = strings.ToLower(strings.TrimSpace(next.Address))
	if err := protocol.CheckAddress(next.Address); err != nil {
		return nil, refuse(http.StatusBadRequest, "", err.Error())
	}
	err := h.Update(func(s *Settings) error {
		next.Rules = s.Rules
		*s = next
		return nil
	})
	return h.Settings(), err
}

// Machines lists accepted machines.
func (h *Hub) Machines() []Summary {
	view, _ := h.handleState(nil, &http.Request{URL: &url.URL{}}, Person{Role: Everything})
	return view.(map[string]any)["machines"].([]Summary)
}

// Waiting lists requests that need an answer.
func (h *Hub) Waiting() []Waiting {
	view, _ := h.handleState(nil, &http.Request{URL: &url.URL{}}, Person{Role: Everything})
	return view.(map[string]any)["requests"].([]Waiting)
}
