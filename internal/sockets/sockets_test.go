package sockets

import (
	"context"
	"net"
	"os"
	"testing"
	"time"

	psnet "github.com/shirou/gopsutil/v4/net"

	"github.com/vanam-san/sysvira/internal/domain"
)

func TestNormalize(t *testing.T) {
	list := normalize([]psnet.ConnectionStat{
		{Type: 1, Status: "LISTEN", Laddr: psnet.Addr{IP: "::", Port: 80}, Pid: 5},
		{Type: 1, Status: "TIME_WAIT", Laddr: psnet.Addr{IP: "192.0.2.1", Port: 5000}, Raddr: psnet.Addr{IP: "198.51.100.1", Port: 443}},
		{Type: 2, Laddr: psnet.Addr{IP: "0.0.0.0", Port: 53}},
		{Type: 2, Laddr: psnet.Addr{IP: "0.0.0.0", Port: 53}},
	}, func(int32) (string, string) { return "web", "svc" })
	if len(list.Rows) != 3 || list.Rows[0].Protocol != "tcp6" || !list.Rows[0].Listening() || list.Rows[0].Process != "web" || list.Rows[1].State != "time wait" {
		t.Fatalf("unexpected rows: %+v", list.Rows)
	}
	if list.Status.State != domain.Partial {
		t.Fatalf("status = %s, want partial for the ownerless UDP socket", list.Status.State)
	}
}

func TestReadFindsListener(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := uint32(listener.Addr().(*net.TCPAddr).Port)
	for _, row := range Read(context.Background(), nil).Rows {
		if row.LocalPort == port && row.Listening() {
			if int(row.PID) != os.Getpid() {
				t.Fatalf("listener owner = %d, want %d", row.PID, os.Getpid())
			}
			return
		}
	}
	t.Fatal("the listening socket is missing")
}

func TestHistoryTracksOpenAndClosed(t *testing.T) {
	var h History
	a := Socket{Protocol: "tcp", LocalPort: 1, RemoteIP: "192.0.2.1", RemotePort: 2}
	b := Socket{Protocol: "tcp", LocalPort: 3, RemoteIP: "192.0.2.1", RemotePort: 4}
	h.Update([]Socket{a}, time.UnixMilli(1000))
	rows := []Socket{b}
	h.Update(rows, time.UnixMilli(2000))
	if rows[0].FirstSeen != 2000 {
		t.Fatalf("FirstSeen = %d", rows[0].FirstSeen)
	}
	if closed := h.Closed(); len(closed) != 1 || closed[0].LocalPort != 1 || closed[0].LastSeen != 2000 {
		t.Fatalf("unexpected closed connections: %+v", closed)
	}
}
