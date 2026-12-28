package netstack2

import (
	"encoding/binary"
	"net"
	"runtime"
	"strings"

	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

// physicalInterface returns the interface of the main table's best literal
// default route. The tunnel's exit node mode installs 0.0.0.0/1 and
// 128.0.0.0/1 instead of one, so this finds the way out below it.
//
// On Android the VPN service keeps the app's own sockets out of the tunnel,
// and apps may not read routes.
func physicalInterface() (int, bool, error) {
	if runtime.GOOS == "android" {
		return 0, false, nil
	}
	routes, err := netlink.RouteList(nil, netlink.FAMILY_V4)
	if err != nil {
		return 0, true, err
	}
	best, bestPriority := 0, 0
	for _, r := range routes {
		if r.Type != unix.RTN_UNICAST {
			continue
		}
		if r.Dst != nil {
			if ones, _ := r.Dst.Mask.Size(); ones != 0 {
				continue
			}
		}
		index := r.LinkIndex
		if index == 0 && len(r.MultiPath) > 0 {
			index = r.MultiPath[0].LinkIndex
		}
		if index == 0 {
			continue
		}
		link, err := netlink.LinkByIndex(index)
		if err != nil || link.Attrs().Flags&net.FlagUp == 0 {
			continue
		}
		if best == 0 || r.Priority < bestPriority {
			best, bestPriority = index, r.Priority
		}
	}
	return best, true, nil
}

// pinSocket makes UDP and ping sockets send through the interface with
// IP_UNICAST_IF, which needs no capability. Older kernels accept that option on
// a socket that connects and then ignore it, so TCP is bound to the device
// (kernels before 5.7 want CAP_NET_RAW for it).
func pinSocket(fd uintptr, network string, index int) error {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(index))
	value := int(binary.NativeEndian.Uint32(b[:]))
	if strings.HasPrefix(network, "tcp") {
		link, err := net.InterfaceByIndex(index)
		if err != nil {
			return err
		}
		return unix.SetsockoptString(int(fd), unix.SOL_SOCKET, unix.SO_BINDTODEVICE, link.Name)
	}
	return unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_UNICAST_IF, value)
}
