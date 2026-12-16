//go:build darwin

package probe

import (
	"net"
	"net/netip"
	"syscall"

	"golang.org/x/net/route"
)

func detectPhysicalInterface() (*net.Interface, bool) {
	rib, err := route.FetchRIB(syscall.AF_UNSPEC, route.RIBTypeRoute, 0)
	if err != nil {
		return nil, false
	}
	messages, err := route.ParseRIB(route.RIBTypeRoute, rib)
	if err != nil {
		return nil, false
	}
	for _, rawMessage := range messages {
		msg, ok := rawMessage.(*route.RouteMessage)
		if !ok || len(msg.Addrs) <= syscall.RTAX_NETMASK {
			continue
		}
		dst, ok := msg.Addrs[syscall.RTAX_DST].(*route.Inet4Addr)
		if !ok || dst.IP != netip.IPv4Unspecified().As4() {
			continue
		}
		mask, ok := msg.Addrs[syscall.RTAX_NETMASK].(*route.Inet4Addr)
		if !ok {
			continue
		}
		ones, _ := net.IPMask(mask.IP[:]).Size()
		if ones != 0 {
			continue
		}
		if msg.Flags&syscall.RTF_UP == 0 || msg.Flags&syscall.RTF_GATEWAY == 0 {
			continue
		}
		iface, err := net.InterfaceByIndex(msg.Index)
		if err != nil {
			continue
		}
		return iface, true
	}
	return nil, false
}
