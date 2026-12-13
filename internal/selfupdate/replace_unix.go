//go:build !windows

package selfupdate

import (
	"os"
	"syscall"
)

// replaceBinary renames newPath over exePath. On Unix that works while the
// old binary is running, and the rename is atomic.
func replaceBinary(newPath, exePath string) error {
	return os.Rename(newPath, exePath)
}

// removeStaleBinaries is a no-op on Unix; replaceBinary leaves nothing behind.
func removeStaleBinaries(exePath string) {}

// Restart replaces this process with exePath, keeping its arguments and
// environment. On success it doesn't return.
func Restart(exePath string) error {
	return syscall.Exec(exePath, os.Args, os.Environ())
}
