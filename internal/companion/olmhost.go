package companion

import (
	"net"
	"net/url"
	"strconv"
	"strings"
)

// The desktop app records with a user's OLM credentials the server that
// issued them (olmHost), because its secrets are keyed by user ID alone and a
// server chooses the user ID it reports: without the check, a server could
// claim another server's user and be handed that user's device credentials.
// OlmHostMatches is the desktop app's secrets.OlmHostMatches (with
// config.SameServer and config.IsDefaultServer); keep the two in step.

// builtInServers is Drivetek's server (the desktop app's
// config.DefaultHostname). The desktop app also accepts the server's former
// name, which NAMING.md keeps out of the CLI: an account still saved under it
// gets no unbound credentials here, and the CLI recovers its own.
var builtInServers = []string{"https://p.aloqaili.xyz"}

// OlmHostMatches reports whether OLM credentials recorded for stored may be
// used with host, the server of the account they come with. Credentials with
// no server recorded (from a desktop app before 1.7, or the Mac app) count
// only for the built-in server. Credentials from an http:// address may be
// used with the same address over https://, not the reverse.
func OlmHostMatches(stored, host string) bool {
	if stored == "" {
		return isBuiltInServer(host)
	}
	if sameServer(stored, host) {
		return true
	}
	s, ok := parseServer(stored)
	if !ok || s.scheme != "http" {
		return false
	}
	h, ok := parseServer(host)
	if !ok || h.scheme != "https" {
		return false
	}
	return s.host == h.host && s.port == h.port && s.path == h.path
}

func isBuiltInServer(host string) bool {
	n := normalizeServer(host)
	if n == "" {
		return false
	}
	for _, b := range builtInServers {
		if n == normalizeServer(b) {
			return true
		}
	}
	return false
}

// sameServer reports whether a and b are the same server once normalized,
// or both the built-in server. An address parseServer refuses matches
// nothing.
func sameServer(a, b string) bool {
	if isBuiltInServer(a) && isBuiltInServer(b) {
		return true
	}
	na, nb := normalizeServer(a), normalizeServer(b)
	return na != "" && na == nb
}

type serverAddr struct {
	scheme, host, port, path string
}

func normalizeServer(s string) string {
	a, ok := parseServer(s)
	if !ok {
		return ""
	}
	host := a.host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if a.port != "" {
		host += ":" + a.port
	}
	return a.scheme + "://" + host + a.path
}

// parseServer parses a server address (https:// when it has no scheme). It
// refuses user info, a query or fragment, schemes other than http and https,
// and any non-ASCII host: Unicode case mapping turns lookalikes into ASCII
// (Go lowercases U+0130 'İ' to 'i'), so p.aloqaİli.xyz would compare equal
// to p.aloqaili.xyz while the HTTP client connects to its punycode form,
// another domain. The host is lowercased (ASCII only), one trailing dot and
// the scheme's default port are dropped.
func parseServer(s string) (serverAddr, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return serverAddr{}, false
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return serverAddr{}, false
	}
	a := serverAddr{scheme: strings.ToLower(u.Scheme)}
	if a.scheme != "http" && a.scheme != "https" {
		return serverAddr{}, false
	}
	host, ok := asciiServerHost(u.Hostname())
	if !ok {
		return serverAddr{}, false
	}
	a.host = host
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return serverAddr{}, false
		}
		if !(a.scheme == "https" && n == 443) && !(a.scheme == "http" && n == 80) {
			a.port = strconv.Itoa(n)
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return serverAddr{}, false
	}
	a.path = strings.TrimRight(u.EscapedPath(), "/")
	return a, true
}

// asciiServerHost returns host lowercased, as a canonical IP literal or a DNS
// name of ASCII letters, digits, '-', '_' and '.', or false for anything else.
func asciiServerHost(host string) (string, bool) {
	if ip := net.ParseIP(host); ip != nil {
		return ip.String(), true
	}
	host = strings.TrimSuffix(host, ".")
	if host == "" || len(host) > 253 {
		return "", false
	}
	b := make([]byte, len(host))
	for i := 0; i < len(host); i++ {
		c := host[i]
		switch {
		case c >= 'A' && c <= 'Z':
			c += 'a' - 'A'
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_':
		case c == '.':
			if i == 0 || host[i-1] == '.' {
				return "", false
			}
		default:
			return "", false
		}
		b[i] = c
	}
	return string(b), true
}
