//go:build !windows

package client

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/t1nk333r/drivetek-connect-cli/internal/olm"
)

// openLogFile opens the client log for appending, creating it 0600. The
// tunnel runs as root, and the log is in the invoking user's
// ~/.config/drivetek-connect-cli/logs: upstream opened it 0666 following
// links, so that user could point client.log at any file for root to
// append to. A link (O_NOFOLLOW), a non-regular file or one with more than
// one name (a hard link) is refused. A log root creates goes to the tunnel's
// owner (TunnelAPIOwner) when that user owns the folder too, so
// `drivetek-connect logs` still reads it; in a folder they don't own it
// stays root's.
func openLogFile(path string) (*os.File, error) {
	// O_NONBLOCK: don't hang on a FIFO planted under the log's name.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	switch {
	case !ok:
		f.Close()
		return nil, fmt.Errorf("log file %s cannot be checked", path)
	case !fi.Mode().IsRegular():
		f.Close()
		return nil, fmt.Errorf("log file %s is not a regular file", path)
	case st.Nlink > 1:
		f.Close()
		return nil, fmt.Errorf("log file %s is a hard link to another file", path)
	}
	if os.Geteuid() == 0 && st.Uid == 0 {
		giveLogToOwner(f, filepath.Dir(path))
	}
	return f, nil
}

// giveLogToOwner hands a log root created to the tunnel's owner, if the
// folder it is in is theirs as well. Best effort.
func giveLogToOwner(f *os.File, dir string) {
	owner, err := olm.TunnelAPIOwner()
	if err != nil || owner == "" {
		return
	}
	uid, err := strconv.Atoi(owner)
	if err != nil {
		return
	}
	di, err := os.Lstat(dir)
	if err != nil || !di.IsDir() {
		return
	}
	if dst, ok := di.Sys().(*syscall.Stat_t); !ok || int(dst.Uid) != uid {
		return
	}
	_ = f.Chown(uid, -1)
}
