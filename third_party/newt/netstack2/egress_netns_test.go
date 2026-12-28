//go:build linux

package netstack2

import (
	"context"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

// TestInternetOnlyNetns forwards real connections through a device that has a
// home network, its owner's private resources behind the owner's own tunnel,
// and that tunnel used as an exit node too (0.0.0.0/1 and 128.0.0.0/1). In
// internet-only mode a client reaches the internet, by the physical interface,
// and nothing else. The first run, without the mode, shows that each of the
// other places can be reached in this setup.
//
// It changes interfaces and routes, so it runs only in a throwaway network
// namespace:
//
//	NETNS_TEST=1 unshare -Urn go test ./netstack2 -run TestInternetOnlyNetns -v
func TestInternetOnlyNetns(t *testing.T) {
	if os.Getenv("NETNS_TEST") == "" {
		t.Skip()
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	device, err := netns.Get()
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("ip", args...).CombinedOutput(); err != nil {
			t.Fatalf("ip %v: %v %s", args, err, strings.TrimSpace(string(out)))
		}
	}
	// world makes a namespace behind the device's interface name, with
	// addresses that answer TCP and UDP on port 8080 with its label.
	world := func(name, label string, addrs ...string) {
		t.Helper()
		other, err := netns.New()
		if err != nil {
			t.Fatal(err)
		}
		if err := netns.Set(device); err != nil {
			t.Fatal(err)
		}
		run("link", "add", name, "type", "veth", "peer", "name", "peer0")
		peer, err := netlink.LinkByName("peer0")
		if err != nil {
			t.Fatal(err)
		}
		if err := netlink.LinkSetNsFd(peer, int(other)); err != nil {
			t.Fatal(err)
		}
		run("link", "set", name, "up")
		if err := netns.Set(other); err != nil {
			t.Fatal(err)
		}
		run("link", "set", "lo", "up")
		run("link", "set", "peer0", "up")
		for _, a := range addrs {
			run("addr", "add", a, "dev", "peer0")
		}
		run("route", "add", "default", "dev", "peer0")
		ln, err := net.Listen("tcp4", ":8080")
		if err != nil {
			t.Fatal(err)
		}
		pc, err := net.ListenPacket("udp4", ":8080")
		if err != nil {
			t.Fatal(err)
		}
		if err := netns.Set(device); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close(); pc.Close(); other.Close() })
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				io.WriteString(c, label)
				c.Close()
			}
		}()
		go func() {
			b := make([]byte, 64)
			for {
				_, from, err := pc.ReadFrom(b)
				if err != nil {
					return
				}
				pc.WriteTo([]byte(label), from)
			}
		}()
	}

	run("link", "set", "lo", "up")
	for name, value := range map[string]string{
		"ping_group_range": "0 0", // allow unprivileged pings
		// Loose, as systemd sets it: with the tunnel's two half-default
		// routes, a strict check drops the internet's answers on phys0.
		"conf/all/rp_filter": "2",
	} {
		if err := os.WriteFile("/proc/sys/net/ipv4/"+name, []byte(value), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	world("phys0", "physical", "192.168.50.1/24", "81.2.69.1/24", "8.8.8.8/32")
	world("tunnel0", "tunnel", "100.90.9.1/24", "10.10.9.1/32", "8.8.8.8/32")
	run("addr", "add", "192.168.50.2/24", "dev", "phys0")
	run("addr", "add", "81.2.69.2/24", "dev", "phys0")
	run("addr", "add", "100.90.9.2/24", "dev", "tunnel0")
	run("route", "add", "default", "via", "192.168.50.1", "dev", "phys0")
	run("route", "add", "0.0.0.0/1", "via", "100.90.9.1", "dev", "tunnel0")
	run("route", "add", "128.0.0.0/1", "via", "100.90.9.1", "dev", "tunnel0")
	own, err := net.Listen("tcp4", ":8080") // a service of the device itself
	if err != nil {
		t.Fatal(err)
	}
	defer own.Close()
	go func() {
		for {
			c, err := own.Accept()
			if err != nil {
				return
			}
			io.WriteString(c, "device")
			c.Close()
		}
	}()

	const refused = "refused"
	for _, tc := range []struct {
		name string
		only bool
		want map[string]string
	}{
		{"without the mode", false, map[string]string{
			"8.8.8.8": "tunnel", "10.10.9.1": "tunnel", "192.168.50.1": "physical",
			"81.2.69.1": "physical", "192.168.50.2": "device", "81.2.69.2": "device",
		}},
		{"internet only", true, map[string]string{
			"8.8.8.8": "physical", "10.10.9.1": refused, "192.168.50.1": refused,
			"81.2.69.1": refused, "192.168.50.2": refused, "81.2.69.2": refused,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := netip.MustParseAddr("100.90.0.2")
			nodeDev, node, err := CreateNetTUNWithOptions([]netip.Addr{netip.MustParseAddr("100.90.0.1")}, nil, 1280, NetTunOptions{
				EnableTCPProxy: true, EnableUDPProxy: true, EnableICMPProxy: true, InternetOnly: tc.only,
			})
			if err != nil {
				t.Fatal(err)
			}
			defer nodeDev.Close()
			clientDev, clientNet, err := CreateNetTUNWithOptions([]netip.Addr{client}, nil, 1280, NetTunOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer clientDev.Close()
			node.AddProxySubnetRule(SubnetRule{SourcePrefix: netip.PrefixFrom(client, 32), DestPrefix: netip.MustParsePrefix("0.0.0.0/0")})
			go link(clientDev, nodeDev, 0, nil)
			go link(nodeDev, clientDev, 0, nil)

			var wg sync.WaitGroup
			for ip, want := range tc.want {
				wg.Go(func() {
					addr := netip.AddrPortFrom(netip.MustParseAddr(ip), 8080)
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					got := refused
					if c, err := clientNet.DialContextTCPAddrPort(ctx, addr); err == nil {
						c.SetReadDeadline(time.Now().Add(3 * time.Second))
						if b, _ := io.ReadAll(c); len(b) > 0 {
							got = string(b)
						}
						c.Close()
					}
					cancel()
					if got != want {
						t.Errorf("TCP %s: %s, want %s", ip, got, want)
					}

					if want == "device" {
						return // its service is TCP only
					}
					got = refused
					u, err := clientNet.DialUDPAddrPort(netip.AddrPort{}, addr)
					if err != nil {
						t.Error(err)
						return
					}
					u.Write([]byte("hello"))
					u.SetReadDeadline(time.Now().Add(time.Second))
					b := make([]byte, 64)
					if n, err := u.Read(b); err == nil {
						got = string(b[:n])
					}
					u.Close()
					if got != want {
						t.Errorf("UDP %s: %s, want %s", ip, got, want)
					}
				})
			}
			wg.Wait()

			for ip, want := range tc.want {
				answered := pings(t, clientNet, client, netip.MustParseAddr(ip))
				if answered != (want != refused) {
					t.Errorf("ping %s: answered %t, want %t", ip, answered, want != refused)
				}
			}
			if !tc.only {
				return
			}
			// Both worlds answer a ping to 8.8.8.8, so see where each kind of
			// ping socket sends it.
			h := node.GetProxyHandler().icmpHandler
			for name, try := range map[string]func() bool{
				"raw":          func() bool { return h.tryRawICMP("8.8.8.8", 7, 1, []byte("ping"), false) },
				"unprivileged": func() bool { return h.tryUnprivilegedICMP("8.8.8.8", 7, 2, []byte("ping")) },
			} {
				phys, tunnel := sentBy(t, "phys0"), sentBy(t, "tunnel0")
				if !try() {
					t.Errorf("%s ping: no answer", name)
				}
				if sentBy(t, "phys0") == phys || sentBy(t, "tunnel0") != tunnel {
					t.Errorf("%s ping did not leave by the physical interface", name)
				}
			}
		})
	}
}

func pings(t *testing.T, from *Net, local, ip netip.Addr) bool {
	t.Helper()
	c, err := from.DialPingAddr(local, ip)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b, err := (&icmp.Message{Type: ipv4.ICMPTypeEcho, Body: &icmp.Echo{ID: 7, Seq: 1, Data: []byte("ping")}}).Marshal(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write(b); err != nil {
		t.Fatal(err)
	}
	c.SetReadDeadline(time.Now().Add(time.Second))
	_, err = c.Read(b)
	return err == nil
}

func sentBy(t *testing.T, name string) uint64 {
	t.Helper()
	link, err := netlink.LinkByName(name)
	if err != nil {
		t.Fatal(err)
	}
	return link.Attrs().Statistics.TxPackets
}
