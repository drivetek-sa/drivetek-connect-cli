package version

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/internal/logger"
	versionpkg "github.com/t1nk333r/drivetek-connect-cli/internal/version"
)

func VersionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the version number",
		Long:  "Print the version number and check for updates",
		Run: func(cmd *cobra.Command, args []string) {
			versionMain()
		},
	}

	return cmd
}

func versionMain() {
	fmt.Println(versionpkg.Display())

	// Check for updates
	latest, err := versionpkg.CheckForUpdate()
	if err != nil {
		// Silently fail - don't show error to user for update check failures
		return
	}

	if latest != nil {
		logger.Warning("\nA new version is available: %s (current: %s)", latest.TagName, versionpkg.Display())
		if latest.URL != "" {
			logger.Info("Release: %s", latest.URL)
		}
		fmt.Println()
		logger.Info("Run 'drivetek-connect update' to update to the latest version")
	}
}
