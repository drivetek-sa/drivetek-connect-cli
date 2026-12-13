//go:build windows

package update

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"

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
		Long: "Update Drivetek Connect CLI by downloading the latest Windows installer from GitHub (" + versionpkg.Repo + "),\n" +
			"checked against the release's " + versionpkg.ChecksumsAsset + ", and starting it.",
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

	logger.Info("Checking the latest release of %s...", versionpkg.Repo)
	rel, err := versionpkg.LatestRelease(ctx)
	if err != nil {
		logger.Error("Failed to get the latest release: %v", err)
		return err
	}

	if !force && versionpkg.Number != "dev" && !versionpkg.Newer(versionpkg.Number, rel.Version) {
		logger.Success("Drivetek Connect CLI %s is up to date (latest release: %s)", versionpkg.Display(), rel.Version)
		return nil
	}

	logger.Info("This will download %s %s to a temporary folder, then start the Windows installer.", versionpkg.WindowsInstallerAsset, rel.Version)
	logger.Info("Press Enter to confirm...")
	if err := waitForEnter(); err != nil {
		logger.Error("Failed to read confirmation input: %v", err)
		return err
	}

	tempDir, err := os.MkdirTemp("", "drivetek-connect-cli-update-*")
	if err != nil {
		logger.Error("Failed to create temp dir: %v", err)
		return err
	}

	logger.Info("Downloading %s from release %s...", versionpkg.WindowsInstallerAsset, rel.Tag)
	downloaded, err := selfupdate.Download(ctx, rel, versionpkg.WindowsInstallerAsset, tempDir)
	if err != nil {
		logger.Error("Failed to download the installer: %v", err)
		logger.Info("Release page: %s", rel.URL)
		return err
	}
	installerPath := filepath.Join(tempDir, versionpkg.WindowsInstallerAsset)
	if err := os.Rename(downloaded, installerPath); err != nil {
		logger.Error("Failed to prepare the installer: %v", err)
		return err
	}
	logger.Info("Checksum verified against %s", versionpkg.ChecksumsAsset)

	logger.Info("Launching installer: %s", installerPath)
	msiExecPath := filepath.Join(os.Getenv("WINDIR"), "System32", "msiexec.exe")
	if _, statErr := os.Stat(msiExecPath); statErr != nil {
		msiExecPath = "msiexec.exe"
	}

	// Start detached so the update command can exit while installer continues.
	installCmd := exec.Command(msiExecPath, "/i", installerPath)
	installCmd.Stdout = os.Stdout
	installCmd.Stderr = os.Stderr
	if err := installCmd.Start(); err != nil {
		logger.Error("Failed to start installer: %v", err)
		return err
	}

	logger.Success("Installer launched. Follow the MSI prompts to complete update.")

	return nil
}

func waitForEnter() error {
	reader := bufio.NewReader(os.Stdin)
	_, err := reader.ReadString('\n')
	return err
}
