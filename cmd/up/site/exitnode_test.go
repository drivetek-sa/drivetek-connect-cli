package site

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWaitForNewCredentials(t *testing.T) {
	file := filepath.Join(t.TempDir(), "exit-node.json")
	write := func(s string) {
		if err := os.WriteFile(file, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const every = 5 * time.Millisecond
	write("old")
	short, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if waitForNewCredentials(short, file, []byte("old"), every) {
		t.Error("the refused credentials count as new")
	}

	// `exit-node remove` deletes the file, `offer` writes another.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(30*time.Millisecond, func() { _ = os.WriteFile(file, []byte("new"), 0o600) })
	long, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if !waitForNewCredentials(long, file, []byte("old"), every) {
		t.Error("new credentials weren't noticed")
	}

	// Replaced before the server's refusal arrived.
	if !waitForNewCredentials(long, file, []byte("old"), time.Hour) {
		t.Error("credentials that were already new weren't used")
	}
}
