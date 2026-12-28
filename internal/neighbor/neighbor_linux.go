package neighbor

import (
	"encoding/binary"
	"net/netip"
	"syscall"
)

const (
	attrAddress = 1    // NDA_DST
	attrMAC     = 2    // NDA_LLADDR
	useless     = 0x21 // NUD_INCOMPLETE, NUD_FAILED
)

func read() (map[netip.Addr]string, error) {
	b, err := syscall.NetlinkRIB(syscall.RTM_GETNEIGH, syscall.AF_UNSPEC)
	if err != nil {
		return nil, err
	}
	list, err := syscall.ParseNetlinkMessage(b)
	if err != nil {
		return nil, err
	}
	out := map[netip.Addr]string{}
	for _, m := range list {
		// struct ndmsg: family, padding, interface, state, flags, type
		if m.Header.Type != syscall.RTM_NEWNEIGH || len(m.Data) < 12 || binary.NativeEndian.Uint16(m.Data[8:])&useless != 0 {
			continue
		}
		var ip netip.Addr
		var mac []byte
		for rest := m.Data[12:]; len(rest) >= 4; {
			n := int(binary.NativeEndian.Uint16(rest))
			if n < 4 || n > len(rest) {
				break
			}
			switch value := rest[4:n]; binary.NativeEndian.Uint16(rest[2:]) {
			case attrAddress:
				ip, _ = netip.AddrFromSlice(value)
			case attrMAC:
				mac = value
			}
			rest = rest[min((n+3)&^3, len(rest)):]
		}
		if ip.IsValid() && usable(mac) {
			out[ip.Unmap()] = text(mac)
		}
	}
	return out, nil
}
