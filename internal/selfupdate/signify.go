package selfupdate

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/t1nk333r/drivetek-connect-cli/internal/version"
)

// releasePublicKey is the signify (Ed25519) public key the release workflow's
// RELEASE_SIGNING_KEY signs each release's SHA256SUMS with: the base64 line
// of the .pub file signify -G writes (see DRIVETEK.md, "Release signing
// key"). While it is empty, the CLI installs no update at all: SHA256SUMS
// from the same release proves only that the download is intact, not that
// it came from the owner.
const releasePublicKey = ""

// publicKey is releasePublicKey; tests swap it.
var publicKey = releasePublicKey

// SignatureAsset is the detached signify signature of ChecksumsAsset that
// every release carries (signify -S -s <key> -m SHA256SUMS).
const SignatureAsset = version.ChecksumsAsset + ".sig"

// ErrNoSigningKey is returned by every download while releasePublicKey is
// empty.
var ErrNoSigningKey = errors.New("self-update is disabled until a release signing key is configured; " +
	"install new versions with get-cli.sh (Linux, macOS) or the MSI (Windows)")

// Enabled reports whether updates can be installed: false while the CLI was
// built without a release signing key.
func Enabled() bool {
	return publicKey != ""
}

// releaseLinePrefix starts the comment line the release workflow writes at
// the top of SHA256SUMS ("# release dtc-cli-1.5"). It is inside what the
// signature covers, so a signed SHA256SUMS of one release can't be passed
// off as another's.
const releaseLinePrefix = "# release "

// verifyChecksums checks that sig is a valid signify signature of sums by
// publicKey, and that sums names the release tag it was downloaded from.
func verifyChecksums(sums, sig []byte, tag string) error {
	if !Enabled() {
		return ErrNoSigningKey
	}
	if err := verifySignify(publicKey, sums, sig); err != nil {
		return fmt.Errorf("%s of release %s: %w", SignatureAsset, tag, err)
	}
	want := releaseLinePrefix + tag
	for _, line := range strings.Split(string(sums), "\n") {
		if strings.TrimRight(line, "\r") == want {
			return nil
		}
	}
	return fmt.Errorf("the signed %s is not for release %s (no %q line)", version.ChecksumsAsset, tag, want)
}

// verifySignify verifies a detached signify signature file (an "untrusted
// comment:" line, then the base64 signature) of message against a signify
// public key (the base64 line of its .pub file). Both carry the algorithm
// "Ed" and an 8-byte key number, which must match. The same format as the
// desktop app's updater/signify.go, which reads it embedded instead.
func verifySignify(pubKeyB64 string, message, sigFile []byte) error {
	pub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(pubKeyB64))
	if err != nil || len(pub) != 10+ed25519.PublicKeySize || pub[0] != 'E' || pub[1] != 'd' {
		return errors.New("the embedded public key is invalid")
	}

	lines := bytes.Split(bytes.TrimRight(sigFile, "\r\n"), []byte{'\n'})
	if len(lines) != 2 {
		return errors.New("the signature is not two lines")
	}
	if !bytes.HasPrefix(lines[0], []byte("untrusted comment: ")) {
		return errors.New("the signature is missing its untrusted comment")
	}
	sig, err := base64.StdEncoding.DecodeString(string(bytes.TrimRight(lines[1], "\r")))
	if err != nil {
		return errors.New("the signature is not valid base64")
	}
	if len(sig) != 10+ed25519.SignatureSize || sig[0] != 'E' || sig[1] != 'd' {
		return errors.New("the signature has the wrong length or algorithm")
	}
	if !bytes.Equal(sig[2:10], pub[2:10]) {
		return errors.New("the signature was made with a different key")
	}
	if !ed25519.Verify(pub[10:], message, sig[10:]) {
		return errors.New("the signature does not match")
	}
	return nil
}
