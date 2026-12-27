// Command sysvira-desktop is the Sysvira desktop app.
package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/vanam-san/sysvira/frontend"
	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/engine"
)

var version = "dev"

//go:embed icon.png
var icon []byte

const (
	width, height               = 1240, 820
	minWidth, minHeight         = 900, 600
	compactWidth, compactHeight = 340, 440
)

func main() {
	demo := flag.Bool("demo", false, "show sample data instead of this computer's data")
	hubFirst := flag.Bool("hub", false, "show the hub first")
	configPath := flag.String("config", "", "override the settings file")
	flag.Parse()
	if err := run(*demo, *hubFirst, *configPath); err != nil {
		log.Fatal("sysvira-desktop: ", err)
	}
}

func run(demo, hubFirst bool, configPath string) error {
	settings, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sysvira-desktop: using default settings:", err)
	}
	dataDir, _ := config.Dir()
	options := engine.Options{Settings: settings, DataDir: dataDir}
	if demo {
		// Sample data never mixes with the real timeline, scans or settings.
		options.Settings = config.Defaults()
		options.DataDir, err = os.MkdirTemp("", "sysvira-demo-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(options.DataDir)
		options.Collector = engine.NewDemo()
	}
	assets, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		return err
	}
	service := NewService(options, demo)
	service.hubFirst.Store(hubFirst || options.Settings.HubFirst)

	id := "io.github.vanam_san.sysvira"
	app := application.New(application.Options{
		Name:        "Sysvira",
		Description: "Local, read-only system monitor",
		Icon:        icon,
		LogLevel:    slog.LevelWarn,
		Services:    []application.Service{application.NewService(service)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: id + map[bool]string{true: ".demo"}[demo],
			OnSecondInstanceLaunch: func(second application.SecondInstanceData) {
				if slices.Contains(second.Args, "--hub") {
					service.showHub("machines")
					return
				}
				service.show()
			},
		},
		Linux:   application.LinuxOptions{ApplicationID: id},
		Windows: application.WindowsOptions{WebviewUserDataPath: webviewDir(options.DataDir)},
	})
	service.app = app
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "main", Title: "Sysvira", Width: width, Height: height, MinWidth: minWidth, MinHeight: minHeight, URL: "/",
		BackgroundColour: application.NewRGB(17, 22, 24),
		Linux:            application.LinuxWindow{Icon: icon},
	})
	service.window = window
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if service.engine.Settings().CloseToTray && !service.quitting.Load() {
			event.Cancel()
			window.Hide()
		}
	})
	addTray(app, service)
	return app.Run()
}

// webviewDir keeps browser data next to the settings instead of in a second folder.
func webviewDir(dataDir string) string {
	if dataDir == "" {
		return ""
	}
	return filepath.Join(dataDir, "webview")
}

func addTray(app *application.App, service *Service) {
	tray := app.SystemTray.New()
	tray.SetIcon(icon)
	tray.SetTooltip("Sysvira")
	menu := app.NewMenu()
	menu.Add("Open Sysvira").OnClick(func(*application.Context) { service.show() })
	hub := menu.Add("Open the hub").OnClick(func(*application.Context) { service.showHub("machines") })
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { service.quitting.Store(true); app.Quit() })
	tray.SetMenu(menu)
	tray.OnClick(service.show)
	shown := 0
	service.onHub = func(waiting int) {
		if waiting == shown {
			return
		}
		shown = waiting
		label := "Open the hub"
		if waiting > 0 {
			label = fmt.Sprintf("Open the hub (%d)", waiting)
		}
		hub.SetLabel(label)
		menu.Update()
	}
	service.onTick = func(text string) { tray.SetTooltip(text) }
}

// updateTray keeps the tray tooltip current until the app closes.
func (s *Service) updateTray(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		view := s.engine.Overview(1)
		if s.onTick == nil || view.CPU == nil || view.Memory == nil {
			continue
		}
		text := fmt.Sprintf("Sysvira: CPU %.0f%%, memory %.0f%%", *view.CPU, view.Memory.Percent())
		application.InvokeAsync(func() { s.onTick(text) })
	}
}
