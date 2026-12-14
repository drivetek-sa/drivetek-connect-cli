// Package selfupdate downloads a release asset of the Drivetek fork, checks
// it against the release's SHA256SUMS, whose signify signature it checks
// first against the public key built into the CLI (signify.go), and swaps
// it in for the running binary. It is the only way the CLI updates itself: `drivetek-connect
// update`, and the periodic check a site (`drivetek-connect up site`) runs.
// Nothing is downloaded from anywhere but the fork's GitHub releases (see
// version.IsReleaseURL).
package selfupdate

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/t1nk333r/drivetek-connect-cli/internal/version"
)

// maxChecksumsSize bounds the SHA256SUMS download; it lists a dozen files.
const maxChecksumsSize = 64 << 10

// maxSignatureSize bounds the SHA256SUMS.sig download (about 150 bytes).
const maxSignatureSize = 4 << 10

// Checksums downloads the release's SHA256SUMS and its signature, checks the
// signature against the CLI's release key, and returns asset name ->
// lowercase hex SHA-256. Without a release key (ErrNoSigningKey) it
// downloads nothing.
func Checksums(ctx context.Context, rel *version.Release) (map[string]string, error) {
	if !Enabled() {
		return nil, ErrNoSigningKey
	}
	url, ok := rel.Assets[version.ChecksumsAsset]
	if !ok {
		return nil, fmt.Errorf("release %s has no %s; refusing to install an unverified download", rel.Tag, version.ChecksumsAsset)
	}
	sigURL, ok := rel.Assets[SignatureAsset]
	if !ok {
		return nil, fmt.Errorf("release %s has no %s; refusing to install an unsigned download", rel.Tag, SignatureAsset)
	}

	var sums, sig bytes.Buffer
	if err := download(ctx, url, &sums, maxChecksumsSize); err != nil {
		return nil, fmt.Errorf("failed to download %s: %w", version.ChecksumsAsset, err)
	}
	if err := download(ctx, sigURL, &sig, maxSignatureSize); err != nil {
		return nil, fmt.Errorf("failed to download %s: %w", SignatureAsset, err)
	}
	if err := verifyChecksums(sums.Bytes(), sig.Bytes(), rel.Tag); err != nil {
		return nil, err
	}
	return ParseChecksums(sums.String())
}

// ParseChecksums parses sha256sum output ("<hex>  <name>" or
// "<hex> *<name>" per line).
func ParseChecksums(text string) (map[string]string, error) {
	sums := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("malformed %s line: %q", version.ChecksumsAsset, line)
		}
		sum := strings.ToLower(fields[0])
		if _, err := hex.DecodeString(sum); err != nil || len(sum) != sha256.Size*2 {
			return nil, fmt.Errorf("malformed checksum in %s: %q", version.ChecksumsAsset, line)
		}
		sums[strings.TrimPrefix(fields[1], "*")] = sum
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(sums) == 0 {
		return nil, fmt.Errorf("%s is empty", version.ChecksumsAsset)
	}
	return sums, nil
}

// Download fetches asset of rel into a new file in dir and checks it against
// the release's signed SHA256SUMS. It returns the file's path; the caller removes it
// if it doesn't use it. Nothing is left behind on an error.
func Download(ctx context.Context, rel *version.Release, asset, dir string) (string, error) {
	url, ok := rel.Assets[asset]
	if !ok {
		return "", fmt.Errorf("release %s has no %s", rel.Tag, asset)
	}

	sums, err := Checksums(ctx, rel)
	if err != nil {
		return "", err
	}
	want, ok := sums[asset]
	if !ok {
		return "", fmt.Errorf("%s of release %s does not list %s", version.ChecksumsAsset, rel.Tag, asset)
	}

	f, err := os.CreateTemp(dir, ".drivetek-connect-cli-update-*")
	if err != nil {
		return "", err
	}
	path := f.Name()
	ok = false
	defer func() {
		if !ok {
			_ = os.Remove(path)
		}
	}()

	h := sha256.New()
	err = download(ctx, url, io.MultiWriter(f, h), 0)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("failed to download %s: %w", asset, err)
	}

	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return "", fmt.Errorf("checksum mismatch for %s: %s lists %s, the download is %s", asset, version.ChecksumsAsset, want, got)
	}

	ok = true
	return path, nil
}

// download writes the body of url to w, reading at most limit bytes when
// limit > 0. url must be one of the fork's release assets.
func download(ctx context.Context, url string, w io.Writer, limit int64) error {
	if !version.IsReleaseURL(url) {
		return fmt.Errorf("refusing to download %s: not a %s release asset", url, version.Repo)
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/octet-stream")
	req.Header.Set("User-Agent", version.UserAgent())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned %d", resp.StatusCode)
	}

	var r io.Reader = resp.Body
	if limit > 0 {
		r = io.LimitReader(resp.Body, limit+1)
	}
	n, err := io.Copy(w, r)
	if err != nil {
		return err
	}
	if limit > 0 && n > limit {
		return errors.New("download is larger than expected")
	}
	return nil
}

// Executable is the path of the running binary with symlinks resolved, the
// file an update replaces.
func Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("failed to determine the executable path: %w", err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", fmt.Errorf("failed to resolve the executable path: %w", err)
	}
	return exe, nil
}

// Install downloads the current platform's binary from rel, checks it, and
// puts it in place of exePath. The running process keeps running the old
// binary; restart it to use the new one.
func Install(ctx context.Context, rel *version.Release, exePath string) error {
	dir := filepath.Dir(exePath)
	removeStaleBinaries(exePath)

	tmp, err := Download(ctx, rel, version.CurrentAssetName(), dir)
	if err != nil {
		return err
	}
	defer os.Remove(tmp) // no-op once renamed into place

	if err := os.Chmod(tmp, 0o755); err != nil {
		return fmt.Errorf("failed to make the new binary executable: %w", err)
	}
	if err := replaceBinary(tmp, exePath); err != nil {
		return fmt.Errorf("failed to replace %s: %w", exePath, err)
	}
	return nil
}

// CanWrite reports whether a new binary can be written next to exePath,
// before anything is downloaded.
func CanWrite(exePath string) error {
	f, err := os.CreateTemp(filepath.Dir(exePath), ".drivetek-connect-cli-write-test-*")
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(f.Name())
}
