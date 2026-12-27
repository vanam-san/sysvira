package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/vanam-san/sysvira/internal/agent"
	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/protocol"
	"github.com/vanam-san/sysvira/internal/setup"
)

const agentUsage = `Usage: sysvira agent COMMAND

Commands:
  status            show the connection to the hub
  share [LIST]      change what is sent besides readings. LIST has any of
                    events,services,apps,connections,containers or none
  disconnect        stop sending and forget the hub
  run               run the agent here, as the service does
`

func agentCommand(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprint(out, agentUsage)
		return nil
	}
	paths := setup.Default()
	flags := flag.NewFlagSet("sysvira agent "+args[0], flag.ContinueOnError)
	dir := flags.String("dir", paths.Dir(setup.Agent), "folder with the agent's settings")
	status := flags.String("status", paths.Status, "file that shows the state to everyone")
	brief := flags.Bool("brief", false, "print only one word")
	if err := flags.Parse(args[1:]); err != nil {
		return ignoreHelp(err)
	}
	switch args[0] {
	case "run":
		a, err := agent.New(agent.Options{Dir: *dir, Version: version, Status: *status})
		if err != nil {
			return err
		}
		return setup.RunService(ctx, setup.Agent, a.Run)
	case "status":
		return agentStatus(*status, *brief, out)
	case "share":
		if flags.NArg() > 1 {
			return errors.New("separate the names with commas, without spaces")
		}
		if flags.NArg() == 0 {
			s, err := agent.ReadStatus(*status)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Shares %s\n", strings.Join(s.Shares.Names(), ", "))
			return nil
		}
		shares, err := parseShares(flags.Arg(0))
		if err != nil {
			return err
		}
		if !setup.IsAdmin() {
			return setup.ErrNotAdmin
		}
		if err := agent.SetShares(*dir, shares); err != nil {
			return err
		}
		if program, ok := setup.Installed()[setup.Agent]; ok {
			if err := setup.Install(ctx, agentService(shares), program); err != nil {
				return err
			}
		}
		fmt.Fprintf(out, "Now shares %s.\n", strings.Join(shares.Names(), ", "))
		return nil
	case "disconnect":
		if !setup.IsAdmin() {
			return setup.ErrNotAdmin
		}
		if err := setup.Remove(ctx, setup.Agent, false); err != nil {
			return err
		}
		if err := agent.Disconnect(*dir); err != nil {
			return err
		}
		fmt.Fprintln(out, "Disconnected. Nothing is sent any more. The hub keeps the history until someone deletes it there.")
		return nil
	}
	return fmt.Errorf("unknown command %q (see sysvira agent)", args[0])
}

func agentService(shares protocol.Shares) setup.Service {
	return setup.Service{Role: setup.Agent, Args: []string{"agent", "run"}, Docker: shares.Containers}
}

func parseShares(list string) (protocol.Shares, error) {
	var shares protocol.Shares
	for name := range strings.SplitSeq(list, ",") {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "events":
			shares.Events = true
		case "services":
			shares.Services = true
		case "apps":
			shares.Apps = true
		case "connections":
			shares.Connections = true
		case "containers":
			shares.Containers = true
		case "none", "":
		default:
			return shares, fmt.Errorf("%q can't be shared. Use events, services, apps, connections, containers or none", name)
		}
	}
	return shares, nil
}

func agentStatus(path string, brief bool, out io.Writer) error {
	s, err := agent.ReadStatus(path)
	if err != nil {
		return err
	}
	now, state := time.Now(), s.State
	if !s.Running(now) && (state == "connected" || state == "retrying" || state == protocol.Waiting) {
		state = "stopped"
	}
	if brief {
		fmt.Fprintln(out, state)
		return nil
	}
	fmt.Fprintf(out, "State      %s\nHub        %s\nShares     %s\n", state, s.Hub, strings.Join(s.Shares.Names(), ", "))
	if state == protocol.Waiting {
		fmt.Fprintf(out, "Code       %s\n", spaced(s.Code))
	}
	if s.LastSent > 0 {
		fmt.Fprintf(out, "Last sent  %s ago\n", domain.Span(now.Sub(time.UnixMilli(s.LastSent))))
	}
	if s.Queued > 0 {
		fmt.Fprintf(out, "Waiting    %d readings, %d events\n", s.Queued, s.Events)
	}
	if s.Reason != "" {
		fmt.Fprintf(out, "Reason     %s\n", s.Reason)
	}
	return nil
}
