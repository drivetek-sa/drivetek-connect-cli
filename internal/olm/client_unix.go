//go:build !windows

package olm

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"syscall"
	"time"
)

// adminName, elevateHint and reinstallHint fill Client.DeniedHint.
const (
	adminName     = "root"
	elevateHint   = "Run the command with sudo to use it."
	reinstallHint = "sudo drivetek-connect service install client ..."
)

const defaultSocketPath = "/var/run/olm.sock"

func getDefaultSocketPath() string {
	return defaultSocketPath
}

// GetDefaultSocketPath returns the default socket path (exported for use in other packages)
func GetDefaultSocketPath() string {
	return getDefaultSocketPath()
}

// CLISocketPath is the socket a tunnel started by `drivetek-connect up client`
// listens on.
func CLISocketPath() string {
	return defaultSocketPath
}

// resolveClientSocketPath picks which socket a client should talk to when none
// was given explicitly: the CLI's own if something is listening on it, else
// the desktop app's if that is up, otherwise the default (so error messages
// still name the expected socket). Unlike on Windows the two don't share a
// path, so both can be up; the CLI's goes first so 'drivetek-connect down' can stop it,
// also when it refuses this user (so status and down say whose it is).
func resolveClientSocketPath() string {
	if desktopAppSocketPath == "" || socketListening(defaultSocketPath) || socketAccessDenied(defaultSocketPath) {
		return defaultSocketPath
	}
	if socketListening(desktopAppSocketPath) {
		return desktopAppSocketPath
	}
	return defaultSocketPath
}

func newHTTPTransport(socketPath string) *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return net.Dial("unix", socketPath)
		},
	}
}

func socketExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// socketListening reports whether something accepts connections on path. A
// stale socket file left by a killed process doesn't count.
func socketListening(path string) bool {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// socketAccessDenied reports whether path is a socket this user may not
// connect to (EACCES or EPERM): the CLI's tunnel socket is 0600 and belongs
// to the tunnel's owner, or to root when it has none.
func socketAccessDenied(path string) bool {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return isAccessDenied(err)
	}
	conn.Close()
	return false
}

// isAccessDenied reports whether err is a permission error.
func isAccessDenied(err error) bool {
	return errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM)
}
