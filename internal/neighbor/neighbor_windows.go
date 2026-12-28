package neighbor

import (
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi = windows.NewLazySystemDLL("iphlpapi.dll")
	getTable = iphlpapi.NewProc("GetIpNetTable2")
	freeable = iphlpapi.NewProc("FreeMibTable")
)

// row is MIB_IPNET_ROW2.
type row struct {
	address   windows.RawSockaddrInet6 // holds an IPv4 address as well
	index     uint32
	luid      uint64
	mac       [32]byte
	macLength uint32
	state     uint32
	flags     uint32
	reachable uint32
}

const incomplete = 1 // NlnsIncomplete; NlnsUnreachable is 0

func read() (map[netip.Addr]string, error) {
	if err := getTable.Find(); err != nil {
		return nil, err
	}
	var table *struct {
		n    uint32
		_    uint32
		rows [1 << 16]row
	}
	if code, _, _ := getTable.Call(windows.AF_UNSPEC, uintptr(unsafe.Pointer(&table))); code != 0 {
		return nil, windows.Errno(code)
	}
	defer freeable.Call(uintptr(unsafe.Pointer(table)))
	out := map[netip.Addr]string{}
	for i := range min(int(table.n), len(table.rows)) {
		r := &table.rows[i]
		if r.state <= incomplete || r.macLength != 6 || !usable(r.mac[:6]) {
			continue
		}
		switch r.address.Family {
		case windows.AF_INET:
			out[netip.AddrFrom4((*windows.RawSockaddrInet4)(unsafe.Pointer(&r.address)).Addr)] = text(r.mac[:6])
		case windows.AF_INET6:
			out[netip.AddrFrom16(r.address.Addr)] = text(r.mac[:6])
		}
	}
	return out, nil
}
