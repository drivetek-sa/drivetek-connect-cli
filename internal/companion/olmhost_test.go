//go:build windows || linux || darwin

package companion

import "testing"

func TestOlmHostMatches(t *testing.T) {
	cases := []struct {
		stored, host string
		want         bool
	}{
		{"https://vpn.example.com", "https://vpn.example.com/", true},
		{"https://vpn.example.com", "HTTPS://VPN.Example.com:443", true},
		{"https://vpn.example.com", "https://evil.example.com", false},
		{"https://vpn.example.com", "https://vpn.example.com:8443", false},
		// No server recorded: only the built-in server, under either name.
		{"", "https://p.aloqaili.xyz", true},
		{"", "https://P.ALOQAILI.XYZ:443/", true},
		{"", "https://evil.example.com", false},
		// http may move to https, not back.
		{"http://vpn.example.com", "https://vpn.example.com", true},
		{"https://vpn.example.com", "http://vpn.example.com", false},
		{"http://vpn.example.com", "https://evil.example.com", false},
		// Lookalikes never match.
		{"", "https://p.aloqaİli.xyz", false},
		{"", "https://p.аloqaili.xyz", false},
		{"https://vpn.example.com", "https://vpn.exаmple.com", false},
		{"https://vpn.İnfo.example", "https://vpn.İnfo.example", false},
		{"", "https://p.aloqaili.xyz@evil.example.com", false},
		{"https://vpn.example.com", "https://vpn.example.com@evil.example.com", false},
		// Trailing dot is the same name.
		{"https://vpn.example.com", "https://vpn.example.com.", true},
		{"", "", false},
	}
	for _, c := range cases {
		if got := OlmHostMatches(c.stored, c.host); got != c.want {
			t.Errorf("OlmHostMatches(%q, %q) = %v, want %v", c.stored, c.host, got, c.want)
		}
	}
}

func TestMapDesktopAccountOlmHost(t *testing.T) {
	src := desktopAccount{UserID: "u1", Hostname: "https://vpn.example.com"}

	got := mapDesktopAccount(src, UserSecrets{SessionToken: "s", OlmID: "o", OlmSecret: "x", OlmHost: "https://vpn.example.com"})
	if got.OlmCredentials == nil || got.OlmCredentials.ID != "o" {
		t.Errorf("credentials from the account's server were dropped: %+v", got.OlmCredentials)
	}

	got = mapDesktopAccount(src, UserSecrets{SessionToken: "s", OlmID: "o", OlmSecret: "x", OlmHost: "https://other.example.com"})
	if got.OlmCredentials != nil {
		t.Error("another server's credentials were used")
	}
	if got.SessionToken != "s" {
		t.Error("the session was dropped with the credentials")
	}

	got = mapDesktopAccount(src, UserSecrets{SessionToken: "s", OlmID: "o", OlmSecret: "x"})
	if got.OlmCredentials != nil {
		t.Error("credentials with no server recorded were used with a self-hosted server")
	}

	builtIn := desktopAccount{UserID: "u1", Hostname: "https://p.aloqaili.xyz"}
	got = mapDesktopAccount(builtIn, UserSecrets{SessionToken: "s", OlmID: "o", OlmSecret: "x"})
	if got.OlmCredentials == nil {
		t.Error("credentials with no server recorded were dropped for the built-in server")
	}
}
