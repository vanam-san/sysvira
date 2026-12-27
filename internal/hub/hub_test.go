package hub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vanam-san/sysvira/internal/apps"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/protocol"
)

func open(t *testing.T, demo bool) *Hub {
	t.Helper()
	h, err := Open(Options{Dir: t.TempDir(), Version: "2.0.0", Demo: demo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h
}

type browser struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
}

func (b *browser) do(method, path string, body any, into any) int {
	b.t.Helper()
	data, _ := json.Marshal(body)
	r := httptest.NewRequest(method, "https://hub.example"+path, bytes.NewReader(data))
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if b.cookie != nil {
		r.AddCookie(b.cookie)
	}
	w := httptest.NewRecorder()
	b.h.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		b.cookie = c
	}
	if into != nil {
		if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
			b.t.Fatalf("%s %s: %v in %q", method, path, err, w.Body)
		}
	}
	return w.Code
}

func TestSignInAndRoles(t *testing.T) {
	h := open(t, false)
	handler := h.Handler()
	if err := h.SetAdmin(t.Context(), "admin", "short"); err == nil {
		t.Fatal("a short password was accepted")
	}
	if err := h.SetAdmin(t.Context(), "admin", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	admin := &browser{t: t, h: handler}
	if code := admin.do("GET", "/api/state", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("state without signing in: %d", code)
	}
	if code := admin.do("POST", "/api/login", map[string]string{"name": "admin", "password": "wrong"}, nil); code != http.StatusForbidden {
		t.Fatalf("wrong password: %d", code)
	}
	if code := admin.do("POST", "/api/login", map[string]string{"name": "Admin", "password": "correct horse battery"}, nil); code != http.StatusOK {
		t.Fatalf("sign in: %d", code)
	}
	if c := admin.cookie; !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie = %+v", c)
	}
	var added struct{ Link string }
	if code := admin.do("POST", "/api/people", map[string]string{"name": "Robin", "role": "acknowledge"}, &added); code != http.StatusOK || !strings.Contains(added.Link, "/#welcome=") {
		t.Fatalf("add a person: %d %q", code, added.Link)
	}
	_, link, _ := strings.Cut(added.Link, "#welcome=")
	robin := &browser{t: t, h: handler}
	if code := robin.do("POST", "/api/welcome", map[string]string{"link": link, "password": "another long password"}, nil); code != http.StatusOK {
		t.Fatalf("welcome: %d", code)
	}
	if code := (&browser{t: t, h: handler}).do("POST", "/api/welcome", map[string]string{"link": link, "password": "another long password"}, nil); code != http.StatusForbidden {
		t.Fatalf("a link worked twice: %d", code)
	}
	for _, test := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/api/state", 200}, {"GET", "/api/alerts", 200}, {"GET", "/api/rules", 200}, {"POST", "/api/alerts/1/acknowledge", 409},
		{"GET", "/api/agents", 403}, {"POST", "/api/keys", 403}, {"GET", "/api/settings", 403}, {"PUT", "/api/settings", 403}, {"PUT", "/api/rules/disk", 403}, {"POST", "/api/people", 403}, {"POST", "/api/agents/x/accept", 403}, {"POST", "/api/alerts/test", 403},
	} {
		if code := robin.do(test.method, test.path, map[string]int{}, nil); code != test.want {
			t.Errorf("%s %s = %d, want %d", test.method, test.path, code, test.want)
		}
	}
	// The last person who can do everything can't be removed.
	if code := admin.do("DELETE", "/api/people/1", nil, nil); code != http.StatusConflict {
		t.Errorf("removed the only admin: %d", code)
	}
	if code := admin.do("DELETE", "/api/people/2", nil, nil); code != http.StatusOK {
		t.Errorf("remove a person: %d", code)
	}
	if code := robin.do("GET", "/api/state", nil, nil); code != http.StatusUnauthorized {
		t.Errorf("a removed person is still signed in: %d", code)
	}
	old := admin.cookie
	admin.do("POST", "/api/logout", nil, nil)
	if code := (&browser{t: t, h: handler, cookie: old}).do("GET", "/api/state", nil, nil); code != http.StatusUnauthorized {
		t.Errorf("signed out but still in: %d", code)
	}
}

func TestLoginIsLimitedAndSitesAreKeptApart(t *testing.T) {
	h := open(t, false)
	h.hashing = make(chan struct{}, 8)
	handler := h.Handler()
	for range 10 {
		h.logins.allow("name admin")
	}
	b := &browser{t: t, h: handler}
	if code := b.do("POST", "/api/login", map[string]string{"name": "admin", "password": "x"}, nil); code != http.StatusTooManyRequests {
		t.Fatalf("eleventh try: %d", code)
	}
	r := httptest.NewRequest("POST", "https://hub.example/api/logout", strings.NewReader("{}"))
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("another site's request: %d", w.Code)
	}
	// The command line's token only works on the hub's own computer.
	r = httptest.NewRequest("GET", "https://hub.example/api/state", nil)
	r.Header.Set("Authorization", "Bearer wrong")
	r.RemoteAddr = "127.0.0.1:5000"
	if _, ok := h.who(r); ok {
		t.Fatal("a wrong token worked")
	}
}

func TestLateReadingsAndGaps(t *testing.T) {
	h := open(t, false)
	now := time.Now().Truncate(5 * time.Minute).Add(4 * time.Minute)
	if _, err := h.db.Exec("INSERT INTO machines (id, name, os, arch, app, address, state, public_key, request, token, code, key_name, asked, shares) VALUES ('m','m','','','','','accepted','k','','','','',0,'{}')"); err != nil {
		t.Fatal(err)
	}
	m, err := loadMachines(h.db)
	if err != nil {
		t.Fatal(err)
	}
	h.machines["m"] = h.newLive(m[0])
	send := func(at time.Time, cpu float64, list ...apps.App) {
		t.Helper()
		if err := h.Ingest(t.Context(), "m", protocol.Report{Sent: now.UnixMilli(), Readings: []protocol.Reading{{Time: at.UnixMilli(), CPU: &cpu, Apps: list}}}, "", now); err != nil {
			t.Fatal(err)
		}
	}
	app := func(name string, cpu float64) apps.App { return apps.App{Name: name, CPU: &cpu} }
	send(now, 10, app("a", 6), app(apps.Other, 4))
	send(now.Add(-20*time.Minute), 80, app("b", 80))
	send(now.Add(-10*time.Second), 30, app("a", 20), app("b", 10))
	send(now.Add(-10*time.Second), 99) // a repeated reading changes nothing
	view, err := readHistory(t.Context(), h.db, "m", spans["24h"], "", now)
	if err != nil {
		t.Fatal(err)
	}
	last := len(view.Times) - 1
	if got := view.CPU[last]; got == nil || *got != 20 {
		t.Fatalf("average = %v", got)
	}
	if view.CPU[last-1] != nil || view.CPU[last-4] == nil || *view.CPU[last-4] != 80 {
		t.Fatalf("gap or late reading is wrong: %v", view.CPU[last-5:])
	}
	if len(view.Apps) != 3 || view.Apps[0].Name != "b" || view.Apps[2].Name != apps.Other {
		t.Fatalf("layers = %+v", view.Apps)
	}
	if a := view.Apps[1].CPU; *a[last] != 13 || *a[last-4] != 0 || a[last-1] != nil {
		t.Fatalf("app a = %v", a[last-5:])
	}
	var sum float64
	for _, layer := range view.Apps {
		sum += *layer.CPU[last]
	}
	if sum != 20 {
		t.Fatalf("apps add up to %v, not 20", sum)
	}
	if err := h.Ingest(t.Context(), "m", protocol.Report{Sent: now.UnixMilli(), Readings: []protocol.Reading{{Time: now.Add(time.Hour).UnixMilli()}}, Events: []domain.Event{{ID: 1, Time: 5, Title: "x"}, {ID: 1, Time: 5, Title: "x"}}}, "", now); err != nil {
		t.Fatal(err)
	}
	var samples, events int
	_ = h.db.QueryRow("SELECT count(*) FROM samples WHERE level = 0").Scan(&samples)
	_ = h.db.QueryRow("SELECT count(*) FROM events").Scan(&events)
	if samples != 3 || events != 1 {
		t.Fatalf("%d samples and %d events", samples, events)
	}
}

func TestUntrustedTextIsCleaned(t *testing.T) {
	h := open(t, false)
	key, err := h.CreateKey(t.Context(), NewKey{Name: "a\x1b[31mb", Uses: 1, Hours: 1}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	var name, stored string
	if err := h.db.QueryRow("SELECT name, hash FROM keys").Scan(&name, &stored); err != nil || strings.Contains(name, "\x1b") {
		t.Fatalf("name = %q, %v", name, err)
	}
	parsed, _ := protocol.ParseKey(key)
	if strings.Contains(stored, parsed.Secret) || parsed.Hub != h.ca.fingerprint() {
		t.Fatal("the key was stored or names another hub")
	}
	if got := short("x\u202ey\n" + strings.Repeat("é", 600)); strings.ContainsAny(got, "\u202e\n") || len([]rune(got)) != maxText {
		t.Fatalf("short = %q", got)
	}
}

func TestDemo(t *testing.T) {
	h := open(t, true)
	if err := h.StartDemo(t.Context()); err != nil {
		t.Fatal(err)
	}
	b := &browser{t: t, h: h.Handler()}
	var state struct {
		Machines []Summary
		Requests []Waiting
	}
	if code := b.do("GET", "/api/state", nil, &state); code != 200 || len(state.Machines) != 6 || len(state.Requests) != 1 {
		t.Fatalf("state = %d, %+v", code, state)
	}
	for _, span := range []string{"1h", "24h", "7d", "30d"} {
		var view struct {
			History History
			Alerts  []any
		}
		if code := b.do("GET", "/api/machines/web01?range="+span, nil, &view); code != 200 || len(view.History.Times) < 100 || len(view.History.Apps) != 6 || len(view.Alerts) != 1 {
			t.Fatalf("%s: %d, %d points, %d apps, %d alerts", span, code, len(view.History.Times), len(view.History.Apps), len(view.Alerts))
		}
		for i, v := range view.History.CPU {
			if v == nil {
				t.Fatalf("%s has a gap at %d of %d", span, i, len(view.History.CPU))
			}
		}
	}
	for _, kind := range []string{"processes", "connections", "containers", "services"} {
		if code := b.do("GET", "/api/machines/web01/list/"+kind, nil, nil); code != 200 {
			t.Errorf("%s: %d", kind, code)
		}
	}
	var events struct{ Events []EventRow }
	if b.do("GET", "/api/events?severity=critical", nil, &events); len(events.Events) != 1 {
		t.Errorf("critical events = %+v", events)
	}
	if code := b.do("POST", protocol.PathJoin, nil, nil); code == 200 {
		t.Error("the sample hub accepts agents")
	}
}

func TestOlder(t *testing.T) {
	for _, test := range []struct {
		a, b string
		want bool
	}{{"1.9.0", "2.0.0", true}, {"2.0.0", "2.0.0", false}, {"2.10.0", "2.9.0", false}, {"dev", "2.0.0", false}} {
		if older(test.a, test.b) != test.want {
			t.Errorf("older(%s, %s)", test.a, test.b)
		}
	}
}
