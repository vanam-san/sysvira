package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"runtime"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/vanam-san/sysvira/internal/agent"
	"github.com/vanam-san/sysvira/internal/alerts"
	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/disk"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/engine"
	"github.com/vanam-san/sysvira/internal/hublink"
	"github.com/vanam-san/sysvira/internal/inventory"
	"github.com/vanam-san/sysvira/internal/protocol"
	"github.com/vanam-san/sysvira/internal/setup"
	"github.com/vanam-san/sysvira/internal/sockets"
)

// Service is what the interface can call. Every method only reads the
// computer. The only files written are Sysvira's own settings and history, and
// exports to a place the user picks.
type Service struct {
	engine   *engine.Engine
	app      *application.App
	window   *application.WebviewWindow
	notifier *notifications.NotificationService
	canToast atomic.Bool
	quitting atomic.Bool
	demo     bool
	onTick   func(string)
	link     *hublink.Client
	hubFirst atomic.Bool
	onHub    func(waiting int)
}

func NewService(options engine.Options, demo bool) *Service {
	s := &Service{demo: demo, notifier: notifications.New()}
	options.OnEvent = s.onEvent
	s.openLink(options)
	s.engine = engine.New(options)
	return s
}

func (s *Service) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	// The app stays useful when a desktop has no notification service.
	if err := s.notifier.ServiceStartup(ctx, options); err == nil {
		s.canToast.Store(true)
		s.notifier.OnNotificationResponse(s.onNotification)
	}
	s.engine.Start(ctx)
	go s.updateTray(ctx)
	go s.watchHub(ctx)
	return nil
}

func (s *Service) ServiceShutdown() error {
	s.finish(s.link.SignOut)
	if s.canToast.Load() {
		return s.notifier.ServiceShutdown()
	}
	return nil
}

// finish saves before signing out, because a slow hub can take seconds to
// answer and a copy of the app opened meanwhile reads the saved files.
func (s *Service) finish(signOut func(context.Context)) {
	s.engine.CancelScan()
	s.engine.Stop()
	signOut(context.Background())
}

func (s *Service) onEvent(event domain.Event, notify bool) {
	if s.app != nil {
		s.app.Event.Emit("timeline", event)
	}
	if notify && s.canToast.Load() && !s.demo && time.Since(time.UnixMilli(event.Time)) < time.Minute {
		go func() {
			_ = s.notifier.SendNotification(notifications.NotificationOptions{ID: "sysvira-" + strconv.FormatUint(event.ID, 10), Title: event.Title, Body: event.Detail})
		}()
	}
}

func (s *Service) show() {
	if s.window != nil {
		s.window.Show()
		s.window.UnMinimise()
		s.window.Focus()
	}
}

// AppInfo describes this build.
type AppInfo struct {
	Version       string `json:"version"`
	System        string `json:"system"`
	Demo          bool   `json:"demo"`
	Home          string `json:"home"`
	Notifications bool   `json:"notifications"`
}

func (s *Service) Info() AppInfo {
	shown := version
	if s.demo {
		shown = "2.0.0" // matches the sample machines
	}
	return AppInfo{Version: shown, System: runtime.GOOS, Demo: s.demo, Home: engine.HomeFolder(), Notifications: s.canToast.Load()}
}

func (s *Service) Overview(minutes int) engine.Overview {
	return s.engine.Overview(minutes)
}
func (s *Service) Processes() engine.ProcessList { return s.engine.Processes() }
func (s *Service) Inspect(ctx context.Context, pid int32, started int64) engine.ProcessDetail {
	return s.engine.Inspect(ctx, pid, started)
}
func (s *Service) CommandLine(ctx context.Context, pid int32, started int64) engine.CommandLine {
	return s.engine.CommandLine(ctx, pid, started)
}
func (s *Service) WhoUses(ctx context.Context, path string) engine.FileUsers {
	return s.engine.WhoUses(ctx, path)
}
func (s *Service) Sockets() sockets.List               { return s.engine.Sockets() }
func (s *Service) ClosedConnections() []sockets.Closed { return s.engine.ClosedConnections() }
func (s *Service) ResolveHosts(ctx context.Context, addresses []string) map[string]string {
	return s.engine.ResolveHosts(ctx, addresses)
}
func (s *Service) Inventory(ctx context.Context) inventory.Inventory { return s.engine.Inventory(ctx) }
func (s *Service) Health(ctx context.Context) engine.HealthView      { return s.engine.Health(ctx) }
func (s *Service) Timeline() engine.Timeline                         { return s.engine.Timeline() }
func (s *Service) ClearEvents()                                      { s.engine.ClearEvents() }

func (s *Service) Alerts() []alerts.Alert { return s.engine.Alerts() }
func (s *Service) Acknowledge(id uint64, note string, againMinutes int) (alerts.Alert, error) {
	return s.engine.Acknowledge(id, note, time.Duration(againMinutes)*time.Minute)
}
func (s *Service) TestAlert() alerts.Alert { return s.engine.TestAlert() }

// HubConnection shows what the agent service on this computer says.
type HubConnection struct {
	SetUp   bool         `json:"setUp"`
	Running bool         `json:"running"`
	Status  agent.Status `json:"status"`
	Problem string       `json:"problem"`
}

func (s *Service) Hub() HubConnection {
	now := time.Now()
	if s.demo {
		return HubConnection{SetUp: true, Running: true, Status: agent.Status{State: "connected", Hub: "hub.example.lan:8443", Name: "workstation", Shares: protocol.Shares{Events: true, Services: true}, Accepted: now.Add(-20 * 24 * time.Hour).UnixMilli(), LastSent: now.Add(-4 * time.Second).UnixMilli(), Updated: now.UnixMilli()}}
	}
	status, err := agent.ReadStatus(setup.Default().Status)
	if errors.Is(err, agent.ErrNotSetUp) {
		return HubConnection{}
	}
	if err != nil {
		return HubConnection{SetUp: true, Problem: err.Error()}
	}
	return HubConnection{SetUp: true, Running: status.Running(now), Status: status}
}

// ShareWithHub and LeaveHub ask the system for an administrator, because this
// window has no right to change the service.
func (s *Service) ShareWithHub(ctx context.Context, shares protocol.Shares) error {
	if s.demo {
		return errSample
	}
	return setup.Elevate(ctx, "agent", "share", shares.List())
}

func (s *Service) LeaveHub(ctx context.Context) error {
	if s.demo {
		return errSample
	}
	return setup.Elevate(ctx, "agent", "disconnect")
}

var errSample = errors.New("this is sample data, so nothing can be changed")

func (s *Service) Settings() config.Settings { return s.engine.Settings() }
func (s *Service) SaveSettings(settings config.Settings) (config.Settings, error) {
	return s.engine.UpdateSettings(settings)
}

func (s *Service) StartScan(path string, crossFilesystems bool) error {
	return s.engine.StartScan(path, crossFilesystems)
}
func (s *Service) CancelScan()                                  { s.engine.CancelScan() }
func (s *Service) Scan() engine.ScanView                        { return s.engine.Scan() }
func (s *Service) ListFolder(path string) (disk.Listing, error) { return s.engine.ListFolder(path) }
func (s *Service) SearchScan(text string) ([]disk.Entry, error) { return s.engine.SearchScan(text) }
func (s *Service) Findings() (disk.Findings, error)             { return s.engine.Findings() }
func (s *Service) StartDuplicates() error                       { return s.engine.StartDuplicates() }
func (s *Service) CancelDuplicates()                            { s.engine.CancelDuplicates() }
func (s *Service) Duplicates() engine.DuplicatesView            { return s.engine.Duplicates() }
func (s *Service) SavedScans() []disk.Summary                   { return s.engine.SavedScans() }
func (s *Service) CompareScans(a, b string) ([]disk.Change, error) {
	return s.engine.CompareScans(a, b)
}

// ChooseFolder opens the system folder picker. An empty result means cancelled.
func (s *Service) ChooseFolder() (string, error) {
	return s.app.Dialog.OpenFile().SetTitle("Choose a folder").CanChooseDirectories(true).CanChooseFiles(false).AttachToWindow(s.window).PromptForSingleSelection()
}

func (s *Service) ChooseFile() (string, error) {
	return s.app.Dialog.OpenFile().SetTitle("Choose a file").CanChooseFiles(true).AttachToWindow(s.window).PromptForSingleSelection()
}

// Export writes "report-html", "report-json", "scan" or "events" to a file the
// user picks. It returns the chosen path, or nothing when cancelled.
func (s *Service) Export(ctx context.Context, kind string) (string, error) {
	var data []byte
	var err error
	name := "sysvira-" + kind + "-" + time.Now().Format("2006-01-02") + ".json"
	switch kind {
	case "report-html":
		name = "sysvira-report-" + time.Now().Format("2006-01-02") + ".html"
		data, err = s.engine.Report(ctx, version).HTML()
	case "report-json":
		name = "sysvira-report-" + time.Now().Format("2006-01-02") + ".json"
		data, err = s.engine.Report(ctx, version).JSON()
	case "scan":
		var export engine.ScanExport
		if export, err = s.engine.ExportScan(); err == nil {
			data, err = json.MarshalIndent(export, "", "  ")
		}
	case "events":
		data, err = json.MarshalIndent(s.engine.Timeline().Events, "", "  ")
	default:
		err = errors.New("unknown export")
	}
	if err != nil {
		return "", err
	}
	path, err := s.app.Dialog.SaveFile().SetFilename(name).AttachToWindow(s.window).PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	return filepath.Base(path), config.WriteFile(path, data)
}

// SetCompact switches between the full window and a small one that stays on top.
func (s *Service) SetCompact(on bool) {
	if s.window == nil {
		return
	}
	if on {
		s.window.SetMinSize(compactWidth, compactHeight)
		s.window.SetSize(compactWidth, compactHeight)
	} else {
		s.window.SetSize(width, height)
		s.window.SetMinSize(minWidth, minHeight)
	}
	s.window.SetAlwaysOnTop(on)
}
