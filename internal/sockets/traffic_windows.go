package sockets

import (
	"context"
	"encoding/binary"
	"net/netip"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/vanam-san/sysvira/internal/domain"
)

var (
	iphlpapi    = windows.NewLazySystemDLL("iphlpapi.dll")
	getTable    = iphlpapi.NewProc("GetExtendedTcpTable")
	setStats    = iphlpapi.NewProc("SetPerTcpConnectionEStats")
	getStats    = iphlpapi.NewProc("GetPerTcpConnectionEStats")
	setStats6   = iphlpapi.NewProc("SetPerTcp6ConnectionEStats")
	getStats6   = iphlpapi.NewProc("GetPerTcp6ConnectionEStats")
	counting    = map[Endpoints]uint64{}
	countingID  uint64
	countingMu  sync.Mutex
	errNoRights = windows.ERROR_ACCESS_DENIED
)

const (
	tableConnections = 4 // TCP_TABLE_OWNER_PID_CONNECTIONS
	statsData        = 1 // TcpConnectionEstatsData
	statsSize        = 96
	statsAcked       = 9  // ThruBytesAcked, without data that was sent again
	statsReceived    = 11 // ThruBytesReceived
	stateEstablished = 5
)

// ReadTraffic reads each TCP connection's byte counters. Windows counts only
// after an administrator turns counting on for a connection, which is the one
// setting Sysvira changes. It lasts until the connection closes.
func ReadTraffic(ctx context.Context) (Traffic, domain.Status) {
	countingMu.Lock()
	defer countingMu.Unlock()
	result := Traffic{}
	seen := make(map[Endpoints]uint64, len(counting))
	for _, family := range []uint32{windows.AF_INET, windows.AF_INET6} {
		table, err := connections(family)
		if err != nil {
			return nil, domain.StatusOf(err, "network traffic by app")
		}
		rowSize := map[uint32]int{windows.AF_INET: 24, windows.AF_INET6: 56}[family]
		for i := range int(binary.LittleEndian.Uint32(table)) {
			if ctx.Err() != nil {
				return nil, domain.StatusOf(ctx.Err(), "network traffic by app")
			}
			from := 4 + i*rowSize
			if from+rowSize > len(table) {
				break
			}
			id, row, state := connection(table[from:from+rowSize], family)
			if state != stateEstablished {
				continue
			}
			set, get := setStats, getStats
			if family == windows.AF_INET6 {
				set, get = setStats6, getStats6
			}
			cookie, on := counting[id]
			if !on {
				enable := byte(1)
				code, _, _ := set.Call(uintptr(unsafe.Pointer(&row[0])), statsData, uintptr(unsafe.Pointer(&enable)), 0, 1, 0)
				if windows.Errno(code) == errNoRights {
					return nil, domain.Status{State: domain.Permission, Detail: "Windows shows network traffic by app only to administrators."}
				}
				if code != 0 {
					continue // The connection closed in the meantime.
				}
				countingID++
				cookie = countingID
			}
			seen[id] = cookie
			var data [statsSize / 8]uint64
			code, _, _ := get.Call(uintptr(unsafe.Pointer(&row[0])), statsData, 0, 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(&data[0])), 0, statsSize)
			if code == 0 {
				result[id] = Bytes{Out: data[statsAcked], In: data[statsReceived], Cookie: cookie}
			}
		}
	}
	counting = seen
	return result, domain.OK()
}

func connections(family uint32) ([]byte, error) {
	size := uint32(32 << 10)
	for range 5 {
		buffer := make([]byte, size)
		code, _, _ := getTable.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)), 0, uintptr(family), tableConnections, 0)
		if code == 0 {
			return buffer, nil
		}
		if windows.Errno(code) != windows.ERROR_INSUFFICIENT_BUFFER {
			return nil, windows.Errno(code)
		}
		size += 8 << 10
	}
	return nil, windows.ERROR_INSUFFICIENT_BUFFER
}

// connection reads one table row and rebuilds it in the layout that the
// counter functions expect.
func connection(raw []byte, family uint32) (Endpoints, []uint32, uint32) {
	port := func(at int) uint16 { return binary.BigEndian.Uint16(raw[at:]) }
	word := func(at int) uint32 { return binary.LittleEndian.Uint32(raw[at:]) }
	if family == windows.AF_INET {
		id := Endpoints{netip.AddrPortFrom(netip.AddrFrom4([4]byte(raw[4:8])), port(8)), netip.AddrPortFrom(netip.AddrFrom4([4]byte(raw[12:16])), port(16))}
		return id, []uint32{word(0), word(4), word(8), word(12), word(16)}, word(0)
	}
	id := Endpoints{netip.AddrPortFrom(netip.AddrFrom16([16]byte(raw[0:16])).Unmap(), port(20)), netip.AddrPortFrom(netip.AddrFrom16([16]byte(raw[24:40])).Unmap(), port(44))}
	row := []uint32{word(48)}
	for at := 0; at < 48; at += 4 {
		row = append(row, word(at))
	}
	return id, row, word(48)
}
