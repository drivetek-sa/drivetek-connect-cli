package netstack2

import (
	"encoding/binary"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

// IP_UNICAST_IF from ws2ipdef.h.
const ipUnicastIf = 31

// physicalInterface returns the interface of the 0.0.0.0/0 route with the
// lowest metric. The tunnel's exit node mode installs 0.0.0.0/1 and
// 128.0.0.0/1 instead of one.
func physicalInterface() (int, bool, error) {
	routes, err := winipcfg.GetIPForwardTable2(windows.AF_INET)
	if err != nil {
		return 0, true, err
	}
	var best, bestMetric uint32
	for i := range routes {
		r := &routes[i]
		if r.DestinationPrefix.PrefixLength != 0 {
			continue
		}
		iface, err := r.InterfaceLUID.IPInterface(windows.AF_INET)
		if err != nil || !iface.Connected {
			continue
		}
		if metric := r.Metric + iface.Metric; best == 0 || metric < bestMetric {
			best, bestMetric = r.InterfaceIndex, metric
		}
	}
	return int(best), true, nil
}

// pinSocket sets IP_UNICAST_IF, which takes the index in network byte order.
func pinSocket(fd uintptr, _ string, index int) error {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(index))
	return windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, ipUnicastIf, int(binary.NativeEndian.Uint32(b[:])))
}
