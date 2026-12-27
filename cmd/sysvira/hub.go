package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/vanam-san/sysvira/frontend"
	"github.com/vanam-san/sysvira/internal/hub"
	"github.com/vanam-san/sysvira/internal/protocol"
	"github.com/vanam-san/sysvira/internal/setup"
)

const hubUsage = `Usage: sysvira hub COMMAND

Commands, on the hub's own computer:
  agents                        list machines and requests
  accept NAME, reject NAME      answer a request
  remove NAME                   end a machine's access
  unblock NAME                  let a rejected machine ask again
  key create [--name NAME] [--uses N] [--hours N] [--no-ask]
  password NAME                 make a one-time link for a new password
  run [--listen ADDRESS]        run the hub here, as the service does
  run --demo                    show sample machines on this computer only
`

func hubCommand(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprint(out, hubUsage)
		return nil
	}
	command, rest := args[0], args[1:]
	flags := flag.NewFlagSet("sysvira hub "+command, flag.ContinueOnError)
	dir := flags.String("dir", setup.Default().Dir(setup.Hub), "folder with the hub's data")
	switch command {
	case "run":
		listen := flags.String("listen", fmt.Sprintf(":%d", protocol.DefaultPort), "address and port to listen on")
		demo := flags.Bool("demo", false, "show sample machines on this computer only")
		if err := flags.Parse(rest); err != nil {
			return ignoreHelp(err)
		}
		return runHub(ctx, *dir, *listen, *demo, out)
	case "key":
		if len(rest) == 0 || rest[0] != "create" {
			return errors.New("use: sysvira hub key create")
		}
		name := flags.String("name", "", "name for the key")
		uses := flags.Int("uses", 1, "how many machines can use it")
		hours := flags.Int("hours", 1, "hours until it expires")
		noAsk := flags.Bool("no-ask", false, "accept every machine that has the key")
		if err := flags.Parse(rest[1:]); err != nil {
			return ignoreHelp(err)
		}
		local, err := hub.OpenLocal(*dir)
		if err != nil {
			return err
		}
		var made struct{ Key string }
		if err := local.Do(ctx, "POST", "keys", hub.NewKey{Name: *name, Uses: *uses, Hours: *hours, Ask: !*noAsk}, &made); err != nil {
			return err
		}
		fmt.Fprintf(out, "Shown once, valid for %d h:\n\n%s\n\nOn the other computer run: sysvira setup --agent\n", *hours, made.Key)
		return nil
	case "agents", "accept", "reject", "remove", "unblock", "password":
	default:
		return fmt.Errorf("unknown command %q (see sysvira hub)", command)
	}
	if err := flags.Parse(rest); err != nil {
		return ignoreHelp(err)
	}
	local, err := hub.OpenLocal(*dir)
	if err != nil {
		return err
	}
	if command == "agents" {
		return listAgents(ctx, local, out)
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("use: sysvira hub %s NAME", command)
	}
	name := flags.Arg(0)
	if command == "password" {
		return passwordLink(ctx, local, name, out)
	}
	id, err := findAgent(ctx, local, name, map[string]string{"accept": protocol.Waiting, "reject": protocol.Waiting, "remove": protocol.Accepted, "unblock": protocol.Rejected}[command])
	if err != nil {
		return err
	}
	if err := local.Do(ctx, "POST", "agents/"+id+"/"+command, struct{}{}, nil); err != nil {
		return err
	}
	fmt.Fprintln(out, map[string]string{"accept": "Accepted.", "reject": "Rejected. It can't ask again until you unblock it.", "remove": "Removed. Its history stays on the hub.", "unblock": "Unblocked. It can ask again."}[command])
	return nil
}

func ignoreHelp(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}

func runHub(ctx context.Context, dir, listen string, demo bool, out io.Writer) error {
	web, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		return err
	}
	if _, err := fs.Stat(web, "hub.html"); err != nil {
		return errors.New("this program was built without the hub's web interface. Run build/frontend.sh first")
	}
	if demo {
		if dir, err = os.MkdirTemp("", "sysvira-demo-"); err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		// Everyone who reaches the sample hub is signed in, so it never
		// listens on the network.
		port := listen[strings.LastIndex(listen, ":")+1:]
		listen = "127.0.0.1:" + port
	}
	shown := version
	if demo {
		shown = "2.0.0" // matches the sample machines
	}
	h, err := hub.Open(hub.Options{Dir: dir, Version: shown, Web: web, Demo: demo})
	if err != nil {
		return err
	}
	defer h.Close()
	return setup.RunService(ctx, setup.Hub, func(ctx context.Context) error {
		if demo {
			if err := h.StartDemo(ctx); err != nil {
				return err
			}
			fmt.Fprintf(out, "Sample hub: https://%s\n", strings.Replace(listen, "127.0.0.1", "localhost", 1))
		}
		return h.Run(ctx, listen)
	})
}

type agentList struct {
	Agents []struct {
		ID, Name, Address, State, App string
		Online                        bool
		Seen                          int64
	}
}

type waitingList struct {
	Requests []struct{ ID, Name, Address, Code string }
}

func listAgents(ctx context.Context, local *hub.Local, out io.Writer) error {
	var agents agentList
	var state waitingList
	if err := local.Do(ctx, "GET", "agents", nil, &agents); err != nil {
		return err
	}
	if err := local.Do(ctx, "GET", "state", nil, &state); err != nil {
		return err
	}
	for _, r := range state.Requests {
		fmt.Fprintf(out, "%-9s %-20s %-16s code %s\n", "WAITING", r.Name, r.Address, spaced(r.Code))
	}
	for _, a := range agents.Agents {
		word, detail := strings.ToUpper(a.State), "Sysvira "+a.App
		if a.State == protocol.Accepted {
			word = "ONLINE"
			if !a.Online {
				word, detail = "OFFLINE", "last seen "+time.UnixMilli(a.Seen).Format("2 Jan 15:04")
			}
		}
		fmt.Fprintf(out, "%-9s %-20s %-16s %s\n", word, a.Name, a.Address, detail)
	}
	if len(state.Requests)+len(agents.Agents) == 0 {
		fmt.Fprintln(out, "No machines yet. Create a key with: sysvira hub key create")
	}
	return nil
}

func spaced(code string) string {
	if len(code) != 6 {
		return code
	}
	return code[:3] + " " + code[3:]
}

// findAgent accepts a name or ID, and refuses when a name fits several.
func findAgent(ctx context.Context, local *hub.Local, name, state string) (string, error) {
	var found []string
	if state == protocol.Waiting {
		var list waitingList
		if err := local.Do(ctx, "GET", "state", nil, &list); err != nil {
			return "", err
		}
		for _, r := range list.Requests {
			if r.ID == name || strings.EqualFold(r.Name, name) {
				found = append(found, r.ID)
			}
		}
	} else {
		var list agentList
		if err := local.Do(ctx, "GET", "agents", nil, &list); err != nil {
			return "", err
		}
		for _, a := range list.Agents {
			if a.State == state && (a.ID == name || strings.EqualFold(a.Name, name)) {
				found = append(found, a.ID)
			}
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("no %s machine is called %q", state, name)
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("%d machines are called %q. Use one of these IDs instead: %s", len(found), name, strings.Join(found, ", "))
}

func passwordLink(ctx context.Context, local *hub.Local, name string, out io.Writer) error {
	var view struct{ People []hub.Person }
	if err := local.Do(ctx, "GET", "settings", nil, &view); err != nil {
		return err
	}
	for _, p := range view.People {
		if strings.EqualFold(p.Name, name) {
			var made struct{ Link string }
			if err := local.Do(ctx, "POST", fmt.Sprintf("people/%d/link", p.ID), struct{}{}, &made); err != nil {
				return err
			}
			fmt.Fprintf(out, "Works once, for 48 hours:\n\n%s\n", made.Link)
			return nil
		}
	}
	return fmt.Errorf("nobody on this hub is called %q", name)
}
