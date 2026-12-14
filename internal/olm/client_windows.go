//go:build windows

package olm

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Microsoft/go-winio"

	"github.com/t1nk333r/drivetek-connect-cli/internal/winpipe"
)

// defaultSocketPath is the named pipe the Drivetek Connect desktop app's
// tunnel (its olm) listens on. It is under ProtectedPrefix\Administrators,
// where only administrators and SYSTEM can create a pipe, so another local
// user can't stand in for the desktop app's tunnel.
const defaultSocketPath = `\\.\pipe\ProtectedPrefix\Administrators\DrivetekConnect\olm`

// legacySocketPath is the desktop app's tunnel pipe before it moved under
// ProtectedPrefix. Used only when defaultSocketPath doesn't exist, for an
// older desktop app.
const legacySocketPath = `\\.\pipe\drivetek-connect-olm`

// ServiceSocketPath is the named pipe the CLI's own Windows client
// (`drivetek-connect up client`, including under `drivetek-connect service install client`)
// listens on. It is
// distinct from defaultSocketPath so the service can't collide with the
// desktop app's olm instance on the same machine.
const ServiceSocketPath = `\\.\pipe\drivetek-connect-cli-client`

// CompanionAgentName is the OLM agent identifier used by the Drivetek Connect
// desktop app on Windows.
// Must match the Agent value in the Windows app's OLM tunnel config.
const CompanionAgentName = "Drivetek Connect Windows"

func getDefaultSocketPath() string {
	return desktopSocketPath()
}

// desktopSocketPath is the desktop app's tunnel pipe: defaultSocketPath,
// or legacySocketPath when only an older desktop app's pipe exists.
func desktopSocketPath() string {
	if !pipeMissing(defaultSocketPath) {
		return defaultSocketPath
	}
	if socketExists(legacySocketPath) {
		return legacySocketPath
	}
	return defaultSocketPath
}

// GetDefaultSocketPath returns the default socket path (exported for use in other packages)
func GetDefaultSocketPath() string {
	return getDefaultSocketPath()
}

// CLISocketPath is the pipe a tunnel started by `drivetek-connect up client`
// listens on: always the service pipe, whether it runs under the client
// service or from a console, so it never collides with the desktop app.
func CLISocketPath() string {
	return ServiceSocketPath
}

// resolveClientSocketPath picks which pipe a client should talk to when none
// was given explicitly: the desktop app's pipe if something is listening on
// it, otherwise the CLI service's pipe if that is up, otherwise the default
// (so error messages still name the expected pipe).
func resolveClientSocketPath() string {
	if socketExists(defaultSocketPath) {
		return defaultSocketPath
	}
	// An older desktop app, unless the current pipe exists (another
	// user's tunnel, say): the old name is not protected, so it is
	// tried only when the current one is missing.
	if pipeMissing(defaultSocketPath) && socketExists(legacySocketPath) {
		return legacySocketPath
	}
	if socketExists(ServiceSocketPath) {
		return ServiceSocketPath
	}
	return defaultSocketPath
}

func newHTTPTransport(socketPath string) *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			if isDesktopPipe(socketPath) {
				// The desktop app's tunnel runs as SYSTEM. Check that
				// before any request goes out, on the old name and the
				// new: the answers carry the session and tunnel state.
				return winpipe.DialSystem(ctx, socketPath)
			}
			return winio.DialPipeContext(ctx, socketPath)
		},
	}
}

// isDesktopPipe reports whether path is one of the desktop app's tunnel
// pipes, which only its SYSTEM tunnel service may serve.
func isDesktopPipe(path string) bool {
	return strings.EqualFold(path, defaultSocketPath) || strings.EqualFold(path, legacySocketPath)
}

func socketExists(path string) bool {
	timeout := 1 * time.Second
	conn, err := winio.DialPipe(path, &timeout)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// pipeMissing reports whether no pipe named path exists (as opposed to one
// that refuses this user or is busy).
func pipeMissing(path string) bool {
	timeout := 1 * time.Second
	conn, err := winio.DialPipe(path, &timeout)
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	conn.Close()
	return false
}
