package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"text/template"
	"time"
)

const (
	account  = "sysvira"
	unitsDir = "/etc/systemd/system"
	packaged = "/usr/bin/sysvira" // owned by the deb and rpm packages
)

func Default() Paths {
	return Paths{Data: "/var/lib/sysvira", Program: "/usr/local/bin/sysvira", Status: "/run/sysvira-agent/status.json"}
}

func IsAdmin() bool { return os.Geteuid() == 0 }

// Available says whether services can be installed here.
func Available() error {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return errors.New("hub and agent services need systemd, which isn't running here")
	}
	return nil
}

func run(ctx context.Context, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, name, args...).CombinedOutput(); err != nil {
		text := strings.TrimSpace(string(out))
		if text == "" {
			text = err.Error()
		}
		return fmt.Errorf("%s: %s", name, text)
	}
	return nil
}

// Installed returns the program each installed service runs.
func Installed() map[Role]string {
	found := map[Role]string{}
	for _, role := range Roles {
		data, err := os.ReadFile(filepath.Join(unitsDir, role.Service()+".service"))
		if err != nil {
			continue
		}
		for line := range strings.Lines(string(data)) {
			if command, ok := strings.CutPrefix(line, "ExecStart="); ok {
				found[role], _, _ = strings.Cut(strings.TrimSpace(command), " ")
			}
		}
	}
	return found
}

// trusted refuses a folder that an ordinary account made.
func trusted(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != 0 || !info.IsDir() {
		return errors.New("the folder " + path + " doesn't belong to root")
	}
	return nil
}

// InstallProgram puts the running program where services can use it and
// returns its path. A package manager's copy is left alone.
func InstallProgram(context.Context) (string, error) {
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if err != nil {
		return "", errors.New("could not find this program's file")
	}
	target := Default().Program
	if self == packaged || self == target {
		return self, nil
	}
	return target, copyProgram(self, target)
}

// Hardening: the services can read what they show and write only their own
// folder. ProtectSystem makes every filesystem read-only for them.
var unit = template.Must(template.New("unit").Parse(`# Written by sysvira setup. Changes are replaced by the next setup.
[Unit]
Description=Sysvira {{.Role}}
Documentation=https://github.com/vanam-san/sysvira
After=network-online.target
Wants=network-online.target

[Service]
ExecStart={{.Program}} {{.Args}}
User=sysvira
Group=sysvira
{{- if .Docker}}
SupplementaryGroups=docker
{{- end}}
Restart=on-failure
RestartSec=5
UMask=0077
StateDirectory=sysvira/{{.Role}}
StateDirectoryMode=0700
{{- if eq .Role "agent"}}
RuntimeDirectory=sysvira-agent
RuntimeDirectoryMode=0755
RuntimeDirectoryPreserve=yes
# Read which process uses what, also for other accounts. Nothing can be changed.
AmbientCapabilities=CAP_DAC_READ_SEARCH CAP_SYS_PTRACE
CapabilityBoundingSet=CAP_DAC_READ_SEARCH CAP_SYS_PTRACE
{{- else}}
AmbientCapabilities={{if .LowPort}}CAP_NET_BIND_SERVICE{{end}}
CapabilityBoundingSet={{if .LowPort}}CAP_NET_BIND_SERVICE{{end}}
PrivateDevices=yes
ProtectProc=invisible
{{- end}}
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=read-only
PrivateTmp=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
SystemCallArchitectures=native

[Install]
WantedBy=multi-user.target
`))

func writeUnit(s Service, program string, docker bool) (string, error) {
	var text strings.Builder
	low := false
	for _, arg := range s.Args {
		if strings.ContainsAny(arg, " \t\n%$\"'\\") {
			return "", errors.New("the service can't start with this option")
		}
		if _, port, ok := strings.Cut(arg, ":"); ok {
			n, err := strconv.Atoi(port)
			low = err == nil && n < 1024
		}
	}
	err := unit.Execute(&text, map[string]any{"Role": string(s.Role), "Program": program, "Args": strings.Join(s.Args, " "), "Docker": docker, "LowPort": low})
	return text.String(), err
}

// Prepare creates the account that the services use.
func Prepare(ctx context.Context) error {
	if _, err := user.Lookup(account); err == nil {
		return nil
	}
	return run(ctx, "useradd", "--system", "--user-group", "--home-dir", Default().Data, "--no-create-home", "--shell", "/usr/sbin/nologin", account)
}

// Protect gives a role's folder to its service only.
func Protect(role Role) error {
	owner, err := user.Lookup(account)
	if err != nil {
		return errors.New("the sysvira account is missing")
	}
	uid, _ := strconv.Atoi(owner.Uid)
	gid, _ := strconv.Atoi(owner.Gid)
	dir := Default().Dir(role)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(Default().Data, 0o755); err != nil {
		return err
	}
	return filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(path, uid, gid)
	})
}

// Install writes the service, turns it on and starts it.
func Install(ctx context.Context, s Service, program string) error {
	docker := false
	if s.Docker {
		_, err := user.LookupGroup("docker")
		docker = err == nil
	}
	text, err := writeUnit(s, program, docker)
	if err != nil {
		return err
	}
	if err := Protect(s.Role); err != nil {
		return fmt.Errorf("could not protect the %s's folder: %w", s.Role, err)
	}
	if err := os.WriteFile(filepath.Join(unitsDir, s.Role.Service()+".service"), []byte(text), 0o644); err != nil {
		return errors.New("could not write the service")
	}
	if err := run(ctx, "systemctl", "daemon-reload"); err != nil {
		return err
	}
	if err := run(ctx, "systemctl", "enable", s.Role.Service()); err != nil {
		return err
	}
	return run(ctx, "systemctl", "restart", s.Role.Service())
}

func Stop(ctx context.Context, role Role) error {
	return run(ctx, "systemctl", "stop", role.Service())
}

func Start(ctx context.Context, role Role) error {
	return run(ctx, "systemctl", "start", role.Service())
}

// Remove deletes the service. Its data stays unless forget is true.
func Remove(ctx context.Context, role Role, forget bool) error {
	path := filepath.Join(unitsDir, role.Service()+".service")
	if _, err := os.Stat(path); err == nil {
		if err := run(ctx, "systemctl", "disable", "--now", role.Service()); err != nil {
			return err
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		if err := run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if role == Agent {
		_ = os.RemoveAll(filepath.Dir(Default().Status))
	} else {
		forgetFound()
	}
	if forget {
		return os.RemoveAll(Default().Dir(role))
	}
	return nil
}

// OpenFirewall isn't automatic on Linux, where people use different tools.
func OpenFirewall(context.Context, int, string) error { return errors.ErrUnsupported }

func CloseFirewall(context.Context) {}

// RemoveProgram deletes the services' copy, unless it's the running program.
func RemoveProgram() {
	if self, err := os.Executable(); err == nil && self != Default().Program {
		_ = os.Remove(Default().Program)
	}
}

// Elevate runs the service's program as an administrator, after the system
// asked the person at the screen.
func Elevate(ctx context.Context, args ...string) error {
	program, ok := Installed()[Agent]
	if !ok {
		return errors.New("no agent is set up on this computer")
	}
	path, err := exec.LookPath("pkexec")
	if err != nil {
		return errors.New("this desktop can't ask for an administrator. In a terminal, run: sudo sysvira " + strings.Join(args, " "))
	}
	out, err := exec.CommandContext(ctx, path, append([]string{program}, args...)...).CombinedOutput()
	if failed, ok := errors.AsType[*exec.ExitError](err); ok && (failed.ExitCode() == 126 || failed.ExitCode() == 127) {
		return errors.New("an administrator didn't approve the change")
	}
	if err != nil {
		return errors.New(strings.TrimSpace(string(out)))
	}
	return nil
}

func WriteResult(string) error { return errors.ErrUnsupported }

// RunService runs work until the service manager stops it.
func RunService(ctx context.Context, _ Role, work func(context.Context) error) error {
	return work(ctx)
}
