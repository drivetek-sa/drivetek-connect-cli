//go:build windows

package selfupdate

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// oldSuffix marks a replaced binary parked beside the new one. Windows can't
// overwrite or delete a running executable, but it can rename it.
const oldSuffix = ".old-"

// replaceBinary moves the running exePath aside and newPath into its place,
// putting the old one back if the second step fails. The parked copy is
// deleted by removeStaleBinaries once nothing runs it.
func replaceBinary(newPath, exePath string) error {
	oldPath := fmt.Sprintf("%s%s%d", exePath, oldSuffix, time.Now().UnixNano())
	if err := os.Rename(exePath, oldPath); err != nil {
		return fmt.Errorf("failed to move the running binary aside: %w", err)
	}
	if err := os.Rename(newPath, exePath); err != nil {
		if rbErr := os.Rename(oldPath, exePath); rbErr != nil {
			return fmt.Errorf("failed to install the new binary: %w (putting the old one back also failed: %v)", err, rbErr)
		}
		return fmt.Errorf("failed to install the new binary: %w", err)
	}
	return nil
}

// removeStaleBinaries deletes binaries parked by earlier updates. One still
// running can't be deleted yet; it's retried next time.
func removeStaleBinaries(exePath string) {
	dir := filepath.Dir(exePath)
	prefix := filepath.Base(exePath) + oldSuffix
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// Restart starts exePath with this process's arguments and environment, then
// exits. Callers under a Windows service restart through the service instead.
func Restart(exePath string) error {
	cmd := exec.Command(exePath, os.Args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start the updated binary: %w", err)
	}
	os.Exit(0)
	return nil // unreachable
}
