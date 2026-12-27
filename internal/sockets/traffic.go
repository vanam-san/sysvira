package sockets

import (
	"net/netip"
	"time"
)

// Endpoints identifies a TCP connection. Mapped IPv4 addresses are unwrapped.
type Endpoints struct{ Local, Remote netip.AddrPort }

// Bytes counts a connection's traffic since it opened, or since counting began.
type Bytes struct {
	In, Out uint64
	// Cookie tells apart two connections that used the same endpoints.
	Cookie uint64
}

// Traffic holds byte counters for each open TCP connection. The systems don't
// count UDP, or connections in another network namespace such as a container.
type Traffic map[Endpoints]Bytes

// Endpoints parses the addresses of a connection.
func (s Socket) Endpoints() (Endpoints, bool) {
	local, err := netip.ParseAddr(s.LocalIP)
	if err != nil {
		return Endpoints{}, false
	}
	remote, err := netip.ParseAddr(s.RemoteIP)
	if err != nil {
		return Endpoints{}, false
	}
	return Endpoints{netip.AddrPortFrom(local.Unmap().WithZone(""), uint16(s.LocalPort)), netip.AddrPortFrom(remote.Unmap().WithZone(""), uint16(s.RemotePort))}, true
}

// Local reports whether traffic stays on this computer.
func (s Socket) Local() bool {
	at, ok := s.Endpoints()
	return ok && (at.Remote.Addr().IsLoopback() || at.Remote.Addr() == at.Local.Addr())
}

// Meter turns byte counters into rates.
type Meter struct {
	before Traffic
	at     time.Time
}

// Update fills Down and Up on every row that has a counter. The first call is
// a baseline.
func (m *Meter) Update(rows []Socket, now Traffic, at time.Time) {
	elapsed := at.Sub(m.at).Seconds()
	if m.before != nil && elapsed > 0 {
		for i := range rows {
			id, ok := rows[i].Endpoints()
			if !ok {
				continue
			}
			count, ok := now[id]
			if !ok {
				continue
			}
			// A connection that wasn't there before counts from zero.
			before := m.before[id]
			if before.Cookie != count.Cookie || before.In > count.In || before.Out > count.Out {
				before = Bytes{}
			}
			down, up := float64(count.In-before.In)/elapsed, float64(count.Out-before.Out)/elapsed
			rows[i].Down, rows[i].Up = &down, &up
		}
	}
	m.before, m.at = now, at
}
