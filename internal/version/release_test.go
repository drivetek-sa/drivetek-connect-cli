package version

import "testing"

func TestDisplayAndReported(t *testing.T) {
	defer func(n, u string) { Number, Upstream = n, u }(Number, Upstream)

	Number, Upstream = "1.4", "0.24.3"
	if got := Display(); got != "1.4 - 0.24.3" {
		t.Fatalf("Display() = %q", got)
	}
	// The server sees the upstream version, as from the stock CLI.
	if got := Reported(); got != "0.24.3" {
		t.Fatalf("Reported() = %q", got)
	}
	if got := UserAgent(); got != "drivetek-connect-cli/1.4" {
		t.Fatalf("UserAgent() = %q", got)
	}

	// A plain go build has no upstream version.
	Number, Upstream = "dev", ""
	if Display() != "dev" || Reported() != "dev" {
		t.Fatalf("plain build: %q, %q", Display(), Reported())
	}
}

func TestIsReleaseURL(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want bool
	}{
		{"https://github.com/drivetek-sa/drivetek-connect-cli/releases/download/dtc-cli-1.4/drivetek-connect_linux_amd64", true},
		{"https://github.com/drivetek-sa/drivetek-connect-cli/releases/download/dtc-cli-1.4/SHA256SUMS", true},
		// What the stock server hands CLI sites.
		{"https://github.com/fosrl/cli/releases/download/0.24.3/cli_linux_amd64", false},
		{"https://static.example.net/cli/cli_linux_amd64", false},
		// Lookalikes.
		{"https://github.com/drivetek-sa/drivetek-connect-cli-evil/releases/download/dtc-cli-1.4/x", false},
		{"http://github.com/t1nk333r/drivetek-connect-cli/releases/download/dtc-cli-1.4/x", false},
		{"https://github.com/drivetek-sa/drivetek-connect-cli/releases/download/1.4/x", false},
		{"https://github.com/drivetek-sa/drivetek-connect-cli/releases/download/dtc-cli-1.4/../x", false},
		{"https://github.com/drivetek-sa/drivetek-connect-cli/releases/download/dtc-cli-1.4/x?y", false},
		{"https://github.com/drivetek-sa/drivetek-connect-cli/releases/download/dtc-cli-1.4/", false},
		{"", false},
	} {
		if got := IsReleaseURL(tc.url); got != tc.want {
			t.Errorf("IsReleaseURL(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestAssetName(t *testing.T) {
	for _, tc := range []struct{ goos, goarch, goarm, want string }{
		{"linux", "amd64", "", "drivetek-connect_linux_amd64"},
		{"linux", "arm64", "", "drivetek-connect_linux_arm64"},
		{"linux", "arm", "7", "drivetek-connect_linux_arm32"},
		{"linux", "arm", "6", "drivetek-connect_linux_arm32v6"},
		{"linux", "riscv64", "", "drivetek-connect_linux_riscv64"},
		{"darwin", "arm64", "", "drivetek-connect_darwin_arm64"},
		{"windows", "amd64", "", "drivetek-connect_windows_amd64.exe"},
	} {
		if got := AssetName(tc.goos, tc.goarch, tc.goarm); got != tc.want {
			t.Errorf("AssetName(%s, %s, %s) = %q, want %q", tc.goos, tc.goarch, tc.goarm, got, tc.want)
		}
	}
}

func TestParseRelease(t *testing.T) {
	gr := githubRelease{TagName: "dtc-cli-1.4", HTMLURL: "https://github.com/drivetek-sa/drivetek-connect-cli/releases/tag/dtc-cli-1.4"}
	gr.Assets = append(gr.Assets,
		struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		}{"SHA256SUMS", "https://github.com/drivetek-sa/drivetek-connect-cli/releases/download/dtc-cli-1.4/SHA256SUMS"},
		struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		}{"elsewhere", "https://example.com/elsewhere"},
	)
	rel, err := parseRelease(gr)
	if err != nil {
		t.Fatal(err)
	}
	if rel.Version != "1.4" || rel.Tag != "dtc-cli-1.4" {
		t.Fatalf("got %+v", rel)
	}
	if _, ok := rel.Assets["SHA256SUMS"]; !ok {
		t.Fatal("SHA256SUMS missing")
	}
	if _, ok := rel.Assets["elsewhere"]; ok {
		t.Fatal("an asset outside the fork's releases was kept")
	}

	for _, bad := range []githubRelease{
		{TagName: "0.24.3"},
		{TagName: "dtc-1.4"},
		{TagName: "dtc-cli-1.5", Prerelease: true},
	} {
		if _, err := parseRelease(bad); err == nil {
			t.Errorf("parseRelease(%+v) accepted", bad)
		}
	}
}

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		current, latest string
		want            bool
	}{
		{"1.4", "1.5", true},
		{"1.4", "1.10", true},
		{"1.10", "1.9", false},
		{"1.4", "1.4", false},
		{"dev", "1.4", false},
	} {
		if got := Newer(tc.current, tc.latest); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.want)
		}
	}
}
