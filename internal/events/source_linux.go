package events

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"

	"github.com/vanam-san/sysvira/internal/domain"
)

// Watch starts every Linux source and returns immediately. Each source stops
// when ctx ends and reports its own status.
func Watch(ctx context.Context, hooks Hooks) {
	go watchJournal(ctx, hooks)
	go watchBus(ctx, hooks)
	go watchDevices(ctx, hooks)
	go watchMemory(ctx, hooks)
}

func watchJournal(ctx context.Context, hooks Hooks) {
	path, err := exec.LookPath("journalctl")
	if err != nil {
		hooks.Report("log", domain.Status{State: domain.Unsupported, Detail: "The systemd journal isn't installed."})
		return
	}
	cmd := exec.CommandContext(ctx, path, "--follow", "--lines=0", "--priority=warning", "--output=json", "--quiet")
	pipe, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		hooks.Report("log", domain.StatusOf(err, "the system journal"))
		return
	}
	if canReadJournal() {
		hooks.Report("log", domain.OK())
	} else {
		hooks.Report("log", domain.Status{State: domain.Permission, Detail: "Only your own log entries are shown. Reading all of them needs membership of the systemd-journal group."})
	}
	var limit limiter
	scanner := bufio.NewScanner(pipe)
	scanner.Buffer(nil, 4<<20)
	for scanner.Scan() {
		if event, ok := parseJournal(scanner.Bytes()); ok {
			limit.emit(hooks, event)
		}
	}
	_ = cmd.Wait()
	if ctx.Err() == nil {
		hooks.Report("log", domain.Status{State: domain.Unavailable, Detail: "The journal reader stopped."})
	}
}

func canReadJournal() bool {
	if os.Geteuid() == 0 {
		return true
	}
	groups, _ := os.Getgroups()
	for _, name := range []string{"systemd-journal", "adm", "wheel"} {
		if group, err := user.LookupGroup(name); err == nil {
			if id, err := strconv.Atoi(group.Gid); err == nil && slices.Contains(groups, id) {
				return true
			}
		}
	}
	return false
}

func parseJournal(line []byte) (domain.Event, bool) {
	var entry struct {
		Message    json.RawMessage `json:"MESSAGE"`
		Priority   string          `json:"PRIORITY"`
		Identifier string          `json:"SYSLOG_IDENTIFIER"`
		Unit       string          `json:"_SYSTEMD_UNIT"`
		PID        string          `json:"_PID"`
		Time       string          `json:"__REALTIME_TIMESTAMP"`
	}
	if json.Unmarshal(line, &entry) != nil {
		return domain.Event{}, false
	}
	var message string
	if json.Unmarshal(entry.Message, &message) != nil {
		// journald sends messages with unusual bytes as an array of numbers.
		var numbers []int
		if json.Unmarshal(entry.Message, &numbers) != nil {
			return domain.Event{}, false
		}
		data := make([]byte, len(numbers))
		for i, n := range numbers {
			data[i] = byte(n)
		}
		message = strings.ToValidUTF8(string(data), "")
	}
	message = short(message, 400)
	if message == "" {
		return domain.Event{}, false
	}
	severity := domain.Warning
	if level, err := strconv.Atoi(entry.Priority); err == nil && level <= 2 {
		severity = domain.Critical
	}
	name := entry.Identifier
	if name == "" {
		name = "system"
	}
	pid, _ := strconv.ParseInt(entry.PID, 10, 32)
	micros, _ := strconv.ParseInt(entry.Time, 10, 64)
	return domain.Event{Time: micros / 1000, Severity: severity, Category: "System log", Source: "journal", Kind: "system", Title: short(name, 60) + " reported a problem", Detail: message, Target: domain.Clean(entry.Unit), PID: int32(pid)}, true
}

func watchBus(ctx context.Context, hooks Hooks) {
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		status := domain.Status{State: domain.Unavailable, Detail: "The system message bus isn't reachable."}
		hooks.Report("services", status)
		hooks.Report("power", status)
		hooks.Report("sessions", status)
		return
	}
	defer conn.Close()

	const systemd, login = "org.freedesktop.systemd1", "org.freedesktop.login1"
	match := func(iface string) error {
		return conn.AddMatchSignal(dbus.WithMatchInterface(iface))
	}
	err = conn.Object(systemd, "/org/freedesktop/systemd1").CallWithContext(ctx, systemd+".Manager.Subscribe", 0).Err
	if err == nil {
		err = match(systemd + ".Manager")
	}
	hooks.Report("services", domain.StatusOf(err, "service changes"))
	var sleeping bool
	property, err := conn.Object(login, "/org/freedesktop/login1").GetProperty(login + ".Manager.PreparingForSleep")
	if err == nil {
		sleeping, _ = property.Value().(bool)
		err = match(login + ".Manager")
	}
	hooks.Report("power", domain.StatusOf(err, "sleep and wake"))
	if err == nil {
		err = match(login + ".Session")
	}
	hooks.Report("sessions", domain.StatusOf(err, "sessions"))

	signals := make(chan *dbus.Signal, 256)
	conn.Signal(signals)
	// One change often sends several signals, so re-reads are grouped.
	var pending <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-pending:
			pending = nil
			hooks.Changed("services")
		case signal, ok := <-signals:
			if !ok {
				return
			}
			switch signal.Name {
			case systemd + ".Manager.JobRemoved":
				if len(signal.Body) == 4 && pending == nil {
					if unit, _ := signal.Body[2].(string); strings.HasSuffix(unit, ".service") {
						pending = time.After(500 * time.Millisecond)
					}
				}
			case login + ".Manager.PrepareForSleep":
				if len(signal.Body) == 1 {
					if start, _ := signal.Body[0].(bool); start != sleeping {
						sleeping = start
						hooks.Emit(powerEvent(start, "logind"))
					}
				}
			case login + ".Manager.SessionNew":
				hooks.Emit(sessionEvent("A session started", "logind"))
			case login + ".Manager.SessionRemoved":
				hooks.Emit(sessionEvent("A session ended", "logind"))
			case login + ".Session.Lock":
				hooks.Emit(sessionEvent("Screen locked", "logind"))
			case login + ".Session.Unlock":
				hooks.Emit(sessionEvent("Screen unlocked", "logind"))
			}
		}
	}
}

func watchDevices(ctx context.Context, hooks Hooks) {
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, unix.NETLINK_KOBJECT_UEVENT)
	if err == nil {
		defer unix.Close(fd)
		err = unix.Bind(fd, &unix.SockaddrNetlink{Family: unix.AF_NETLINK, Groups: 1})
	}
	if err == nil {
		err = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &unix.Timeval{Sec: 1})
	}
	hooks.Report("devices", domain.StatusOf(err, "device changes"))
	if err != nil {
		return
	}
	names := map[string]string{}
	buffer := make([]byte, 64<<10)
	for ctx.Err() == nil {
		n, from, err := unix.Recvfrom(fd, buffer, 0)
		if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) || errors.Is(err, unix.ENOBUFS) {
			continue
		}
		if err != nil {
			hooks.Report("devices", domain.StatusOf(err, "device changes"))
			return
		}
		// Only the kernel, port 0, is trusted. Other senders could forge events.
		if sender, ok := from.(*unix.SockaddrNetlink); !ok || sender.Pid != 0 {
			continue
		}
		if event, ok := parseDevice(buffer[:n], names, func(path string) string {
			data, _ := os.ReadFile("/sys" + path + "/product")
			return string(data)
		}); ok {
			hooks.Emit(event)
		}
	}
}

func parseDevice(message []byte, names map[string]string, product func(string) string) (domain.Event, bool) {
	fields := map[string]string{}
	for _, part := range strings.Split(string(message), "\x00") {
		if key, value, ok := strings.Cut(part, "="); ok {
			fields[key] = value
		}
	}
	if fields["SUBSYSTEM"] != "usb" || fields["DEVTYPE"] != "usb_device" {
		return domain.Event{}, false
	}
	path := fields["DEVPATH"]
	verb := ""
	switch fields["ACTION"] {
	case "add":
		verb = "connected"
		name := short(product(path), 80)
		if name == "" {
			name = "USB device"
		}
		names[path] = name
	case "remove":
		verb = "disconnected"
	default:
		return domain.Event{}, false
	}
	name := names[path]
	if name == "" {
		name = "USB device"
	}
	if verb == "disconnected" {
		delete(names, path)
	}
	return domain.Event{Severity: domain.Info, Category: "Devices", Source: "kernel", Kind: "device", Title: name + " " + verb, Target: name}, true
}

func watchMemory(ctx context.Context, hooks Hooks) {
	_, err := os.ReadFile("/proc/pressure/memory")
	if err != nil {
		hooks.Report("memory", domain.Status{State: domain.Partial, Detail: "This kernel doesn't report memory pressure. Out-of-memory kills are still shown."})
	} else {
		hooks.Report("memory", domain.OK())
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	kills, known := oomKills()
	high := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if now, ok := oomKills(); ok {
			if known && now > kills {
				hooks.Emit(domain.Event{Severity: domain.Critical, Category: "Memory", Source: "kernel", Kind: "system", Title: "The system ran out of memory", Detail: "Processes ended by the kernel to free memory: " + strconv.FormatUint(now-kills, 10), Target: "Memory"})
			}
			kills, known = now, true
		}
		data, err := os.ReadFile("/proc/pressure/memory")
		if err != nil {
			continue
		}
		pressure := parsePressure(string(data))
		if !high && pressure >= 20 {
			high = true
			hooks.Emit(domain.Event{Severity: domain.Warning, Category: "Memory", Source: "kernel", Kind: "system", Title: "Memory pressure is high", Detail: "Programs waited for memory " + strconv.Itoa(int(pressure)) + "% of the last 10 seconds", Target: "Memory"})
		} else if high && pressure < 5 {
			high = false
		}
	}
}

func oomKills() (uint64, bool) {
	data, err := os.ReadFile("/proc/vmstat")
	if err != nil {
		return 0, false
	}
	for line := range strings.Lines(string(data)) {
		if value, ok := strings.CutPrefix(line, "oom_kill "); ok {
			count, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
			return count, err == nil
		}
	}
	return 0, false
}

func parsePressure(text string) float64 {
	_, rest, _ := strings.Cut(text, "some avg10=")
	value, _, _ := strings.Cut(rest, " ")
	pressure, _ := strconv.ParseFloat(value, 64)
	return pressure
}
