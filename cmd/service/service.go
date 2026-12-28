// Package service implements `drivetek-connect service`, which installs, removes,
// and monitors background services that keep `drivetek-connect up site` or
// `drivetek-connect up client` running persistently - restarting them automatically
// if they crash or the machine reboots. This mirrors the "Systemd Service"
// install instructions shown for the standalone newt/olm binaries, but
// driven from the CLI itself and backed by systemd, launchd, or a Windows
// Service depending on platform (see internal/svcmgr).
package service

import "github.com/spf13/cobra"

// ServiceCmd returns the `service` command tree:
//
//	drivetek-connect service install site|client|exit-node
//	drivetek-connect service uninstall site|client|exit-node
//	drivetek-connect service status site|client|exit-node
//	drivetek-connect service logs site|client|exit-node
func ServiceCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "service",
		Short: "Manage background services that keep a site, client or exit node running persistently",
		Long: `Install, remove, and monitor background services that run 'drivetek-connect up site',
'drivetek-connect up client' or 'drivetek-connect up exit-node' persistently,
restarting them automatically if they crash or the machine reboots.

Backed by systemd on Linux, launchd on macOS, and a Windows Service on
Windows. Must be run as root (Linux/macOS) or from an elevated prompt
(Windows). The client (machine client) service isn't available on Windows
yet, since 'drivetek-connect up client' itself doesn't support Windows.`,
	}

	cmd.AddCommand(installCmd())
	cmd.AddCommand(uninstallCmd())
	cmd.AddCommand(statusCmd())
	cmd.AddCommand(logsCmd())

	return cmd
}

func installCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install and start a background service",
	}

	cmd.AddCommand(siteInstallCmd())
	cmd.AddCommand(clientInstallCmd())
	cmd.AddCommand(exitNodeInstallCmd())

	return cmd
}

func uninstallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Stop and remove a background service",
	}

	cmd.AddCommand(siteUninstallCmd())
	cmd.AddCommand(clientUninstallCmd())
	cmd.AddCommand(exitNodeUninstallCmd())

	return cmd
}

func statusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show a background service's status",
	}

	cmd.AddCommand(siteStatusCmd())
	cmd.AddCommand(clientStatusCmd())
	cmd.AddCommand(exitNodeStatusCmd())

	return cmd
}

func logsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Follow a background service's logs",
	}

	cmd.AddCommand(siteLogsCmd())
	cmd.AddCommand(clientLogsCmd())
	cmd.AddCommand(exitNodeLogsCmd())

	return cmd
}
