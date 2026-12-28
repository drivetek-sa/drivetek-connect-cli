package netstack2

// Drivetek: internet-only mode, for a device that offers itself as an exit
// node. Not in upstream; see ../DRIVETEK-PATCH.md.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"sync"
	"syscall"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

var (
	// errNotInternet is why internet-only mode refuses a destination.
	errNotInternet = errors.New("not a public internet address")
	// errNoInterface means there is no way out except, possibly, a tunnel.
	errNoInterface = errors.New("no interface with a default route")
)

// blockedPrefixes are the ranges that never belong to the public internet, or
// that lead back into a private network through a translation. Everything
// outside 2000::/3 is refused for IPv6, so only the exceptions in it are here.
var blockedPrefixes = parsePrefixes(
	"0.0.0.0/8",       // this network
	"10.0.0.0/8",      // private
	"100.64.0.0/10",   // shared address space; the tunnel's own addresses
	"127.0.0.0/8",     // loopback
	"169.254.0.0/16",  // link-local, cloud metadata services
	"172.16.0.0/12",   // private
	"192.0.0.0/24",    // IETF protocol assignments
	"192.0.2.0/24",    // documentation
	"192.88.99.0/24",  // 6to4 relays
	"192.168.0.0/16",  // private
	"198.18.0.0/15",   // benchmarks
	"198.51.100.0/24", // documentation
	"203.0.113.0/24",  // documentation
	"224.0.0.0/4",     // multicast
	"240.0.0.0/4",     // reserved, broadcast

	"2001::/23",     // IETF protocol assignments, Teredo
	"2001:db8::/32", // documentation
	"2002::/16",     // 6to4, carries an IPv4 address
	"3fff::/20",     // documentation
)

var globalUnicast6 = netip.MustParsePrefix("2000::/3")

func parsePrefixes(list ...string) []netip.Prefix {
	prefixes := make([]netip.Prefix, len(list))
	for i, s := range list {
		prefixes[i] = netip.MustParsePrefix(s)
	}
	return prefixes
}

// internetEgress decides what the proxy may reach when it only serves the
// internet, and sends it out of the physical interface so it never enters a
// tunnel of the device itself.
type internetEgress struct {
	// localPrefixes returns the networks the device's interfaces are on.
	localPrefixes func() ([]netip.Prefix, error)
	// defaultInterface returns the interface internet traffic leaves by, or
	// needed == false where the system keeps the app's sockets out of its
	// own tunnel.
	defaultInterface func() (index int, needed bool, err error)

	mu       sync.Mutex
	at       time.Time
	prefixes []netip.Prefix
	index    int
	pin      bool
	err      error
}

// egressCacheTTL bounds how long a change of network goes unnoticed. The
// ranges in blockedPrefixes don't depend on it.
const egressCacheTTL = 2 * time.Second

func newInternetEgress() *internetEgress {
	return &internetEgress{
		localPrefixes:    interfacePrefixes,
		defaultInterface: physicalInterface,
	}
}

func interfacePrefixes() ([]netip.Prefix, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		if runtime.GOOS == "android" {
			// Apps may not list interfaces there; the fixed ranges still hold.
			return nil, nil
		}
		return nil, err
	}
	prefixes := make([]netip.Prefix, 0, len(addrs))
	for _, a := range addrs {
		ipNet, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		addr, ok := netip.AddrFromSlice(ipNet.IP)
		if !ok {
			continue
		}
		addr = addr.Unmap()
		ones, _ := ipNet.Mask.Size()
		if ones == 0 {
			ones = addr.BitLen()
		}
		prefixes = append(prefixes, netip.PrefixFrom(addr, ones).Masked())
	}
	return prefixes, nil
}

// state returns the device's networks and the interface to use, at most
// egressCacheTTL old.
func (e *internetEgress) state() (prefixes []netip.Prefix, index int, pin bool, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.at.IsZero() || time.Since(e.at) > egressCacheTTL {
		e.prefixes, e.err = e.localPrefixes()
		if e.err == nil {
			e.index, e.pin, e.err = e.defaultInterface()
		}
		if e.err == nil && e.pin && e.index == 0 {
			e.err = errNoInterface
		}
		e.at = time.Now()
	}
	return e.prefixes, e.index, e.pin, e.err
}

// check returns nil only for a public address that is not the device's own and
// not on a network it is attached to.
func (e *internetEgress) check(addr netip.Addr) error {
	addr = addr.Unmap().WithZone("")
	if !addr.IsValid() || (addr.Is6() && !globalUnicast6.Contains(addr)) {
		return errNotInternet
	}
	for _, p := range blockedPrefixes {
		if p.Contains(addr) {
			return errNotInternet
		}
	}
	prefixes, _, _, err := e.state()
	if err != nil {
		return err
	}
	for _, p := range prefixes {
		if p.Contains(addr) {
			return errNotInternet
		}
	}
	return nil
}

func (e *internetEgress) checkString(ip string) error {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return errNotInternet
	}
	return e.check(addr)
}

// pinConn makes the socket leave through the physical interface.
func (e *internetEgress) pinConn(network string, c syscall.RawConn) error {
	_, index, pin, err := e.state()
	if err != nil || !pin {
		return err
	}
	var sockErr error
	if err := c.Control(func(fd uintptr) {
		sockErr = pinSocket(fd, network, index)
	}); err != nil {
		return err
	}
	if sockErr != nil {
		return fmt.Errorf("binding to the physical interface: %w", sockErr)
	}
	return nil
}

// dialer checks the address it connects to, after any name lookup.
func (e *internetEgress) dialer() *net.Dialer {
	return &net.Dialer{Control: func(network, address string, c syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return errNotInternet
		}
		if err := e.check(ap.Addr()); err != nil {
			return err
		}
		return e.pinConn(network, c)
	}}
}

func (e *internetEgress) listen(network, address string) (net.PacketConn, error) {
	lc := net.ListenConfig{Control: func(network, _ string, c syscall.RawConn) error {
		return e.pinConn(network, c)
	}}
	return lc.ListenPacket(context.Background(), network, address)
}

// listenUDP opens the socket of one UDP session. It is IPv4 only, as the proxy
// is.
func (e *internetEgress) listenUDP() (net.PacketConn, error) {
	return e.listen("udp4", "0.0.0.0:0")
}

// listenICMP opens a ping socket: a raw one where the process may, or the
// unprivileged kind, which can't be bound before it exists and so names the
// interface in every packet.
func (e *internetEgress) listenICMP(raw bool) (net.PacketConn, error) {
	if raw {
		return e.listen("ip4:icmp", "0.0.0.0")
	}
	_, index, pin, err := e.state()
	if err != nil {
		return nil, err
	}
	conn, err := icmp.ListenPacket("udp4", "0.0.0.0")
	if err != nil {
		return nil, err
	}
	if !pin {
		return conn, nil
	}
	return &interfacePingConn{PacketConn: conn, p4: conn.IPv4PacketConn(), index: index}, nil
}

type interfacePingConn struct {
	*icmp.PacketConn
	p4    *ipv4.PacketConn
	index int
}

func (c *interfacePingConn) WriteTo(b []byte, dst net.Addr) (int, error) {
	return c.p4.WriteTo(b, &ipv4.ControlMessage{IfIndex: c.index}, dst)
}

// allowsRule says whether internet-only mode takes a rule from the server. A
// rule that sends traffic somewhere other than the address the client asked
// for, or that has the device answer HTTP itself, is for a site connector.
func (e *internetEgress) allowsRule(rule SubnetRule) bool {
	return rule.RewriteTo == "" && rule.Protocol == "" && len(rule.HTTPTargets) == 0
}
