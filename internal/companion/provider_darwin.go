//go:build darwin

package companion

import (
	"path/filepath"

	"github.com/t1nk333r/drivetek-connect-cli/internal/config"
)

// darwinAppName is the Mac app's Application Support folder, which holds its
// accounts.json and the cli.sock it answers secrets requests on.
const darwinAppName = "DrivetekConnect"

func platformProvider() Provider {
	// The original user's home, so the CLI under sudo still finds their app.
	dataDir := ""
	if home, err := config.UserHomeDir(); err == nil {
		dataDir = filepath.Join(home, "Library", "Application Support", darwinAppName)
	}
	return desktopProvider{
		defaultDataDir: dataDir,
		secrets:        newSocketSecretsClient,
	}
}
