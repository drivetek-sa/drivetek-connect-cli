package netstack2

import (
	"errors"
	"net/netip"
	"testing"
)

func testEgress(prefixes []netip.Prefix, index int, pin bool, err error) *internetEgress {
	return &internetEgress{
		localPrefixes:    func() ([]netip.Prefix, error) { return prefixes, err },
		defaultInterface: func() (int, bool, error) { return index, pin, nil },
	}
}

func TestInternetEgressCheck(t *testing.T) {
	// 81.2.69.0/24 stands for a public network the device is on, and
	// 2a02:c7c::/64 for its IPv6 one.
	e := testEgress([]netip.Prefix{
		netip.MustParsePrefix("81.2.69.0/24"),
		netip.MustParsePrefix("2a02:c7c::/64"),
	}, 2, true, nil)

	for _, ip := range []string{"8.8.8.8", "1.1.1.1", "81.2.70.1", "100.63.255.255", "100.128.0.1",
		"172.15.255.255", "172.32.0.1", "192.167.1.1", "223.255.255.255", "2606:4700:4700::1111", "::ffff:8.8.8.8"} {
		if err := e.checkString(ip); err != nil {
			t.Errorf("%s refused: %v", ip, err)
		}
	}
	for _, ip := range []string{"0.0.0.0", "10.10.9.1", "100.64.0.1", "100.127.255.254", "127.0.0.1", "169.254.169.254",
		"172.16.0.1", "172.31.255.255", "192.168.1.1", "198.18.0.1", "224.0.0.251", "239.255.255.250", "255.255.255.255",
		"81.2.69.142", "::", "::1", "fe80::1", "fe80::1%eth0", "fd7a:115c:a1e0::1", "ff02::1", "2a02:c7c::5",
		"::ffff:192.168.1.1", "::ffff:127.0.0.1", "64:ff9b::a00:1", "2002:a00:1::1", "2001:0:a00:1::1", "", "example.com"} {
		if err := e.checkString(ip); !errors.Is(err, errNotInternet) {
			t.Errorf("%q: got %v, want errNotInternet", ip, err)
		}
	}
}

// Without knowing the device's networks, or with no way out but a tunnel,
// nothing passes.
func TestInternetEgressFailsClosed(t *testing.T) {
	broken := errors.New("broken")
	if err := testEgress(nil, 2, true, broken).checkString("8.8.8.8"); !errors.Is(err, broken) {
		t.Errorf("unknown networks: got %v, want %v", err, broken)
	}
	if err := testEgress(nil, 0, true, nil).checkString("8.8.8.8"); !errors.Is(err, errNoInterface) {
		t.Errorf("no default route: got %v, want %v", err, errNoInterface)
	}
	if err := testEgress(nil, 0, false, nil).checkString("8.8.8.8"); err != nil {
		t.Errorf("system keeps sockets out of the tunnel: %v", err)
	}
}

func TestInternetOnlyRefusesConnectorRules(t *testing.T) {
	ph, err := NewProxyHandler(ProxyHandlerOptions{EnableTCP: true, MTU: 1280, InternetOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer ph.Close()
	src := netip.MustParsePrefix("100.90.0.2/32")
	plain := SubnetRule{SourcePrefix: src, DestPrefix: netip.MustParsePrefix("0.0.0.0/0")}
	others := []SubnetRule{
		{SourcePrefix: src, DestPrefix: netip.MustParsePrefix("100.96.0.5/32"), RewriteTo: "127.0.0.1/32"},
		{SourcePrefix: src, DestPrefix: netip.MustParsePrefix("100.96.0.6/32"), Protocol: "http",
			HTTPTargets: []HTTPTarget{{DestAddr: "192.168.1.1", DestPort: 80, Scheme: "http"}}},
	}

	for _, rule := range append(others, plain) {
		ph.AddSubnetRule(rule)
	}
	if got := ph.GetAllRules(); len(got) != 1 || got[0].DestPrefix != plain.DestPrefix {
		t.Errorf("after adding: %+v, want only the plain rule", got)
	}
	ph.ReplaceAllSubnetRules(append(others, plain))
	if got := ph.GetAllRules(); len(got) != 1 || got[0].DestPrefix != plain.DestPrefix {
		t.Errorf("after replacing: %+v, want only the plain rule", got)
	}
}
