//go:build windows

package companion

import (
	"os"
	"path/filepath"
)

// windowsAppName is the desktop app's folder in %LOCALAPPDATA%, which holds
// its accounts.json.
const windowsAppName = "DrivetekConnect"

func platformProvider() Provider {
	appData := os.Getenv("LOCALAPPDATA")
	if appData == "" {
		appData = os.Getenv("APPDATA")
	}
	return desktopProvider{
		defaultDataDir: filepath.Join(appData, windowsAppName),
		secrets: func(string) SecretsClient {
			return newPipeSecretsClient()
		},
	}
}
