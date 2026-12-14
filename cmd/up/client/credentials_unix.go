//go:build !windows

package client

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// readCredentialsFile reads the OLM credentials the parent wrote with
// writeCredentialsFile and deletes the file. This runs as root with a path
// from the environment, so it reads only a regular file named like one
// writeCredentialsFile creates, not a symlink, readable by its owner alone,
// and owned by the user who ran sudo (or by root).
func readCredentialsFile(path string) (string, string, error) {
	if !strings.HasPrefix(filepath.Base(path), credentialsFilePrefix) {
		return "", "", errors.New("refusing the credentials file: unexpected name")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", "", fmt.Errorf("failed to open the credentials file: %w", err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", "", fmt.Errorf("failed to check the credentials file: %w", err)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o077 != 0 || !trustedCredentialsOwner(st.Uid) {
		return "", "", errors.New("refusing the credentials file: not a private file of this user")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxCredentialsFile+1))
	if err != nil {
		return "", "", fmt.Errorf("failed to read the credentials file: %w", err)
	}
	if len(data) > maxCredentialsFile {
		return "", "", errors.New("refusing the credentials file: too large")
	}
	id, secret, err := parseCredentials(data)
	if err != nil {
		return "", "", err
	}
	if err := os.Remove(path); err != nil {
		return "", "", fmt.Errorf("failed to delete the credentials file: %w", err)
	}
	return id, secret, nil
}

// trustedCredentialsOwner reports whether uid may own a credentials file:
// this process's user, or the user who ran sudo.
func trustedCredentialsOwner(uid uint32) bool {
	if uid == uint32(os.Getuid()) {
		return true
	}
	if s := os.Getenv("SUDO_UID"); s != "" {
		if n, err := strconv.ParseUint(s, 10, 32); err == nil && uint32(n) == uid {
			return true
		}
	}
	return false
}
