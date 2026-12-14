//go:build !windows

package client

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenLogFileRefusesLinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(dir, "symlink.log")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if f, err := openLogFile(link); err == nil {
		f.Close()
		t.Error("a symlinked log was opened")
	}

	hard := filepath.Join(dir, "hardlink.log")
	if err := os.Link(target, hard); err != nil {
		t.Fatal(err)
	}
	if f, err := openLogFile(hard); err == nil {
		f.Close()
		t.Error("a hard-linked log was opened")
	}

	path := filepath.Join(dir, "client.log")
	f, err := openLogFile(path)
	if err != nil {
		t.Fatalf("a new log was refused: %v", err)
	}
	f.Close()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("new log mode %o, want 600", fi.Mode().Perm())
	}
	if data, _ := os.ReadFile(target); string(data) != "keep\n" {
		t.Errorf("the link target changed: %q", data)
	}
}
