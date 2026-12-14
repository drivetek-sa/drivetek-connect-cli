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
	"golang.org/x/sys/windows"

	"github.com/t1nk333r/drivetek-connect-cli/internal/winpipe"
)

// adminName, elevateHint and reinstallHint fill Client.DeniedHint.
const (
	adminName     = "SYSTEM"
	elevateHint   = "Run the command from an elevated (Run as administrator) prompt to use it."
	reinstallHint = "drivetek-connect service install client ... from an elevated prompt"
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
// desktop app's olm instance on the same machine. Like the desktop app's,
// it is under ProtectedPrefix\Administrators, so only SYSTEM and
// administrators can create it, and olm gives it a DACL of SYSTEM,
// Administrators and the user who started the tunnel (TunnelAPIOwner).
// Before, it was \\.\pipe\drivetek-connect-cli-client, which olm let Everyone
// open and any user could create first.
const ServiceSocketPath = `\\.\pipe\ProtectedPrefix\Administrators\DrivetekConnectCLI\client`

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
	// The CLI's tunnel, but this user may not open it: name it, so
	// status and down say whose it is rather than that nothing runs.
	if socketAccessDenied(ServiceSocketPath) {
		return ServiceSocketPath
	}
	return defaultSocketPath
}

func newHTTPTransport(socketPath string) *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			// The desktop app's tunnel and the CLI's client service run
			// as SYSTEM. Check that before any request goes out: the
			// answers carry the session and tunnel state, and /exit or
			// /switch-org sent to an impostor would tell it what to do
			// next. The desktop app's old name, which any user could
			// create, must also be served by the installed app.
			switch {
			case strings.EqualFold(socketPath, legacySocketPath):
				return winpipe.DialLegacy(ctx, socketPath)
			case strings.EqualFold(socketPath, defaultSocketPath), strings.EqualFold(socketPath, ServiceSocketPath):
				return winpipe.DialSystem(ctx, socketPath)
			}
			return winio.DialPipeContext(ctx, socketPath)
		},
	}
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

// socketAccessDenied reports whether the pipe path exists but refuses this
// user (ERROR_ACCESS_DENIED): its DACL lets in only SYSTEM, Administrators
// and the tunnel's owner.
func socketAccessDenied(path string) bool {
	timeout := 1 * time.Second
	conn, err := winio.DialPipe(path, &timeout)
	if err != nil {
		return isAccessDenied(err)
	}
	conn.Close()
	return false
}

// isAccessDenied reports whether err is ERROR_ACCESS_DENIED.
func isAccessDenied(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
