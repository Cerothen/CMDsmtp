//go:build darwin || freebsd

package neighbor

import (
	"net/netip"
	"syscall"

	"golang.org/x/net/route"
)

const flagLink = 0x400 // RTF_LLINFO, on FreeBSD RTF_LLDATA

func read() (map[netip.Addr]string, error) {
	b, err := route.FetchRIB(syscall.AF_UNSPEC, syscall.NET_RT_FLAGS, flagLink)
	if err != nil {
		return nil, err
	}
	list, err := route.ParseRIB(syscall.NET_RT_FLAGS, b)
	if err != nil {
		return nil, err
	}
	out := map[netip.Addr]string{}
	for _, m := range list {
		r, ok := m.(*route.RouteMessage)
		if !ok || len(r.Addrs) <= syscall.RTAX_GATEWAY {
			continue
		}
		link, ok := r.Addrs[syscall.RTAX_GATEWAY].(*route.LinkAddr)
		if !ok || !usable(link.Addr) {
			continue
		}
		switch a := r.Addrs[syscall.RTAX_DST].(type) {
		case *route.Inet4Addr:
			out[netip.AddrFrom4(a.IP)] = text(link.Addr)
		case *route.Inet6Addr:
			out[netip.AddrFrom16(a.IP)] = text(link.Addr)
		}
	}
	return out, nil
}
