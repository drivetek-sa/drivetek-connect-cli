package service

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/up/site"
	"github.com/t1nk333r/drivetek-connect-cli/internal/logger"
	"github.com/t1nk333r/drivetek-connect-cli/internal/svcmgr"
)

const exitNodeServiceName = svcmgr.ExitNodeServiceName

func exitNodeInstallCmd() *cobra.Command {
	var configFile string

	cmd := &cobra.Command{
		Use:   "exit-node",
		Short: "Install and start this device's exit node background service",
		Long: `Install a background service that runs 'drivetek-connect up exit-node', then
start it immediately.

It uses the credentials 'drivetek-connect exit-node offer' saved, or those in
--config-file (a JSON file with "endpoint", "id" and "secret").`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if configFile == "" {
				// Under sudo this is the invoking user's folder, which the
				// service, running as root, wouldn't look in by itself.
				path, err := site.ExitNodeConfigFile()
				if err != nil {
					return err
				}
				if _, err := os.Stat(path); err != nil {
					return fmt.Errorf("no exit node credentials here (%w); run 'drivetek-connect exit-node offer' first", err)
				}
				configFile = path
			}
			path, err := filepath.Abs(configFile)
			if err != nil {
				return fmt.Errorf("resolving --config-file: %w", err)
			}
			if _, err := os.Stat(path); err != nil {
				return fmt.Errorf("--config-file: %w", err)
			}
			err = svcmgr.Install(svcmgr.Spec{
				Name:        exitNodeServiceName,
				DisplayName: "Drivetek Connect CLI Exit Node",
				Description: "Runs 'drivetek-connect up exit-node' persistently in the background",
				Args:        []string{"up", "exit-node"},
				EnvVars:     map[string]string{"CONFIG_FILE": path},
			})
			if err != nil {
				return err
			}
			logger.Success("Installed and started the %s service", exitNodeServiceName)
			logger.Info("Check status with 'drivetek-connect service status exit-node' or follow logs with 'drivetek-connect service logs exit-node'")
			return nil
		},
	}

	cmd.Flags().StringVar(&configFile, "config-file", "", "Path to a file with the exit node's credentials")

	return cmd
}

func exitNodeUninstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "exit-node",
		Short: "Stop and remove the exit node background service",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := svcmgr.Uninstall(exitNodeServiceName); err != nil {
				return err
			}
			logger.Success("Removed the %s service", exitNodeServiceName)
			return nil
		},
	}
}

func exitNodeStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "exit-node",
		Short: "Show the exit node background service status",
		RunE: func(cmd *cobra.Command, args []string) error {
			out, err := svcmgr.Status(exitNodeServiceName)
			if err != nil {
				return err
			}
			fmt.Print(out)
			return nil
		},
	}
}

func exitNodeLogsCmd() *cobra.Command {
	var lines int

	cmd := &cobra.Command{
		Use:   "exit-node",
		Short: "Follow the exit node background service logs",
		RunE: func(cmd *cobra.Command, args []string) error {
			return svcmgr.Follow(exitNodeServiceName, lines)
		},
	}

	cmd.Flags().IntVarP(&lines, "lines", "n", 20, "Number of prior lines to show before following")

	return cmd
}
