package version

// Number is the Drivetek Connect version all the Drivetek apps share and
// release together ("1.4", "1.5"...). The release workflow sets it from the
// dtc-cli-X.Y tag via -ldflags (see the Makefile's VERSION):
//
//	go build -ldflags "-X github.com/t1nk333r/drivetek-connect-cli/internal/version.Number=<version>"
//
// A plain `go build` leaves it as "dev". The update check compares it with
// the fork's GitHub releases.
var Number = "dev"

// Upstream is the fosrl/cli release this build is rebased on, from the
// UPSTREAM_VERSION file through the Makefile ("0.24.3"). Empty in a plain
// `go build`.
var Upstream = ""

// Display is the version as shown: "1.4 - 0.24.3".
func Display() string {
	if Upstream == "" {
		return Number
	}
	return Number + " - " + Upstream
}

// Reported is the version the server sees as the CLI's own (newt's agent
// version, olm's client version): the upstream release, as from the stock
// CLI, so the server compares like with like.
func Reported() string {
	if Upstream == "" {
		return Number
	}
	return Upstream
}
