package service

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/internal/logger"
	"github.com/t1nk333r/drivetek-connect-cli/internal/olm"
	"github.com/t1nk333r/drivetek-connect-cli/internal/svcmgr"
)

// clientServiceName identifies the background service (systemd unit,
// launchd label, or Windows Service name, depending on platform) used to
// run a machine client persistently.
const clientServiceName = svcmgr.ClientServiceName

// The client subcommands target machine clients (explicit --id/--secret,
// no user login) since that's the case that needs to run unattended on a
// server; an interactively-logged-in user's client is expected to be
// started manually.

func clientInstallCmd() *cobra.Command {
	opts := struct {
		ID       string
		Secret   string
		Endpoint string
		OrgID    string
	}{}

	cmd := &cobra.Command{
		Use:   "client",
		Short: "Install and start the client background service",
		Long: `Install a background service for this machine client, then start it
immediately.

Intended for machine clients (--id/--secret), which don't have an
interactively logged-in user to restart them. The service runs
'drivetek-connect up client --attach' on every platform (on Windows inside the
service process itself).`,
		Run: func(cmd *cobra.Command, args []string) {
			envVars := map[string]string{
				"DRIVETEK_CONNECT_CLIENT_ID":     opts.ID,
				"DRIVETEK_CONNECT_CLIENT_SECRET": opts.Secret,
				"DRIVETEK_CONNECT_ENDPOINT":      opts.Endpoint,
			}
			if opts.OrgID != "" {
				envVars["DRIVETEK_CONNECT_ORG"] = opts.OrgID
			}
			// The tunnel's API socket or pipe goes to the user installing
			// it (under sudo, SUDO_UID), besides root/SYSTEM and
			// administrators, so they can run status and down.
			owner, err := olm.InvokingUserOwner()
			if err != nil {
				logger.Error("Error: %v", err)
				os.Exit(1)
			}
			if owner != "" {
				envVars[olm.APIOwnerEnv] = owner
			}

			spec := svcmgr.Spec{
				Name:        clientServiceName,
				DisplayName: "Drivetek Connect CLI Client",
				Description: "Runs 'drivetek-connect up client' persistently in the background",
				// Args is the command the service supervisor runs
				// (--attach runs in the foreground under its control, no
				// self-detaching subprocess/TUI). Credentials always come
				// from the environment rather than the command line so
				// they don't leak into `ps`/Task Manager.
				Args:    []string{"up", "client", "--attach"},
				EnvVars: envVars,
			}

			if err := svcmgr.Install(spec); err != nil {
				logger.Error("Error: %v", err)
				os.Exit(1)
			}

			logger.Success("Installed and started the %s service", clientServiceName)
			logger.Info("Check status with 'drivetek-connect service status client' or follow logs with 'drivetek-connect service logs client -f'")
		},
	}

	cmd.Flags().StringVar(&opts.ID, "id", "", "Client ID")
	cmd.Flags().StringVar(&opts.Secret, "secret", "", "Client secret")
	cmd.Flags().StringVar(&opts.Endpoint, "endpoint", "", "Server endpoint, e.g. https://p.aloqaili.xyz")
	cmd.Flags().StringVar(&opts.OrgID, "org", "", "Organization ID")
	cmd.MarkFlagRequired("id")
	cmd.MarkFlagRequired("secret")
	cmd.MarkFlagRequired("endpoint")

	return cmd
}

func clientUninstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "client",
		Short: "Stop and remove the client background service",
		Run: func(cmd *cobra.Command, args []string) {
			if err := svcmgr.Uninstall(clientServiceName); err != nil {
				logger.Error("Error: %v", err)
				os.Exit(1)
			}
			logger.Success("Removed the %s service", clientServiceName)
		},
	}
}

func clientStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "client",
		Short: "Show the client background service status",
		Run: func(cmd *cobra.Command, args []string) {
			out, err := svcmgr.Status(clientServiceName)
			if err != nil {
				logger.Error("Error: %v", err)
				os.Exit(1)
			}
			fmt.Print(out)
		},
	}
}

func clientLogsCmd() *cobra.Command {
	opts := struct{ Lines int }{}

	cmd := &cobra.Command{
		Use:   "client",
		Short: "Follow the client background service logs",
		Long:  "Stream the client service's log output.",
		Run: func(cmd *cobra.Command, args []string) {
			if err := svcmgr.Follow(clientServiceName, opts.Lines); err != nil {
				logger.Error("Error: %v", err)
				os.Exit(1)
			}
		},
	}

	cmd.Flags().IntVarP(&opts.Lines, "lines", "n", 20, "Number of prior lines to show before following")

	return cmd
}
