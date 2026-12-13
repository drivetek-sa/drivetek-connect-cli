package companion

import "runtime"

const (
	// The Drivetek Connect apps moved the names the CLI finds them by
	// (sockets, folders, agent names) to their current form in 1.4.
	windowsMinDesktopAppVersion = "1.4"
	darwinMinDesktopAppVersion  = "1.4"
	linuxMinDesktopAppVersion   = "1.4"
)

// RequiredDesktopAppVersion returns the minimum desktop app version required for companion mode on this platform.
func RequiredDesktopAppVersion() string {
	switch runtime.GOOS {
	case "windows":
		return windowsMinDesktopAppVersion
	case "darwin":
		return darwinMinDesktopAppVersion
	case "linux":
		return linuxMinDesktopAppVersion
	default:
		return ""
	}
}
