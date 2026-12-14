package selfupdate

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/t1nk333r/drivetek-connect-cli/internal/version"
)

// newSignifyKey makes a throwaway signify key pair: the public key's base64
// line, and a function that returns a detached signature file of a message.
func newSignifyKey(t *testing.T) (string, func(string) string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keynum := make([]byte, 8)
	if _, err := rand.Read(keynum); err != nil {
		t.Fatal(err)
	}
	pubLine := base64.StdEncoding.EncodeToString(append(append([]byte("Ed"), keynum...), pub...))
	sign := func(message string) string {
		sig := ed25519.Sign(priv, []byte(message))
		return "untrusted comment: verify with test.pub\n" +
			base64.StdEncoding.EncodeToString(append(append([]byte("Ed"), keynum...), sig...)) + "\n"
	}
	return pubLine, sign
}

// useTestKey makes a throwaway key the release key for the test.
func useTestKey(t *testing.T) func(string) string {
	t.Helper()
	pub, sign := newSignifyKey(t)
	old := publicKey
	publicKey = pub
	t.Cleanup(func() { publicKey = old })
	return sign
}

func TestVerifySignify(t *testing.T) {
	pub, sign := newSignifyKey(t)
	otherPub, otherSign := newSignifyKey(t)
	msg := "# release dtc-cli-1.5\n" + strings.Repeat("a", 64) + "  drivetek-connect_linux_amd64\n"

	if err := verifySignify(pub, []byte(msg), []byte(sign(msg))); err != nil {
		t.Fatalf("valid signature refused: %v", err)
	}
	sig := sign(msg)
	lines := strings.Split(strings.TrimSpace(sig), "\n")
	for name, tc := range map[string]struct {
		pub, msg, sig string
	}{
		"changed message":    {pub, msg + "x", sig},
		"other key":          {otherPub, msg, sig},
		"other key's sig":    {pub, msg, otherSign(msg)},
		"no comment":         {pub, msg, lines[1] + "\n"},
		"bad comment":        {pub, msg, "comment: x\n" + lines[1] + "\n"},
		"bad base64":         {pub, msg, lines[0] + "\n!!!\n"},
		"short signature":    {pub, msg, lines[0] + "\n" + base64.StdEncoding.EncodeToString([]byte("Ed12345678")) + "\n"},
		"extra line":         {pub, msg, sig + "more\n"},
		"empty public key":   {"", msg, sig},
		"garbage public key": {"RWQ=", msg, sig},
	} {
		if err := verifySignify(tc.pub, []byte(tc.msg), []byte(tc.sig)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestNoSigningKeyRefusesEverything(t *testing.T) {
	old := publicKey
	publicKey = ""
	t.Cleanup(func() { publicKey = old })

	if Enabled() {
		t.Fatal("Enabled() with no key")
	}
	base := "https://github.com/t1nk333r/drivetek-connect-cli/releases/download/dtc-cli-1.5/"
	rel := &version.Release{Tag: "dtc-cli-1.5", Assets: map[string]string{
		"drivetek-connect_linux_amd64": base + "drivetek-connect_linux_amd64",
		version.ChecksumsAsset:         base + version.ChecksumsAsset,
		SignatureAsset:                 base + SignatureAsset,
	}}
	// fakeGitHub is not installed: a request would reach the network.
	if _, err := Download(context.Background(), rel, "drivetek-connect_linux_amd64", t.TempDir()); !errors.Is(err, ErrNoSigningKey) {
		t.Fatalf("Download with no key: %v", err)
	}
}

func TestReleaseKeyIsValidWhenSet(t *testing.T) {
	if releasePublicKey == "" {
		t.Skip("no release signing key configured yet")
	}
	pub, err := base64.StdEncoding.DecodeString(releasePublicKey)
	if err != nil || len(pub) != 10+ed25519.PublicKeySize || string(pub[:2]) != "Ed" {
		t.Fatalf("releasePublicKey is not a signify public key: %q", releasePublicKey)
	}
}
