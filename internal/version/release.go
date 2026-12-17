package version

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
)

const (
	// Repo is the only place the CLI updates from: the GitHub releases of
	// the Drivetek fork.
	Repo = "drivetek-sa/drivetek-connect-cli"
	// TagPrefix starts every release tag: dtc-cli-1.4 is version 1.4.
	TagPrefix = "dtc-cli-"
	// ChecksumsAsset lists the SHA-256 of every other asset of a release,
	// in sha256sum's format. Downloads are checked against it.
	ChecksumsAsset = "SHA256SUMS"
	// AssetPrefix starts every binary asset: drivetek-connect_linux_amd64,
	// drivetek-connect_windows_amd64.exe.
	AssetPrefix = "drivetek-connect_"
	// WindowsInstallerAsset is the MSI that installs the Windows binary.
	WindowsInstallerAsset = "drivetek-connect_windows_installer.msi"
)

// githubAPI is the GitHub REST API base; a variable so tests can point it at
// a local server.
var githubAPI = "https://api.github.com"

// releaseDownloadPrefix starts the download URL of every asset of the fork's
// releases. Nothing outside it is ever downloaded.
const releaseDownloadPrefix = "https://github.com/" + Repo + "/releases/download/"

// Release is a published release of the fork.
type Release struct {
	Tag     string            // dtc-cli-1.4
	Version string            // 1.4
	URL     string            // release page
	Assets  map[string]string // asset name -> download URL
}

type githubRelease struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// UserAgent is the HTTP user agent of every request the CLI makes:
// drivetek-connect-cli/<Drivetek version>.
func UserAgent() string {
	return "drivetek-connect-cli/" + Number
}

// IsReleaseURL reports whether u downloads an asset of one of the fork's
// releases. Update URLs that aren't (such as the fosrl/cli downloads the
// stock server hands CLI sites) are ignored.
func IsReleaseURL(u string) bool {
	if !strings.HasPrefix(u, releaseDownloadPrefix) {
		return false
	}
	rest := strings.TrimPrefix(u, releaseDownloadPrefix)
	// <tag>/<asset>, nothing more: no "..", no query.
	parts := strings.Split(rest, "/")
	return len(parts) == 2 && strings.HasPrefix(parts[0], TagPrefix) && parts[1] != "" &&
		!strings.ContainsAny(rest, "?#") && !strings.Contains(rest, "..")
}

// LatestRelease returns the newest published (non-draft, non-prerelease)
// release of the fork.
func LatestRelease(ctx context.Context) (*Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	url := fmt.Sprintf("%s/repos/%s/releases/latest", githubAPI, Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", UserAgent())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch the latest release: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("GitHub returned %d for the latest release: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var gr githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&gr); err != nil {
		return nil, fmt.Errorf("failed to parse the latest release: %w", err)
	}
	return parseRelease(gr)
}

func parseRelease(gr githubRelease) (*Release, error) {
	if gr.Draft || gr.Prerelease {
		return nil, fmt.Errorf("release %s is not published", gr.TagName)
	}
	if !strings.HasPrefix(gr.TagName, TagPrefix) {
		return nil, fmt.Errorf("latest release %q is not a %sX.Y release", gr.TagName, TagPrefix)
	}
	rel := &Release{
		Tag:     gr.TagName,
		Version: strings.TrimPrefix(gr.TagName, TagPrefix),
		URL:     gr.HTMLURL,
		Assets:  make(map[string]string, len(gr.Assets)),
	}
	for _, a := range gr.Assets {
		if IsReleaseURL(a.URL) {
			rel.Assets[a.Name] = a.URL
		}
	}
	return rel, nil
}

// AssetName is the binary asset for goos/goarch, as the release workflow
// names them: drivetek-connect_<os>_<arch>[.exe], with arm32 (ARMv7) and
// arm32v6 for 32-bit ARM.
func AssetName(goos, goarch, goarm string) string {
	arch := goarch
	if goarch == "arm" {
		arch = "arm32"
		if goarm == "6" || goarm == "5" {
			arch = "arm32v6"
		}
	}
	name := AssetPrefix + goos + "_" + arch
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

// CurrentAssetName is the binary asset matching this build.
func CurrentAssetName() string {
	goarm := ""
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "GOARM" {
				goarm = strings.SplitN(s.Value, ",", 2)[0]
			}
		}
	}
	return AssetName(runtime.GOOS, runtime.GOARCH, goarm)
}

// Newer reports whether latest is a newer Drivetek version than current.
// A dev build (or any version that doesn't parse) is never "older": it
// doesn't update itself unless asked to.
func Newer(current, latest string) bool {
	cmp, err := CompareVersions(current, latest)
	return err == nil && cmp < 0
}
