package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/t1nk333r/drivetek-connect-cli/internal/version"
)

func TestParseChecksums(t *testing.T) {
	a := strings.Repeat("a", 64)
	b := strings.Repeat("B", 64)
	sums, err := ParseChecksums(a + "  drivetek-connect_linux_amd64\n" + b + " *drivetek-connect_windows_amd64.exe\n\n")
	if err != nil {
		t.Fatal(err)
	}
	if sums["drivetek-connect_linux_amd64"] != a {
		t.Errorf("linux sum = %q", sums["drivetek-connect_linux_amd64"])
	}
	if sums["drivetek-connect_windows_amd64.exe"] != strings.ToLower(b) {
		t.Errorf("windows sum = %q", sums["drivetek-connect_windows_amd64.exe"])
	}

	for _, bad := range []string{
		"",
		"nothex  file\n",
		strings.Repeat("a", 63) + "  file\n",
		a + "\n",
	} {
		if _, err := ParseChecksums(bad); err == nil {
			t.Errorf("ParseChecksums(%q) accepted", bad)
		}
	}
}

func TestDownloadRefusesUnverifiable(t *testing.T) {
	useTestKey(t)
	dir := t.TempDir()
	base := "https://github.com/t1nk333r/drivetek-connect-cli/releases/download/dtc-cli-1.4/"

	// No SHA256SUMS: nothing is downloaded.
	rel := &version.Release{Tag: "dtc-cli-1.4", Assets: map[string]string{
		"drivetek-connect_linux_amd64": base + "drivetek-connect_linux_amd64",
	}}
	if _, err := Download(context.Background(), rel, "drivetek-connect_linux_amd64", dir); err == nil ||
		!strings.Contains(err.Error(), version.ChecksumsAsset) {
		t.Fatalf("Download without %s: %v", version.ChecksumsAsset, err)
	}

	// No SHA256SUMS.sig: nothing is downloaded either.
	rel.Assets[version.ChecksumsAsset] = base + version.ChecksumsAsset
	if _, err := Download(context.Background(), rel, "drivetek-connect_linux_amd64", dir); err == nil ||
		!strings.Contains(err.Error(), SignatureAsset) {
		t.Fatalf("Download without %s: %v", SignatureAsset, err)
	}

	// An asset URL outside the fork's releases is refused before any request.
	err := download(context.Background(), "https://github.com/fosrl/cli/releases/download/0.24.3/cli_linux_amd64", &strings.Builder{}, 0)
	if err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("download of a fosrl URL: %v", err)
	}
}

// fakeGitHub serves release assets by URL in place of the network.
type fakeGitHub map[string]string

func (f fakeGitHub) RoundTrip(req *http.Request) (*http.Response, error) {
	body, ok := f[req.URL.String()]
	status := http.StatusOK
	if !ok {
		status = http.StatusNotFound
	}
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{},
		Request:    req,
	}, nil
}

func TestInstall(t *testing.T) {
	base := "https://github.com/t1nk333r/drivetek-connect-cli/releases/download/dtc-cli-1.5/"
	asset := version.CurrentAssetName()
	newBinary := "#!/bin/sh\necho new\n"
	sum := sha256.Sum256([]byte(newBinary))

	rel := &version.Release{Tag: "dtc-cli-1.5", Version: "1.5", Assets: map[string]string{
		asset:                  base + asset,
		version.ChecksumsAsset: base + version.ChecksumsAsset,
		SignatureAsset:         base + SignatureAsset,
	}}
	sign := useTestKey(t)

	defer func(rt http.RoundTripper) { http.DefaultTransport = rt }(http.DefaultTransport)

	dir := t.TempDir()
	exe := filepath.Join(dir, "drivetek-connect")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	// A wrong checksum leaves the old binary alone and nothing behind.
	badSums := "# release dtc-cli-1.5\n" + strings.Repeat("0", 64) + "  " + asset + "\n"
	http.DefaultTransport = fakeGitHub{
		base + asset:                  newBinary,
		base + version.ChecksumsAsset: badSums,
		base + SignatureAsset:         sign(badSums),
	}
	if err := Install(context.Background(), rel, exe); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("Install with a bad checksum: %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old" {
		t.Fatalf("binary replaced despite a bad checksum: %q", got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("left files behind: %v", entries)
	}

	goodSums := "# release dtc-cli-1.5\n" + hex.EncodeToString(sum[:]) + "  " + asset + "\n"

	// The right checksum with a signature that doesn't match is refused.
	http.DefaultTransport = fakeGitHub{
		base + asset:                  newBinary,
		base + version.ChecksumsAsset: goodSums,
		base + SignatureAsset:         sign(badSums),
	}
	if err := Install(context.Background(), rel, exe); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("Install with a bad signature: %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old" {
		t.Fatalf("binary replaced despite a bad signature: %q", got)
	}

	// A signed SHA256SUMS of another release is refused.
	otherSums := "# release dtc-cli-1.4\n" + hex.EncodeToString(sum[:]) + "  " + asset + "\n"
	http.DefaultTransport = fakeGitHub{
		base + asset:                  newBinary,
		base + version.ChecksumsAsset: otherSums,
		base + SignatureAsset:         sign(otherSums),
	}
	if err := Install(context.Background(), rel, exe); err == nil || !strings.Contains(err.Error(), "not for release dtc-cli-1.5") {
		t.Fatalf("Install with another release's SHA256SUMS: %v", err)
	}

	// The right checksum, signed, installs it.
	http.DefaultTransport = fakeGitHub{
		base + asset:                  newBinary,
		base + version.ChecksumsAsset: goodSums,
		base + SignatureAsset:         sign(goodSums),
	}
	if err := Install(context.Background(), rel, exe); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); string(got) != newBinary {
		t.Fatalf("binary not replaced: %q", got)
	}
}
