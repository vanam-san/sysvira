// Command sysvira is the terminal app and command line.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/disk"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/engine"
	"github.com/vanam-san/sysvira/internal/tui"
)

var version = "dev"

const usage = `Usage: sysvira [--config path] [command]

Commands:
  monitor, disk, sockets     open the terminal app on that screen
  disk scan [--json] PATH    measure a folder
  sockets list [--json]      list network sockets
  events [--json]            print events as they happen until Ctrl+C
  report [--json]            print a system report without personal details
  version                    print the version

  setup                      choose what this computer does, or update it
  hub                        run a hub or manage its agents (see sysvira hub)
  agent                      show or change what is sent (see sysvira agent)

Options:
`

func main() {
	logger := log.New(os.Stderr, "sysvira: ", 0)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, logger); err != nil {
		logger.Print(err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer, logger *log.Logger) error {
	flags := flag.NewFlagSet("sysvira", flag.ContinueOnError)
	configPath := flags.String("config", "", "override the user configuration file")
	flags.Usage = func() {
		fmt.Fprint(flags.Output(), usage)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	switch flags.Arg(0) {
	case "hub":
		return hubCommand(ctx, flags.Args()[1:], out)
	case "agent":
		return agentCommand(ctx, flags.Args()[1:], out)
	case "setup":
		return setupCommand(ctx, flags.Args()[1:], out)
	}
	settings, err := config.Load(*configPath)
	if err != nil {
		logger.Printf("using default settings: %v", err)
	}
	command, rest := flags.Arg(0), flags.Args()
	if len(rest) > 0 {
		rest = rest[1:]
	}
	switch command {
	case "version":
		fmt.Fprintf(out, "sysvira %s (%s, %s/%s)\n", version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
		return nil
	case "events":
		asJSON, _, err := options(rest, 0)
		if err != nil {
			return err
		}
		return streamEvents(ctx, settings, out, asJSON)
	case "report":
		asJSON, _, err := options(rest, 0)
		if err != nil {
			return err
		}
		return report(ctx, settings, out, asJSON)
	case "disk", "sockets":
		if len(rest) > 0 {
			if command == "disk" && rest[0] == "scan" {
				asJSON, paths, err := options(rest[1:], 1)
				if err != nil {
					return err
				}
				return scan(ctx, paths[0], out, asJSON)
			}
			if command == "sockets" && rest[0] == "list" {
				asJSON, _, err := options(rest[1:], 0)
				if err != nil {
					return err
				}
				return listSockets(ctx, settings, out, asJSON)
			}
		}
	}
	screens := map[string]tui.Screen{"": tui.Overview, "monitor": tui.Monitor, "disk": tui.Disk, "sockets": tui.Sockets}
	screen, ok := screens[command]
	if !ok || len(rest) > 0 {
		return fmt.Errorf("unknown command %q (see sysvira --help)", command)
	}
	if _, err := tea.NewProgram(tui.New(ctx, screen, settings)).Run(); err != nil {
		return fmt.Errorf("run terminal interface: %w", err)
	}
	return nil
}

// options accepts --json before or after the positional arguments.
func options(args []string, want int) (asJSON bool, rest []string, err error) {
	for _, arg := range args {
		if arg == "--json" || arg == "-json" {
			asJSON = true
			continue
		}
		rest = append(rest, arg)
	}
	if len(rest) != want {
		return false, nil, errors.New("unexpected arguments (see sysvira --help)")
	}
	return asJSON, rest, nil
}

func writeJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func scan(ctx context.Context, path string, out io.Writer, asJSON bool) error {
	job, err := disk.New(path, disk.Options{})
	if err != nil {
		return err
	}
	stopped := job.Run(ctx) != nil
	findings, summary := job.Findings(), job.Summary(!stopped)
	if asJSON {
		return writeJSON(out, engine.ScanExport{Summary: summary, Findings: findings})
	}
	fmt.Fprintf(out, "%s: %s in %d files and %d folders, %d skipped\n", domain.Clean(job.Root), engine.FormatBytes(summary.Bytes), summary.Files, summary.Folders, summary.Skipped)
	if stopped {
		fmt.Fprintln(out, "Stopped early, so sizes are partial.")
	}
	list, err := job.List("")
	if err != nil {
		return err
	}
	for _, entry := range list.Entries[:min(len(list.Entries), 20)] {
		fmt.Fprintf(out, "%12s  %s\n", engine.FormatBytes(entry.Size), domain.Clean(entry.Name))
	}
	return nil
}

// sample runs the engine until its first complete reading.
func sample(ctx context.Context, settings config.Settings) (*engine.Engine, context.CancelFunc, error) {
	e := engine.New(engine.Options{Settings: settings})
	ctx, cancel := context.WithCancel(ctx)
	e.Start(ctx)
	deadline := time.After(20 * time.Second)
	for {
		view := e.Overview(1)
		if view.CPU != nil && view.Ready && view.Processes != nil && len(view.Hardware.Statuses) > 0 && e.Sockets().Status.State != "" {
			return e, cancel, nil
		}
		select {
		case <-ctx.Done():
			cancel()
			return nil, nil, ctx.Err()
		case <-deadline:
			// Report what is available rather than nothing.
			return e, cancel, nil
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func report(ctx context.Context, settings config.Settings, out io.Writer, asJSON bool) error {
	e, cancel, err := sample(ctx, settings)
	if err != nil {
		return err
	}
	defer cancel()
	r := e.Report(ctx, version)
	if asJSON {
		return writeJSON(out, r)
	}
	fmt.Fprintf(out, "System:     %s (%s)\nKernel:     %s\nUptime:     %s\nCores:      %d\nProcesses:  %d\nListening:  %d ports\n", r.System, r.Arch, r.Kernel, r.Uptime, r.Cores, r.Processes, r.Listening)
	if r.CPU != nil {
		fmt.Fprintf(out, "CPU:        %.0f%%\n", *r.CPU)
	}
	if r.Memory != nil {
		fmt.Fprintf(out, "Memory:     %s of %s\n", engine.FormatBytes(r.Memory.Used), engine.FormatBytes(r.Memory.Total))
	}
	for _, volume := range r.Volumes {
		fmt.Fprintf(out, "%-11s %s of %s, %s\n", volume.Label+":", engine.FormatBytes(volume.Usage.Used), engine.FormatBytes(volume.Usage.Total), volume.Type)
	}
	return nil
}

func listSockets(ctx context.Context, settings config.Settings, out io.Writer, asJSON bool) error {
	e, cancel, err := sample(ctx, settings)
	if err != nil {
		return err
	}
	defer cancel()
	list := e.Sockets()
	if asJSON {
		return writeJSON(out, list)
	}
	for _, row := range list.Rows {
		remote := "-"
		if row.RemoteIP != "" {
			remote = fmt.Sprintf("%s:%d", row.RemoteIP, row.RemotePort)
		}
		fmt.Fprintf(out, "%-5s %-40s %-40s %-12s %s\n", row.Protocol, fmt.Sprintf("%s:%d", row.LocalIP, row.LocalPort), remote, row.State, row.Process)
	}
	return nil
}

func streamEvents(ctx context.Context, settings config.Settings, out io.Writer, asJSON bool) error {
	recorded := make(chan domain.Event, 256)
	e := engine.New(engine.Options{Settings: settings, OnEvent: func(event domain.Event, _ bool) {
		select {
		case recorded <- event:
		default:
		}
	}})
	e.Start(ctx)
	encoder := json.NewEncoder(out)
	for {
		select {
		case <-ctx.Done():
			return nil
		case event := <-recorded:
			if asJSON {
				if err := encoder.Encode(event); err != nil {
					return err
				}
				continue
			}
			fmt.Fprintf(out, "%s  %-8s  %s", time.UnixMilli(event.Time).Format("15:04:05"), event.Severity, event.Title)
			if event.Detail != "" {
				fmt.Fprintf(out, "  (%s)", event.Detail)
			}
			fmt.Fprintln(out)
		}
	}
}
