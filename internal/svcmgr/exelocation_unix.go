//go:build linux || darwin

package svcmgr

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"syscall"
)

// errExeLocation explains what to do when checkedExecutable refuses the
// running binary.
var errExeLocation = errors.New("the service runs as root, so the drivetek-connect it starts must be one only root can change. " +
	"Install the CLI system-wide as root: `curl -fsSL https://raw.githubusercontent.com/t1nk333r/drivetek-connect-cli/drivetek/get-cli.sh | sudo sh` " +
	"installs a root-owned copy (in /usr/local/bin, or on a Mac where Homebrew owns /usr/local/bin, in /usr/local/libexec/drivetek-connect with a link in /usr/local/bin). " +
	"Then run `sudo drivetek-connect service install ...` with that copy")

// checkedExecutable returns the running executable's path with every
// symlink resolved, the path the service must be registered with, after
// checking that only root can change it: the file and every folder above it
// up to / must be owned by root and not writable by group or others (one
// exception: checkRootOnlyPath). Otherwise any user who could replace the
// binary, or rename a folder on its path, would get their code run as root
// by the service.
//
// Only the resolved path is checked, and only it is registered: a symlink
// the user may change, such as /usr/local/bin/drivetek-connect in a
// /usr/local/bin Homebrew made the user's, is fine as long as what it points
// at is root's. Repointing it later changes what the user runs, not what the
// service runs.
func checkedExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("failed to resolve executable path: %w", err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", fmt.Errorf("failed to resolve executable path: %w", err)
	}
	if err := checkRootOnlyPath(exe, "/", 0); err != nil {
		return "", fmt.Errorf("refusing to install the service: %v.\n%w", err, errExeLocation)
	}
	return exe, nil
}

// checkRootOnlyPath checks path and each folder above it, up to and
// including stop, with checkRootOnlyEntry. path must have no symlinks in it
// (filepath.EvalSymlinks); one found is an error, not followed.
//
// One folder on the way may be group-writable when it is a shared store
// like /nix/store (root:nixbld, mode 1775): owned by owner, sticky, not
// writable by others, its group a system group (systemGroups), and every
// entry below it on the path passing the strict check. The sticky bit lets
// the group add entries but not rename or remove ones it doesn't own, so
// the path below stays root's.
func checkRootOnlyPath(path, stop string, owner uint32) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%s is not an absolute path", path)
	}
	stop = filepath.Clean(stop)
	path = filepath.Clean(path)
	sharedSeen := false
	for p := path; ; {
		err := checkRootOnlyEntry(p, owner)
		var gw *groupWritableError
		if errors.As(err, &gw) && p != path && !sharedSeen && gw.sharedStore() {
			sharedSeen = true
			err = nil
		}
		if err != nil {
			return err
		}
		if p == stop {
			return nil
		}
		parent := filepath.Dir(p)
		if parent == p {
			return fmt.Errorf("%s is not inside %s", path, stop)
		}
		p = parent
	}
}

// systemGroups are the groups a shared store folder may be writable by
// (checkRootOnlyPath): Nix's build users, and the administrators, who can
// become root anyway.
var systemGroups = map[string]bool{"nixbld": true, "wheel": true, "admin": true, "root": true}

// groupName returns the name of group gid. A variable for tests.
var groupName = func(gid uint32) (string, error) {
	g, err := user.LookupGroupId(fmt.Sprint(gid))
	if err != nil {
		return "", err
	}
	return g.Name, nil
}

// groupWritableError is checkRootOnlyEntry's error for an entry owned by
// the right user that only its group, not others, can write.
type groupWritableError struct {
	path string
	mode os.FileMode
	gid  uint32
}

func (e *groupWritableError) Error() string {
	return fmt.Sprintf("%s is writable by its group (mode %s)", e.path, e.mode&(os.ModePerm|os.ModeSticky))
}

// sharedStore reports whether the entry is a sticky folder whose group is
// a system group.
func (e *groupWritableError) sharedStore() bool {
	if !e.mode.IsDir() || e.mode&os.ModeSticky == 0 {
		return false
	}
	name, err := groupName(e.gid)
	return err == nil && systemGroups[name]
}

// checkRootOnlyEntry fails unless path (not what it may link to) is owned by
// owner and not writable by its group or others. A POSIX ACL that lets
// another user write shows in the group bits (the ACL mask), so it fails
// too. An entry only its group can write fails with a *groupWritableError.
func checkRootOnlyEntry(path string, owner uint32) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("%s cannot be checked: %w", path, err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symlink", path)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("%s cannot be checked: no owner information", path)
	}
	if st.Uid != owner {
		return fmt.Errorf("%s is owned by uid %d, not root", path, st.Uid)
	}
	if fi.Mode().Perm()&0o002 != 0 {
		return fmt.Errorf("%s is writable by others (mode %s)", path, fi.Mode().Perm())
	}
	if fi.Mode().Perm()&0o020 != 0 {
		return &groupWritableError{path: path, mode: fi.Mode(), gid: uint32(st.Gid)}
	}
	return nil
}
