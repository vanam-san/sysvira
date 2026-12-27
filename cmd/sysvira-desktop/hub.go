package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/vanam-san/sysvira/internal/engine"
	"github.com/vanam-san/sysvira/internal/hub"
	"github.com/vanam-san/sysvira/internal/hublink"
	"github.com/vanam-san/sysvira/internal/setup"
)

// HubLink is the hub this app shows, and the one found on this computer.
type HubLink struct {
	Address     string      `json:"address"`
	Fingerprint string      `json:"fingerprint"`
	Found       setup.Found `json:"found"`
}

func (s *Service) openLink(options engine.Options) {
	path := ""
	if options.DataDir != "" {
		path = filepath.Join(options.DataDir, "hub.json")
	}
	var transport hublink.Transport
	if s.demo {
		transport = (&sampleHubs{dir: filepath.Join(options.DataDir, "hub")}).transport
	}
	s.link = hublink.Open(path, transport)
}

func (s *Service) HubLink() HubLink {
	conn := s.link.Connection()
	view := HubLink{Address: conn.Address, Fingerprint: conn.Fingerprint}
	if s.demo {
		view.Found = setup.Found{Address: sampleHub, Connect: sampleHub, Fingerprint: samplePrint}
	} else if found, ok := setup.FindHub(); ok {
		view.Found = found
	}
	return view
}

// LookAtHub asks a hub for its fingerprint, which a person then compares.
func (s *Service) LookAtHub(ctx context.Context, address string) (hublink.Connection, error) {
	if s.demo {
		address, err := hublink.Address(address)
		return hublink.Connection{Address: address, Fingerprint: samplePrint}, err
	}
	return hublink.Look(ctx, address)
}

func (s *Service) TrustHub(address, fingerprint string) error {
	return s.link.Trust(hublink.Connection{Address: address, Fingerprint: fingerprint})
}

func (s *Service) ForgetHub(ctx context.Context) error { return s.link.Forget(ctx) }

// HubRequest passes a request on to the hub, after checking its identity. The
// window itself never contacts the network.
func (s *Service) HubRequest(ctx context.Context, method, path, body string) hublink.Answer {
	return s.link.Do(ctx, method, path, body)
}

func (s *Service) OpenHubInBrowser() error {
	address := s.link.Connection().Address
	if address == "" {
		return errors.New("no hub is connected")
	}
	if s.demo {
		return errSample
	}
	return s.app.Browser.OpenURL("https://" + address)
}

// StartWithHub reports once whether the app was opened to show the hub.
func (s *Service) StartWithHub() bool { return s.hubFirst.Swap(false) }

// showHub opens a page of the hub, such as "agents".
func (s *Service) showHub(page string) {
	s.show()
	if s.app != nil {
		s.app.Event.Emit("hub-page", page)
	}
}

// onNotification opens what a clicked notification is about.
func (s *Service) onNotification(result notifications.NotificationResult) {
	if result.Error != nil {
		return
	}
	if page, ok := result.Response.UserInfo["hub"].(string); ok && (page == "agents" || page == "alerts") {
		application.InvokeAsync(func() { s.showHub(page) })
		return
	}
	application.InvokeAsync(s.show)
}

// watchHub turns the hub's news into notifications, also while the window is
// closed. It asks only while someone is signed in.
func (s *Service) watchHub(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	var news hubNews
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		waiting := 0
		if s.link.SignedIn() {
			answer := s.link.Do(ctx, http.MethodGet, "state?after="+strconv.FormatUint(news.last, 10), "")
			if answer.Status != http.StatusOK {
				continue
			}
			list, count := news.read(answer.Body)
			waiting = count
			for _, n := range list {
				s.tellAboutHub(n)
			}
		} else {
			news = hubNews{}
		}
		if s.onHub != nil {
			application.InvokeAsync(func() { s.onHub(waiting) })
		}
	}
}

func (s *Service) tellAboutHub(n hub.Notice) {
	settings := s.engine.Settings()
	page, wanted := "alerts", settings.HubAlerts
	if n.Kind == "request" {
		page, wanted = "agents", settings.HubRequests
	}
	if !wanted || !s.canToast.Load() || s.demo {
		return
	}
	go func() {
		_ = s.notifier.SendNotification(notifications.NotificationOptions{ID: fmt.Sprintf("sysvira-hub-%s-%s", n.Kind, n.Target), Title: n.Title, Body: n.Detail, Data: map[string]any{"hub": page}})
	}()
}

// hubNews remembers what was already told.
type hubNews struct {
	last    uint64
	started int64
}

// read returns new notices and how many things wait for a person.
func (h *hubNews) read(body string) ([]hub.Notice, int) {
	var state struct {
		Started  int64
		Notice   uint64
		Notices  []hub.Notice
		Requests []struct{ ID string }
		Machines []struct{ Open int }
	}
	if json.Unmarshal([]byte(body), &state) != nil {
		return nil, 0
	}
	waiting := len(state.Requests)
	for _, m := range state.Machines {
		waiting += m.Open
	}
	// Numbers start again when the hub restarts, and old news isn't news.
	known := h.started == state.Started
	h.last, h.started = state.Notice, state.Started
	if !known {
		return nil, waiting
	}
	return state.Notices, waiting
}
