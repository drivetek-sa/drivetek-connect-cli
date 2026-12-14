//go:build !windows

package olm

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestClientStateDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may connect to any socket")
	}
	path := filepath.Join(t.TempDir(), "olm.sock")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	c := NewClient(path)
	if !socketListening(path) || socketAccessDenied(path) {
		t.Fatalf("an open socket: listening %v, denied %v", socketListening(path), socketAccessDenied(path))
	}
	// Like another user's 0600 tunnel socket: connect needs write access.
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	if got := c.State(); got != TunnelDenied {
		t.Errorf("a socket this user may not open: state %v, want TunnelDenied", got)
	}

	l.Close()
	os.Remove(path)
	if got := c.State(); got != TunnelStopped {
		t.Errorf("no socket: state %v, want TunnelStopped", got)
	}
}
