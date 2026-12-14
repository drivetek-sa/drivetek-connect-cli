package client

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/t1nk333r/drivetek-connect-cli/internal/config"
)

func TestShellQuote(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	for _, s := range []string{"plain", "$(id)", "`id`", "a'b", `"x" $HOME`, ""} {
		out, err := exec.Command("sh", "-c", "printf %s "+shellQuote(s)).Output()
		if err != nil {
			t.Fatalf("sh: %v", err)
		}
		if string(out) != s {
			t.Errorf("shellQuote(%q) came out of sh as %q", s, out)
		}
	}
}

func TestCredentialsFileRoundTrip(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("not used on Windows")
	}
	t.Setenv("TMPDIR", t.TempDir())
	path, err := writeCredentialsFile("olm-1", "secret-1")
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("credentials file mode %v, %v", fi.Mode(), err)
	}
	t.Setenv(subprocessEnvCredentialsFile, path)
	id, secret, err := subprocessCredentials(nil, "https://a.example.com")
	if err != nil || id != "olm-1" || secret != "secret-1" {
		t.Fatalf("got %q %q %v", id, secret, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("credentials file not deleted")
	}
	if os.Getenv(subprocessEnvCredentialsFile) != "" {
		t.Fatal("credentials file variable left for child processes")
	}
}

func TestCredentialsFileRefusals(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("not used on Windows")
	}
	dir := t.TempDir()
	data := []byte(`{"id":"a","secret":"b"}`)

	readable := filepath.Join(dir, credentialsFilePrefix+"readable")
	if err := os.WriteFile(readable, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readCredentialsFile(readable); err == nil {
		t.Error("read a file other users can read")
	}

	other := filepath.Join(dir, "other-name")
	if err := os.WriteFile(other, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readCredentialsFile(other); err == nil {
		t.Error("read a file with another name")
	}

	target := filepath.Join(dir, credentialsFilePrefix+"target")
	if err := os.WriteFile(target, data, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, credentialsFilePrefix+"link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readCredentialsFile(link); err == nil {
		t.Error("followed a symlink")
	}
	if _, err := os.Stat(target); err != nil {
		t.Error("a refused file's target was deleted")
	}
}

func TestSubprocessCredentialsFromAccountStore(t *testing.T) {
	store := config.NewReadOnlyAccountStore("u1", map[string]config.Account{
		"u1": {UserID: "u1", Host: "https://a.example.com", SessionToken: "tok",
			OlmCredentials: &config.OlmCredentials{ID: "olm-1", Secret: "secret-1"}},
	})
	t.Setenv(subprocessEnvCredentialsFile, "")
	t.Setenv(subprocessEnvFromKeyring, "1")

	t.Setenv(subprocessEnvOlmID, "olm-1")
	if id, secret, err := subprocessCredentials(store, "https://a.example.com"); err != nil || id != "olm-1" || secret != "secret-1" {
		t.Fatalf("got %q %q %v", id, secret, err)
	}
	// Not for another server.
	if _, _, err := subprocessCredentials(store, "https://evil.example.com"); err == nil {
		t.Fatal("handed the account's credentials to another server")
	}
	// Not when the active account changed after the parent chose.
	t.Setenv(subprocessEnvOlmID, "olm-2")
	if _, _, err := subprocessCredentials(store, "https://a.example.com"); err == nil {
		t.Fatal("used credentials the parent didn't choose")
	}
}
