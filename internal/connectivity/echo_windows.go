package connectivity

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/netip"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var icmpDLL = windows.NewLazySystemDLL("iphlpapi.dll")
var create4 = icmpDLL.NewProc("IcmpCreateFile")
var create6 = icmpDLL.NewProc("Icmp6CreateFile")
var closeICMP = icmpDLL.NewProc("IcmpCloseHandle")
var send4 = icmpDLL.NewProc("IcmpSendEcho")
var send6 = icmpDLL.NewProc("Icmp6SendEcho2")

// Echo uses Windows' native ICMP API; no subprocess or raw-socket privilege.
func Echo(ctx context.Context, a netip.Addr) Reply {
	if err := ctx.Err(); err != nil {
		return Reply{Err: err}
	}
	create := create4
	if a.Is6() {
		create = create6
	}
	h, _, err := create.Call()
	if h == 0 || h == ^uintptr(0) {
		return Reply{Err: fmt.Errorf("open ICMP: %v", err)}
	}
	defer closeICMP.Call(h)
	payload := []byte("NEXUS connectivity echo test.....")
	// Oversized, aligned storage accommodates both native reply structures,
	// returned payload, and the documented eight-byte ICMP error reserve.
	var storage [128]uint64
	buffer := unsafe.Slice((*byte)(unsafe.Pointer(&storage[0])), 1024)
	var n uintptr
	offset := 4
	if a.Is4() {
		ip := a.As4()
		n, _, err = send4.Call(h, uintptr(binary.LittleEndian.Uint32(ip[:])), uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0, uintptr(unsafe.Pointer(&storage[0])), 1024, 1000)
	} else {
		source := windows.RawSockaddrInet6{Family: windows.AF_INET6}
		destination := windows.RawSockaddrInet6{Family: windows.AF_INET6, Addr: a.As16()}
		n, _, err = send6.Call(h, 0, 0, 0, uintptr(unsafe.Pointer(&source)), uintptr(unsafe.Pointer(&destination)), uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0, uintptr(unsafe.Pointer(&storage[0])), 1024, 1000)
		runtime.KeepAlive(source)
		runtime.KeepAlive(destination)
		offset = 28 // IPV6_ADDRESS_EX: port, alignment, flowinfo, address, scope ID.
	}
	runtime.KeepAlive(payload)
	if ctx.Err() != nil {
		return Reply{Err: ctx.Err()}
	}
	if n == 0 {
		if err == windows.Errno(11010) {
			return Reply{Err: fmt.Errorf("request timed out")}
		}
		return Reply{Err: fmt.Errorf("ICMP: %v", err)}
	}
	status := binary.LittleEndian.Uint32(buffer[offset:])
	if status != 0 {
		return Reply{Err: fmt.Errorf("ICMP status %d (unreachable or rejected)", status)}
	}
	return Reply{RTT: time.Duration(binary.LittleEndian.Uint32(buffer[offset+4:])) * time.Millisecond}
}
