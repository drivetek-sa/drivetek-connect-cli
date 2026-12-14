//go:build windows

package winpipe

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// DialSystem connects to the named pipe path and returns the connection only
// if the process serving it runs as SYSTEM (see CheckServer). Use it for
// every pipe the desktop app's services own, old names included: a pipe
// name alone doesn't prove who created it.
func DialSystem(ctx context.Context, path string) (net.Conn, error) {
	conn, err := winio.DialPipeContext(ctx, path)
	if err != nil {
		return nil, err
	}
	if err := CheckServer(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return conn, nil
}

// ErrUntrustedServer is wrapped by CheckServer's errors when the pipe is
// served by a process that isn't the desktop app's SYSTEM service.
var ErrUntrustedServer = errors.New("pipe is not served by SYSTEM")

// CheckServer returns an error unless the process serving conn runs as
// SYSTEM. When this user can't read that process's token (a standard user
// can't read a SYSTEM process's token, nor another user's), it accepts the
// pipe only if SYSTEM or Administrators owns it: whoever creates a pipe owns
// it, and only SYSTEM or an elevated administrator can give it either owner.
// The dial must have asked for READ_CONTROL (GENERIC_READ includes it).
func CheckServer(conn net.Conn) error {
	fd, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return errors.New("can't check who serves the pipe")
	}
	h := windows.Handle(fd.Fd())
	var pid uint32
	if err := windows.GetNamedPipeServerProcessId(h, &pid); err != nil {
		return fmt.Errorf("finding the pipe's server process: %w", err)
	}
	user, err := processUser(pid)
	if err == nil {
		if !user.IsWellKnown(windows.WinLocalSystemSid) {
			return fmt.Errorf("%w: process %d runs as %s", ErrUntrustedServer, pid, user.String())
		}
		return nil
	}
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return fmt.Errorf("checking the pipe's server process %d: %w", pid, err)
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("reading the pipe's owner: %w", err)
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil {
		return fmt.Errorf("%w: the pipe has no owner", ErrUntrustedServer)
	}
	if owner.IsWellKnown(windows.WinLocalSystemSid) || owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
		return nil
	}
	return fmt.Errorf("%w: the pipe is owned by %s", ErrUntrustedServer, owner.String())
}

// processUser returns the user process pid runs as.
func processUser(pid uint32) (*windows.SID, error) {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(p)
	var token windows.Token
	if err := windows.OpenProcessToken(p, windows.TOKEN_QUERY, &token); err != nil {
		return nil, err
	}
	defer token.Close()
	tu, err := token.GetTokenUser()
	if err != nil {
		return nil, err
	}
	return tu.User.Sid.Copy()
}
