package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/vanam-san/sysvira/internal/agent"
	"github.com/vanam-san/sysvira/internal/hub"
	"github.com/vanam-san/sysvira/internal/protocol"
	"github.com/vanam-san/sysvira/internal/setup"
)

const setupUsage = `Usage: sysvira setup [options]

Without options, setup asks what this computer should do. Secrets are asked
for and never taken from the command line, where other programs can see them.

Options:
`

// asker reads answers from a terminal, or line by line from a pipe.
type asker struct {
	in  *bufio.Reader
	out io.Writer
}

func (a *asker) line(question, fallback string) (string, error) {
	if fallback != "" {
		question += " [" + fallback + "]"
	}
	fmt.Fprint(a.out, question+": ")
	text, err := a.in.ReadString('\n')
	if text = strings.TrimSpace(text); text != "" {
		return text, nil
	}
	if err != nil && fallback == "" {
		return "", errors.New("setup was stopped")
	}
	return fallback, nil
}

func (a *asker) secret(question string) (string, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return a.line(question, "")
	}
	fmt.Fprint(a.out, question+" (hidden): ")
	data, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(a.out)
	if err != nil {
		return "", errors.New("setup was stopped")
	}
	return strings.TrimSpace(string(data)), nil
}

func (a *asker) choose(options ...string) (int, error) {
	fmt.Fprintln(a.out)
	for i, option := range options {
		fmt.Fprintf(a.out, "  %d  %s\n", i+1, option)
	}
	fmt.Fprintln(a.out)
	for range 5 {
		text, err := a.line("Choice", "")
		if err != nil {
			return 0, err
		}
		if n, err := strconv.Atoi(text); err == nil && n >= 1 && n <= len(options) {
			return n, nil
		}
		fmt.Fprintf(a.out, "Enter a number from 1 to %d.\n", len(options))
	}
	return 0, errors.New("setup was stopped")
}

func (a *asker) yes(question string) (bool, error) {
	text, err := a.line(question+" (y/N)", "n")
	return strings.HasPrefix(strings.ToLower(text), "y"), err
}

type setupOptions struct {
	hub, agent, update, remove, forget, firewall bool
	address, listen, admin, name, share          string
	key, password                                string
}

func setupCommand(ctx context.Context, args []string, out io.Writer) error {
	var o setupOptions
	flags := flag.NewFlagSet("sysvira setup", flag.ContinueOnError)
	flags.BoolVar(&o.hub, "hub", false, "make this computer a hub")
	flags.BoolVar(&o.agent, "agent", false, "make this computer an agent")
	flags.BoolVar(&o.update, "update", false, "update the services with this program")
	flags.BoolVar(&o.remove, "remove", false, "remove the services and keep their data")
	flags.BoolVar(&o.forget, "forget", false, "with --remove, also delete settings, keys and history")
	flags.BoolVar(&o.firewall, "firewall", false, "Windows: let private networks reach the hub")
	flags.StringVar(&o.address, "address", "", "hub: `host:port` that agents and browsers use")
	flags.StringVar(&o.listen, "listen", "", "hub: address and port to listen on, if it isn't the port above")
	flags.StringVar(&o.admin, "admin", "", "hub: name of the first person")
	flags.StringVar(&o.name, "name", "", "agent: name to show on the hub")
	flags.StringVar(&o.share, "share", "", "agent: what to send besides readings, such as events,services,apps")
	answers := flags.String("answers", "", "file from the Windows installer")
	flags.Usage = func() {
		fmt.Fprint(flags.Output(), setupUsage)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return ignoreHelp(err)
	}
	if flags.NArg() > 0 {
		return errors.New("unexpected arguments (see sysvira setup --help)")
	}
	if err := setup.Available(); err != nil {
		return err
	}
	if !setup.IsAdmin() {
		return fmt.Errorf("%w. Try again with sudo or in an administrator's terminal", setup.ErrNotAdmin)
	}
	installed := setup.Installed()
	if *answers != "" {
		return fromInstaller(ctx, *answers, installed, out)
	}
	ask := &asker{bufio.NewReader(os.Stdin), out}
	fmt.Fprintf(out, "Sysvira %s setup\n", version)
	switch {
	case o.remove:
		return removeServices(ctx, installed, o.forget, out)
	case o.update:
		return update(ctx, installed, out)
	case o.hub || o.agent:
		return install(ctx, o, ask, out)
	case len(installed) > 0:
		fmt.Fprintf(out, "\nSysvira is already installed\n\n")
		for role, program := range installed {
			fmt.Fprintf(out, "Installed  %s, %s\n", orUnknown(setup.ProgramVersion(ctx, program)), describe(role))
		}
		fmt.Fprintf(out, "This file  %s\n", version)
		n, err := ask.choose("Update, keep the role, key and settings", "Change what this computer does", "Remove the services", "Cancel")
		if err != nil {
			return err
		}
		switch n {
		case 1:
			return update(ctx, installed, out)
		case 3:
			forget, err := ask.yes("Also delete settings, keys and history? This can't be undone")
			if err != nil {
				return err
			}
			return removeServices(ctx, installed, forget, out)
		case 4:
			return nil
		}
	}
	fmt.Fprintln(out, "\nWhat should this computer do?")
	n, err := ask.choose("Only monitor this computer", "Hub    receive readings from other machines", "Agent  send readings to a hub")
	if err != nil {
		return err
	}
	o.hub, o.agent = n == 2, n == 3
	for role := range installed {
		if role == setup.Hub && o.hub || role == setup.Agent && o.agent {
			continue
		}
		stop, err := ask.yes(fmt.Sprintf("This computer is also %s. Stop that? Its data stays", describe(role)))
		if err != nil {
			return err
		}
		if stop {
			if err := setup.Remove(ctx, role, false); err != nil {
				return err
			}
		}
	}
	if n == 1 {
		fmt.Fprintln(out, "Nothing is sent anywhere. Open the app, or run: sysvira")
		return nil
	}
	return install(ctx, o, ask, out)
}

func orUnknown(text string) string {
	if text == "" {
		return "unknown version"
	}
	return text
}

func describe(role setup.Role) string {
	if role == setup.Agent {
		if s, err := agent.ReadStatus(setup.Default().Status); err == nil {
			return "an agent for " + s.Hub
		}
		return "an agent"
	}
	return "a hub"
}

// fromInstaller does what the Windows installer asked. The installer reads the
// result and knows by the number that it belongs to its own question.
func fromInstaller(ctx context.Context, path string, installed map[setup.Role]string, out io.Writer) error {
	given, err := setup.ReadAnswers(path)
	if err != nil {
		return err
	}
	o := setupOptions{
		hub: given["role"] == "hub", agent: given["role"] == "agent", firewall: given["firewall"] == "1",
		address: given["address"], admin: given["admin"], password: given["password"], key: given["key"], share: given["share"],
	}
	switch given["role"] {
	case "update":
		err = update(ctx, installed, out)
	case "none":
		err = removeServices(ctx, installed, false, out)
	default:
		err = install(ctx, o, nil, out)
	}
	text := "ok"
	if err != nil {
		text = "error " + err.Error()
	} else if c, loadErr := agent.Load(setup.Default().Dir(setup.Agent)); o.agent && loadErr == nil && c.Code != "" {
		text = "code " + spaced(c.Code)
	}
	return errors.Join(err, setup.WriteResult(given["number"]+" "+text))
}

func step(out io.Writer, what string, work func() error) error {
	fmt.Fprintf(out, "%s %s ", what, strings.Repeat(".", max(3, 34-len(what))))
	if err := work(); err != nil {
		fmt.Fprintln(out, "failed")
		return err
	}
	fmt.Fprintln(out, "done")
	return nil
}

func install(ctx context.Context, o setupOptions, ask *asker, out io.Writer) error {
	if o.hub == o.agent {
		return errors.New("choose either --hub or --agent")
	}
	if err := setup.Prepare(ctx); err != nil {
		return err
	}
	if o.hub {
		return installHub(ctx, o, ask, out)
	}
	return installAgent(ctx, o, ask, out)
}

func installHub(ctx context.Context, o setupOptions, ask *asker, out io.Writer) error {
	dir := setup.Default().Dir(setup.Hub)
	if _, ok := setup.Installed()[setup.Hub]; ok {
		if err := setup.Stop(ctx, setup.Hub); err != nil {
			return err
		}
	}
	if err := setup.Protect(setup.Hub); err != nil {
		return err
	}
	h, err := hub.Open(hub.Options{Dir: dir, Version: version})
	if err != nil {
		return err
	}
	defer h.Close()
	known, err := h.HasAdmin(ctx)
	if err != nil {
		return err
	}
	if o.address == "" && ask != nil {
		name, _ := os.Hostname()
		host, port := name, strconv.Itoa(protocol.DefaultPort)
		if old := h.Settings().Address; known {
			if a, b, err := net.SplitHostPort(old); err == nil {
				host, port = a, b
			}
		}
		if host, err = ask.line("Address that agents and browsers use", host); err != nil {
			return err
		}
		if port, err = ask.line("Port", port); err != nil {
			return err
		}
		o.address = net.JoinHostPort(host, port)
	}
	o.address = strings.ToLower(o.address)
	if err := protocol.CheckAddress(o.address); err != nil {
		return err
	}
	if o.admin == "" && !known && ask != nil {
		if o.admin, err = ask.line("Administrator name", "admin"); err != nil {
			return err
		}
	}
	if o.admin != "" {
		if o.password == "" && ask != nil {
			for range 3 {
				if o.password, err = ask.secret("Password, at least 12 characters"); err != nil {
					return err
				}
				if err = hub.CheckNewPassword(o.password); err == nil {
					break
				}
				fmt.Fprintln(out, err)
			}
		}
		if err := h.SetAdmin(ctx, o.admin, o.password); err != nil {
			return err
		}
	}
	if err := h.Update(func(s *hub.Settings) error { s.Address = o.address; return nil }); err != nil {
		return err
	}
	fingerprint := h.Fingerprint()
	if err := h.Close(); err != nil {
		return err
	}
	_, portText, _ := net.SplitHostPort(o.address)
	if o.listen == "" {
		o.listen = ":" + portText
	}
	var program string
	if err := step(out, "Installing "+version, func() (err error) { program, err = setup.InstallProgram(ctx); return err }); err != nil {
		return err
	}
	err = step(out, "Starting "+setup.Hub.Service(), func() error {
		return setup.Install(ctx, setup.Service{Role: setup.Hub, Args: []string{"hub", "run", "--listen", o.listen}}, program)
	})
	if err != nil {
		return err
	}
	if err := reachable(ctx, dir); err != nil {
		return err
	}
	if err := setup.PublishHub(o.address, o.listen, fingerprint); err != nil {
		return err
	}
	if o.firewall {
		port, _ := strconv.Atoi(portText)
		if err := setup.OpenFirewall(ctx, port, program); errors.Is(err, errors.ErrUnsupported) {
			fmt.Fprintf(out, "Allow TCP port %d in your firewall so other machines reach the hub.\n", port)
		} else if err != nil {
			return err
		}
	} else {
		fmt.Fprintf(out, "If other machines can't reach the hub, allow TCP port %s in this computer's firewall.\n", portText)
	}
	fmt.Fprintf(out, "\nOpen Sysvira on this computer and choose Hub. In a browser:\n\nAddress      https://%s\nFingerprint  %s\n\nThe hub made its own certificate, so browsers warn the first time. Compare the fingerprint.\nNext, create a key: sysvira hub key create\n", o.address, fingerprint)
	return nil
}

// reachable waits until the new service answers.
func reachable(ctx context.Context, dir string) error {
	var err error
	for range 50 {
		var local *hub.Local
		if local, err = hub.OpenLocal(dir); err == nil {
			if err = local.Do(ctx, "GET", "session", nil, nil); err == nil {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return fmt.Errorf("the hub was installed but doesn't answer. Another program may use its port (%w)", err)
}

func installAgent(ctx context.Context, o setupOptions, ask *asker, out io.Writer) error {
	paths := setup.Default()
	dir := paths.Dir(setup.Agent)
	if o.key == "" && ask != nil {
		var err error
		if o.key, err = ask.secret("Key from the hub"); err != nil {
			return err
		}
	}
	key, err := protocol.ParseKey(o.key)
	if err != nil {
		return err
	}
	shares := protocol.DefaultShares()
	switch {
	case o.share != "":
		if shares, err = parseShares(o.share); err != nil {
			return err
		}
	case ask != nil:
		fmt.Fprintf(out, "\nThe hub gets readings: CPU, memory, disks, network and sensors.\nCommand lines and file names are never sent, and the hub can't change this computer.\n\n")
		text, err := ask.line("Also share (events,services,apps,connections,containers or none)", "events,services")
		if err != nil {
			return err
		}
		if shares, err = parseShares(text); err != nil {
			return err
		}
	}
	if err := setup.Protect(setup.Agent); err != nil {
		return err
	}
	fmt.Fprintf(out, "Hub          %s\n", key.Address)
	c, err := agent.Request(ctx, dir, o.key, o.name, version, shares)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Identity     matches the key")
	program, err := setup.InstallProgram(ctx)
	if err != nil {
		return err
	}
	_ = os.Remove(paths.Status)
	if err := setup.Install(ctx, agentService(shares), program); err != nil {
		return err
	}
	if ask == nil {
		return nil
	}
	fmt.Fprintf(out, "\nWaiting for the hub to accept this computer.\nCheck that the hub shows this code:\n\n    %s\n\nYou can press Ctrl+C. The agent keeps waiting for the hub's answer.\n", spaced(c.Code))
	for ctx.Err() == nil {
		if s, err := agent.ReadStatus(paths.Status); err == nil {
			switch s.State {
			case "connected", "retrying":
				fmt.Fprintf(out, "Accepted. Service %s is running.\n", setup.Agent.Service())
				return nil
			case protocol.Rejected, protocol.Removed, protocol.Expired:
				return fmt.Errorf("the request was %s on the hub", s.State)
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(500 * time.Millisecond):
		}
	}
	return nil
}

func update(ctx context.Context, installed map[setup.Role]string, out io.Writer) error {
	if len(installed) == 0 {
		return errors.New("no hub or agent is installed here")
	}
	self, _ := os.Executable()
	for _, program := range installed {
		if program == "/usr/bin/sysvira" && self != program {
			return errors.New("this computer got Sysvira from a package. Install the new package with apt or dnf instead")
		}
	}
	for role := range installed {
		if err := step(out, "Stopping "+role.Service(), func() error { return setup.Stop(ctx, role) }); err != nil {
			return err
		}
	}
	failed := step(out, "Installing "+version, func() error { _, err := setup.InstallProgram(ctx); return err })
	// Start the services again even when copying failed.
	for role := range installed {
		if err := step(out, "Starting "+role.Service(), func() error { return setup.Start(ctx, role) }); err != nil && failed == nil {
			failed = err
		}
	}
	return failed
}

func removeServices(ctx context.Context, installed map[setup.Role]string, forget bool, out io.Writer) error {
	for _, role := range setup.Roles {
		if _, ok := installed[role]; !ok && !forget {
			continue
		}
		if err := step(out, "Removing "+role.Service(), func() error { return setup.Remove(ctx, role, forget) }); err != nil {
			return err
		}
	}
	setup.RemoveProgram()
	if !forget {
		fmt.Fprintf(out, "Settings and history stay in %s.\n", setup.Default().Data)
	}
	return nil
}
