package netstack2

import (
	"net"
	"strings"

	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
)

// physicalInterface returns the interface of the IPv4 default route. The
// tunnel's exit node mode installs 0.0.0.0/1 and 128.0.0.0/1 instead of one.
func physicalInterface() (int, bool, error) {
	rib, err := route.FetchRIB(unix.AF_INET, route.RIBTypeRoute, 0)
	if err != nil {
		return 0, true, err
	}
	messages, err := route.ParseRIB(route.RIBTypeRoute, rib)
	if err != nil {
		return 0, true, err
	}
	for _, m := range messages {
		r, ok := m.(*route.RouteMessage)
		if !ok || r.Flags&unix.RTF_UP == 0 || r.Flags&unix.RTF_GATEWAY == 0 {
			continue
		}
		// A scoped route belongs to an interface that isn't the default one.
		if r.Flags&unix.RTF_IFSCOPE != 0 || !isDefaultRoute(r.Addrs) {
			continue
		}
		link, err := net.InterfaceByIndex(r.Index)
		if err != nil || link.Flags&net.FlagUp == 0 {
			continue
		}
		return r.Index, true, nil
	}
	return 0, true, nil
}

func isDefaultRoute(addrs []route.Addr) bool {
	if len(addrs) <= unix.RTAX_NETMASK {
		return false
	}
	dst, ok := addrs[unix.RTAX_DST].(*route.Inet4Addr)
	if !ok || dst.IP != [4]byte{} {
		return false
	}
	mask, ok := addrs[unix.RTAX_NETMASK].(*route.Inet4Addr)
	return !ok || mask.IP == [4]byte{}
}

// pinSocket sets IP_BOUND_IF (IPV6_BOUND_IF on an IPv6 socket).
func pinSocket(fd uintptr, network string, index int) error {
	if strings.HasSuffix(network, "6") {
		return unix.SetsockoptInt(int(fd), unix.IPPROTO_IPV6, unix.IPV6_BOUND_IF, index)
	}
	return unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, index)
}
