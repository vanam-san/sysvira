package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/vanam-san/sysvira/internal/hub"
	"github.com/vanam-san/sysvira/internal/hublink"
	"github.com/vanam-san/sysvira/internal/protocol"
)

// The sample hub lives in this process and never uses the network. A few other
// addresses show what sign-in and problems look like.
const (
	sampleHub   = "hub.example.lan:8443"
	samplePrint = "A1:24:24:1A:DA:98:DD:5E:A9:42:E3:5D:C5:2C:C5:C4:2C:D3:7A:9C:B2:5B:DC:CB:9B:24:7C:80:86:7D:09:05"
)

type sampleHubs struct {
	dir string

	once    sync.Once
	handler http.Handler
	err     error
}

func (s *sampleHubs) open() {
	h, err := hub.Open(hub.Options{Dir: s.dir, Version: "2.0.0", Demo: true})
	if err == nil {
		// The sample ends with the app, and its folder is temporary.
		err = h.StartDemo(context.Background())
	}
	if s.err = err; err == nil {
		s.handler = h.Handler()
	}
}

type tripper func(*http.Request) (*http.Response, error)

func (f tripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func (s *sampleHubs) transport(conn hublink.Connection) (http.RoundTripper, error) {
	name, _, _ := strings.Cut(conn.Address, ".")
	var signedIn atomic.Bool
	var asked atomic.Int32
	return tripper(func(r *http.Request) (*http.Response, error) {
		answer := httptest.NewRecorder()
		switch {
		case name == "offline":
			return nil, errors.New("nothing answers")
		case name == "fading" && r.URL.Path == "/api/state" && asked.Add(1) > 2:
			return nil, errors.New("stopped answering")
		case name == "changed":
			return nil, protocol.ErrIdentity
		case name == "signin" && r.URL.Path == "/api/login":
			signedIn.Store(true)
			_, _ = io.WriteString(answer, "{}")
			return answer.Result(), nil
		case name == "signin" && r.URL.Path == "/api/session" && !signedIn.Load():
			_, _ = io.WriteString(answer, `{"signedIn":false,"name":"","role":"","address":"`+sampleHub+`","demo":false}`)
			return answer.Result(), nil
		case (name == "newer" || name == "next") && r.URL.Path == "/api/session":
			version := map[string]string{"newer": "2.9.0", "next": "3.0.0"}[name]
			_, _ = io.WriteString(answer, `{"signedIn":true,"name":"admin","role":"everything","address":"`+sampleHub+`","demo":true,"version":"`+version+`"}`)
			return answer.Result(), nil
		}
		s.once.Do(s.open)
		if s.err != nil {
			return nil, s.err
		}
		if r.Body == nil {
			r.Body = http.NoBody
		}
		s.handler.ServeHTTP(answer, r)
		return answer.Result(), nil
	}), nil
}
