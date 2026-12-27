package apps

import (
	"testing"

	"github.com/vanam-san/sysvira/internal/domain"
	"github.com/vanam-san/sysvira/internal/monitor"
	"github.com/vanam-san/sysvira/internal/sockets"
)

func TestName(t *testing.T) {
	for given, want := range map[string]string{
		"chrome.exe": "chrome", "postgres: writer": "postgres", "kworker/3:1-events": "kworker", "nginx": "nginx",
		"Code.EXE": "Code", "": "unavailable", "sshd: sam [priv]": "sshd", "System": "System",
	} {
		if got := Name(given); got != want {
			t.Errorf("Name(%q) = %q, want %q", given, got, want)
		}
	}
}

func TestGroupAndTop(t *testing.T) {
	process := func(pid int32, name string, cpu float64, memory uint64) monitor.Process {
		return monitor.Process{PID: pid, Name: name, CPU: cpu, CPUAvailable: true, Bytes: memory, MemoryAvailable: true}
	}
	rows := []monitor.Process{process(1, "node", 100, 10), process(2, "node", 60, 10), process(3, "nginx", 40, 5), process(4, "idle", 4, 1), {PID: 5, Name: "locked"}}
	connection := func(pid int32, remote string, down float64) sockets.Socket {
		return sockets.Socket{Protocol: "tcp", LocalIP: "192.0.2.1", LocalPort: 5, RemoteIP: remote, RemotePort: 443, State: "established", PID: pid, Down: &down, Up: domain.Ptr(0.0)}
	}
	list := Group(rows, 4, []sockets.Socket{connection(1, "198.51.100.1", 70), connection(1, "127.0.0.1", 999), connection(3, "198.51.100.2", 20)}, true)
	top := Top(list, Totals{CPU: domain.Ptr(60.0), Memory: domain.Ptr(20.0), Network: domain.Ptr(100.0)}, 1)
	if len(top) != 2 || top[0].Name != "node" || top[1].Name != Other {
		t.Fatalf("unexpected apps: %+v", top)
	}
	if node := top[0]; *node.CPU != 40 || *node.Network != 70 || node.Connections != 2 || node.Processes != 2 || node.Disk != nil {
		t.Fatalf("unexpected node: %+v", node)
	}
	if other := top[1]; *other.CPU != 20 || *other.Memory != 0 || *other.Network != 30 || other.Processes != 3 || other.Disk != nil {
		t.Fatalf("unexpected rest: %+v", other)
	}
	if list := Group(rows, 4, nil, false); list[0].Network != nil {
		t.Fatal("traffic that isn't measured must be missing, not zero")
	}
}
