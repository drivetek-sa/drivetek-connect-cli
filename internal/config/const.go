package config

// ManagedBy identifies the package manager managing this binary (e.g., "nix", "brew", "apt").
// Defaults to "none", indicating the CLI manages its own updates internally.
//
// This value can be overridden at build time using ldflags:
//
//	go build -ldflags "-X github.com/t1nk333r/drivetek-connect-cli/internal/config.ManagedBy=<manager>"
var ManagedBy = "none"

func IsExternallyManaged() bool {
	return ManagedBy != "none"
}

// ConfigDirName names the CLI's directories: the per-user
// ~/.config/drivetek-connect-cli and, on Linux, the system-wide
// /etc/drivetek-connect-cli.
const ConfigDirName = "drivetek-connect-cli"
