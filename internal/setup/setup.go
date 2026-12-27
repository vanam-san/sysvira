// Package setup installs, updates and removes the hub and agent services. It
// needs administrator rights, and it never opens a port unless a person chose
// the hub.
package setup

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
)

// Role is what a service on this computer does.
type Role string

const (
	Hub   Role = "hub"
	Agent Role = "agent"
)

var Roles = []Role{Hub, Agent}

func (r Role) Service() string { return "sysvira-" + string(r) }

// Paths are the same for every installation, so the desktop app and the
// command line find the services.
type Paths struct {
	Data    string // holds a protected folder for each role
	Program string // where the service's program is
	Status  string // agent status that everyone may read
	Result  string // last setup result, for the Windows installer
}

func (p Paths) Dir(role Role) string { return filepath.Join(p.Data, string(role)) }

var ErrNotAdmin = errors.New("setup needs administrator rights")

// Service describes how a role should run.
type Service struct {
	Role Role
	// Args follow the program name.
	Args []string
	// Docker lets the agent read the container socket.
	Docker bool
}

// ProgramVersion asks an installed program for its version.
func ProgramVersion(ctx context.Context, path string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "version").Output()
	fields := strings.Fields(string(out))
	if err != nil || len(fields) < 2 || fields[0] != "sysvira" {
		return ""
	}
	return fields[1]
}

// copyProgram replaces the installed program with the running one. The new
// file is complete before it takes the old one's place.
func copyProgram(from, to string) error {
	failed := errors.New("could not copy the program to " + filepath.Dir(to))
	source, err := os.Open(from)
	if err != nil {
		return failed
	}
	defer source.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return failed
	}
	target, err := os.CreateTemp(filepath.Dir(to), ".sysvira-*")
	if err != nil {
		return failed
	}
	defer os.Remove(target.Name())
	_, err = io.Copy(target, source)
	if err == nil {
		err = target.Sync()
	}
	if closeErr := target.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(target.Name(), 0o755)
	}
	if err == nil {
		err = os.Rename(target.Name(), to)
	}
	if err != nil {
		return failed
	}
	return nil
}

// ReadAnswers reads the installer's answers and deletes the file, because it
// can hold a key or password. Each line is name=value, in UTF-8 or UTF-16.
func ReadAnswers(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("could not read the installer's answers")
	}
	data, err := io.ReadAll(io.LimitReader(file, 64<<10))
	_ = file.Close()
	if removeErr := os.Remove(path); err != nil || removeErr != nil {
		return nil, errors.New("could not read and delete the installer's answers")
	}
	return parseAnswers(data), nil
}

func parseAnswers(data []byte) map[string]string {
	if rest, ok := bytes.CutPrefix(data, []byte{0xff, 0xfe}); ok {
		units := make([]uint16, len(rest)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(rest[2*i:])
		}
		data = []byte(string(utf16.Decode(units)))
	}
	answers := map[string]string{}
	for line := range strings.Lines(string(data)) {
		if name, value, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "="); ok {
			answers[name] = value
		}
	}
	return answers
}
