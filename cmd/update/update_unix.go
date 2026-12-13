//go:build !windows

package update

import (
	"context"
	"errors"
	"os"

	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/internal/logger"
	"github.com/t1nk333r/drivetek-connect-cli/internal/selfupdate"
	versionpkg "github.com/t1nk333r/drivetek-connect-cli/internal/version"
)

func UpdateCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update Drivetek Connect CLI to the latest version",
		Long: "Update Drivetek Connect CLI to the latest release on GitHub (" + versionpkg.Repo + "),\n" +
			"checked against the release's " + versionpkg.ChecksumsAsset + ", replacing this binary in place.",
		Run: func(cmd *cobra.Command, args []string) {
			if err := updateMain(cmd.Context(), force); err != nil {
				os.Exit(1)
			}
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "Reinstall the latest release even if this version is the same or newer")

	return cmd
}

func updateMain(ctx context.Context, force bool) error {
	if ctx == nil {
		ctx = context.Background()
	}

	exePath, err := selfupdate.Executable()
	if err != nil {
		logger.Error("%v", err)
		return err
	}
	logger.Debug("Current executable path: %s", exePath)

	logger.Info("Checking the latest release of %s...", versionpkg.Repo)
	rel, err := versionpkg.LatestRelease(ctx)
	if err != nil {
		logger.Error("Failed to get the latest release: %v", err)
		return err
	}

	// A dev build counts as older than any release: asking to update it
	// installs the latest.
	if !force && versionpkg.Number != "dev" && !versionpkg.Newer(versionpkg.Number, rel.Version) {
		logger.Success("Drivetek Connect CLI %s is up to date (latest release: %s)", versionpkg.Display(), rel.Version)
		return nil
	}

	if err := selfupdate.CanWrite(exePath); err != nil {
		logger.Error("Cannot replace %s: %v", exePath, err)
		if errors.Is(err, os.ErrPermission) {
			logger.Info("Run it again with sudo: sudo %s update", exePath)
		}
		return err
	}

	logger.Info("Installing %s (%s) to %s...", rel.Version, versionpkg.CurrentAssetName(), exePath)
	if err := selfupdate.Install(ctx, rel, exePath); err != nil {
		logger.Error("Failed to update Drivetek Connect CLI: %v", err)
		return err
	}

	logger.Success("Drivetek Connect CLI updated to %s", rel.Version)
	logger.Info("Restart running tunnels and services to use the new version.")

	return nil
}
