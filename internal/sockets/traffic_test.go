package sockets

import (
	"context"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/vanam-san/sysvira/internal/domain"
)

func TestMeter(t *testing.T) {
	at := time.Unix(100, 0)
	id := Endpoints{netip.MustParseAddrPort("192.0.2.1:1000"), netip.MustParseAddrPort("198.51.100.1:443")}
	row := func() []Socket {
		return []Socket{{LocalIP: "::ffff:192.0.2.1", LocalPort: 1000, RemoteIP: "198.51.100.1", RemotePort: 443}, {LocalIP: "0.0.0.0", LocalPort: 80}}
	}
	var m Meter
	first := row()
	m.Update(first, Traffic{id: {In: 5000, Out: 10, Cookie: 1}}, at)
	if first[0].Down != nil {
		t.Fatal("the first reading isn't a rate")
	}
	second := row()
	m.Update(second, Traffic{id: {In: 7000, Out: 30, Cookie: 1}}, at.Add(2*time.Second))
	if second[0].Down == nil || *second[0].Down != 1000 || *second[0].Up != 10 || second[1].Down != nil {
		t.Fatalf("unexpected rates: %+v", second)
	}
	// The same endpoints with a new cookie are a new connection.
	third := row()
	m.Update(third, Traffic{id: {In: 9000, Out: 30, Cookie: 2}}, at.Add(4*time.Second))
	if *third[0].Down != 4500 {
		t.Fatalf("down = %v", *third[0].Down)
	}
}

func TestReadTrafficCountsRealBytes(t *testing.T) {
	for _, network := range []string{"tcp4", "tcp6"} {
		t.Run(network, func(t *testing.T) {
			listener, err := net.Listen(network, map[string]string{"tcp4": "127.0.0.1:0", "tcp6": "[::1]:0"}[network])
			if err != nil {
				t.Skip("no ", network)
			}
			defer listener.Close()
			client, err := net.Dial(network, listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			server, err := listener.Accept()
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			id := Endpoints{client.LocalAddr().(*net.TCPAddr).AddrPort(), client.RemoteAddr().(*net.TCPAddr).AddrPort()}
			before, status := ReadTraffic(context.Background())
			if status.State == domain.Permission {
				t.Skip(status.Detail)
			}
			if status.State != domain.Available {
				t.Fatalf("status: %+v", status)
			}
			const size = 1 << 20
			go func() { _, _ = client.Write(make([]byte, size)) }()
			if _, err := io.CopyN(io.Discard, server, size); err != nil {
				t.Fatal(err)
			}
			if _, err := server.Write(make([]byte, 5000)); err != nil {
				t.Fatal(err)
			}
			if _, err := io.CopyN(io.Discard, client, 5000); err != nil {
				t.Fatal(err)
			}
			var out, in uint64
			for range 20 {
				now, _ := ReadTraffic(context.Background())
				if out, in = now[id].Out-before[id].Out, now[id].In-before[id].In; out >= size && in >= 5000 {
					break
				}
				time.Sleep(50 * time.Millisecond)
			}
			if out != size || in != 5000 {
				t.Fatalf("counted %d out and %d in, want %d and 5000", out, in, size)
			}
		})
	}
}
