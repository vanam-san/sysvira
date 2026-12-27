package sockets

import (
	"context"
	"encoding/binary"
	"net/netip"
	"os"

	"golang.org/x/sys/unix"

	"github.com/vanam-san/sysvira/internal/domain"
)

const (
	diagByFamily  = 20 // SOCK_DIAG_BY_FAMILY
	diagInfo      = 2  // INET_DIAG_INFO
	diagHeader    = 72 // sizeof(struct inet_diag_msg)
	offsetAcked   = 120
	offsetReceive = 128
	// Connections that carry data. Listening and half-open ones don't.
	diagStates = 1<<1 | 1<<4 | 1<<5 | 1<<7 | 1<<8 | 1<<9 | 1<<11
)

// ReadTraffic asks the kernel for the byte counters of every TCP connection in
// this network namespace. It needs no special rights.
func ReadTraffic(ctx context.Context) (Traffic, domain.Status) {
	result := Traffic{}
	for _, family := range []uint8{unix.AF_INET, unix.AF_INET6} {
		if err := readFamily(ctx, family, result); err != nil {
			return nil, domain.StatusOf(err, "network traffic by app")
		}
	}
	return result, domain.OK()
}

func readFamily(ctx context.Context, family uint8, result Traffic) error {
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, unix.NETLINK_SOCK_DIAG)
	if err != nil {
		return os.NewSyscallError("socket", err)
	}
	defer unix.Close(fd)
	timeout := unix.Timeval{Sec: 3}
	if err := unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &timeout); err != nil {
		return os.NewSyscallError("setsockopt", err)
	}
	request := make([]byte, 16+56)
	binary.NativeEndian.PutUint32(request[0:], uint32(len(request)))
	binary.NativeEndian.PutUint16(request[4:], diagByFamily)
	binary.NativeEndian.PutUint16(request[6:], unix.NLM_F_REQUEST|unix.NLM_F_DUMP)
	request[16], request[17], request[18] = family, unix.IPPROTO_TCP, 1<<(diagInfo-1)
	binary.NativeEndian.PutUint32(request[20:], diagStates)
	if err := unix.Sendto(fd, request, 0, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
		return os.NewSyscallError("sendto", err)
	}
	buffer := make([]byte, 64<<10)
	for ctx.Err() == nil {
		n, _, err := unix.Recvfrom(fd, buffer, 0)
		if err != nil {
			return os.NewSyscallError("recvfrom", err)
		}
		done, err := parseDiag(buffer[:n], family, result)
		if done || err != nil {
			return err
		}
	}
	return ctx.Err()
}

func parseDiag(data []byte, family uint8, result Traffic) (done bool, err error) {
	for len(data) >= 16 {
		size := int(binary.NativeEndian.Uint32(data))
		if size < 16 || size > len(data) {
			return true, nil
		}
		body := data[16:size]
		switch binary.NativeEndian.Uint16(data[4:]) {
		case unix.NLMSG_DONE:
			return true, nil
		case unix.NLMSG_ERROR:
			if len(body) >= 4 {
				if code := int32(binary.NativeEndian.Uint32(body)); code != 0 {
					return true, unix.Errno(-code)
				}
			}
			return true, nil
		case diagByFamily:
			if len(body) >= diagHeader {
				addConnection(body, family, result)
			}
		}
		data = data[min((size+3)&^3, len(data)):]
	}
	return false, nil
}

func addConnection(body []byte, family uint8, result Traffic) {
	address := func(from int) netip.Addr {
		if family == unix.AF_INET {
			return netip.AddrFrom4([4]byte(body[from : from+4]))
		}
		return netip.AddrFrom16([16]byte(body[from : from+16])).Unmap()
	}
	id := Endpoints{
		netip.AddrPortFrom(address(8), binary.BigEndian.Uint16(body[4:])),
		netip.AddrPortFrom(address(24), binary.BigEndian.Uint16(body[6:])),
	}
	cookie := binary.NativeEndian.Uint64(body[44:])
	for rest := body[diagHeader:]; len(rest) >= 4; {
		size := int(binary.NativeEndian.Uint16(rest))
		if size < 4 || size > len(rest) {
			return
		}
		// Kernels before 4.1 send a shorter record without these counters.
		if info := rest[4:size]; binary.NativeEndian.Uint16(rest[2:]) == diagInfo && len(info) >= offsetReceive+8 {
			result[id] = Bytes{In: binary.NativeEndian.Uint64(info[offsetReceive:]), Out: binary.NativeEndian.Uint64(info[offsetAcked:]), Cookie: cookie}
			return
		}
		rest = rest[min((size+3)&^3, len(rest)):]
	}
}
