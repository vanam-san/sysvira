// Package sockets lists local TCP and UDP sockets and their owners.
package sockets

import (
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	psnet "github.com/shirou/gopsutil/v4/net"

	"github.com/vanam-san/sysvira/internal/domain"
)

type Socket struct {
	Protocol   string `json:"protocol"` // tcp, tcp6, udp or udp6
	LocalIP    string `json:"localIP"`
	LocalPort  uint32 `json:"localPort"`
	RemoteIP   string `json:"remoteIP"`
	RemotePort uint32 `json:"remotePort"`
	State      string `json:"state"`
	PID        int32  `json:"pid"`
	Process    string `json:"process"`
	User       string `json:"user"`
	FirstSeen  int64  `json:"firstSeen"`
	// Down and Up are bytes a second, or nil when the system doesn't say.
	Down *float64 `json:"down"`
	Up   *float64 `json:"up"`
}

func (s Socket) Listening() bool { return s.State == "listening" }

// Key identifies a socket across refreshes.
func (s Socket) Key() string {
	return s.Protocol + "|" + net.JoinHostPort(s.LocalIP, strconv.Itoa(int(s.LocalPort))) + "|" + net.JoinHostPort(s.RemoteIP, strconv.Itoa(int(s.RemotePort))) + "|" + strconv.Itoa(int(s.PID))
}

type List struct {
	Rows   []Socket      `json:"rows"`
	Status domain.Status `json:"status"`
}

// Owner supplies a process's name and user for a PID.
type Owner func(pid int32) (name, user string)

func Read(ctx context.Context, owner Owner) List {
	connections, err := psnet.ConnectionsWithContext(ctx, "inet")
	if err != nil {
		return List{Rows: []Socket{}, Status: domain.StatusOf(err, "network connections")}
	}
	return normalize(connections, owner)
}

func normalize(connections []psnet.ConnectionStat, owner Owner) List {
	result := List{Rows: make([]Socket, 0, len(connections)), Status: domain.OK()}
	seen := make(map[string]bool, len(connections))
	missing := 0
	for _, c := range connections {
		row := Socket{LocalIP: c.Laddr.IP, LocalPort: c.Laddr.Port, RemoteIP: c.Raddr.IP, RemotePort: c.Raddr.Port, PID: c.Pid}
		// SOCK_DGRAM is 2 on both supported systems.
		if c.Type == 2 {
			row.Protocol, row.State = "udp", "open"
		} else {
			row.Protocol = "tcp"
			row.State = strings.ToLower(strings.ReplaceAll(c.Status, "_", " "))
			if row.State == "listen" {
				row.State = "listening"
			}
		}
		if strings.Contains(c.Laddr.IP, ":") {
			row.Protocol += "6"
		}
		if row.RemotePort == 0 {
			row.RemoteIP = ""
		}
		if c.Pid > 0 && owner != nil {
			row.Process, row.User = owner(c.Pid)
		}
		// The kernel keeps closing sockets without an owner, so those aren't gaps.
		if c.Pid == 0 && !strings.Contains(row.State, "wait") {
			missing++
		}
		if key := row.Key(); !seen[key] {
			seen[key] = true
			result.Rows = append(result.Rows, row)
		}
	}
	if missing > 0 {
		result.Status = domain.Status{State: domain.Partial, Detail: "Some sockets belong to other accounts, so their process isn't shown."}
	}
	return result
}

// Closed is a connection that has ended.
type Closed struct {
	Socket
	LastSeen int64 `json:"lastSeen"`
}

const maxClosed = 500

// History remembers when sockets appeared and keeps recently closed ones.
type History struct {
	mu     sync.Mutex
	live   map[string]Socket
	closed []Closed
}

func (h *History) Update(rows []Socket, now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	at := now.UnixMilli()
	next := make(map[string]Socket, len(rows))
	first := h.live == nil
	for i := range rows {
		key := rows[i].Key()
		if known, ok := h.live[key]; ok {
			rows[i].FirstSeen = known.FirstSeen
		} else if !first {
			rows[i].FirstSeen = at
		}
		next[key] = rows[i]
	}
	for key, row := range h.live {
		if _, ok := next[key]; !ok && row.RemoteIP != "" {
			h.closed = append(h.closed, Closed{row, at})
		}
	}
	if extra := len(h.closed) - maxClosed; extra > 0 {
		h.closed = append([]Closed(nil), h.closed[extra:]...)
	}
	h.live = next
}

// Closed returns ended connections, newest first.
func (h *History) Closed() []Closed {
	h.mu.Lock()
	defer h.mu.Unlock()
	result := make([]Closed, len(h.closed))
	for i, row := range h.closed {
		result[len(result)-1-i] = row
	}
	return result
}

// Resolver looks up host names with a cache. It is used only after the user
// turns lookups on, because every query leaves the computer.
type Resolver struct {
	mu    sync.Mutex
	names map[string]string
}

func (r *Resolver) Lookup(ctx context.Context, addresses []string) map[string]string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	result := map[string]string{}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	var out sync.Mutex
	for _, address := range addresses[:min(len(addresses), 200)] {
		ip := net.ParseIP(address)
		if ip == nil || ip.IsUnspecified() || ip.IsLoopback() {
			continue
		}
		r.mu.Lock()
		name, ok := r.names[address]
		r.mu.Unlock()
		if ok {
			out.Lock()
			result[address] = name
			out.Unlock()
			continue
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			names, err := net.DefaultResolver.LookupAddr(ctx, address)
			if ctx.Err() != nil {
				return
			}
			name := ""
			if err == nil && len(names) > 0 {
				name = domain.Clean(strings.TrimSuffix(names[0], "."))
			}
			r.mu.Lock()
			if r.names == nil || len(r.names) > 5000 {
				r.names = map[string]string{}
			}
			r.names[address] = name
			r.mu.Unlock()
			out.Lock()
			result[address] = name
			out.Unlock()
		})
	}
	wg.Wait()
	return result
}
