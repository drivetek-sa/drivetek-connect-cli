package service

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/internal/enrollment"
	"github.com/t1nk333r/drivetek-connect-cli/internal/logger"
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
		ID             string
		Secret         string
		Endpoint       string
		OrgID          string
		EnrollmentKey  string
		EnrollmentName string
	}{}

	cmd := &cobra.Command{
		Use:   "client",
		Short: "Install and start the client background service",
		Long: `Install a background service for this machine client, then start it
immediately.

Intended for machine clients (--id/--secret), which don't have an
interactively logged-in user to restart them. With --enrollment-key instead,
the machine enrolls once now (or reuses the client an earlier enrollment with
the same key made) and the service gets that client's credentials. The service runs
'drivetek-connect up client --attach' on every platform (on Windows inside the
service process itself).`,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if opts.EnrollmentKey == "" {
				if opts.ID == "" || opts.Secret == "" {
					return errors.New("pass --id and --secret, or --enrollment-key")
				}
				return nil
			}
			path, err := enrollment.FilePath()
			if err != nil {
				return err
			}
			name := opts.EnrollmentName
			if name == "" {
				name = enrollment.DefaultName()
			}
			creds, isNew, err := enrollment.Resolve(path, opts.Endpoint, opts.EnrollmentKey, name, enrollment.EnrollWithAPI)
			if err != nil {
				if creds.OlmID == "" {
					return err
				}
				// The service keeps the credentials in its environment, so
				// it runs; only a second install with this key would enroll
				// again.
				logger.Warning("%v", err)
			}
			if isNew {
				logger.Success("Enrolled this machine as client %s in organization %s", creds.NiceID, creds.OrgID)
			} else {
				logger.Info("Using client %s, enrolled with this key on %s", creds.NiceID, creds.EnrolledAt)
			}
			opts.ID, opts.Secret = creds.OlmID, creds.Secret
			if opts.OrgID == "" {
				opts.OrgID = creds.OrgID
			}
			return nil
		},
		Run: func(cmd *cobra.Command, args []string) {
			envVars := map[string]string{
				"DRIVETEK_CONNECT_CLIENT_ID":     opts.ID,
				"DRIVETEK_CONNECT_CLIENT_SECRET": opts.Secret,
				"DRIVETEK_CONNECT_ENDPOINT":      opts.Endpoint,
			}
			if opts.OrgID != "" {
				envVars["DRIVETEK_CONNECT_ORG"] = opts.OrgID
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
	cmd.Flags().StringVar(&opts.Endpoint, "endpoint", "", "Server endpoint, e.g. https://connect.aloqaili.xyz")
	cmd.Flags().StringVar(&opts.OrgID, "org", "", "Organization ID")
	cmd.Flags().StringVar(&opts.EnrollmentKey, "enrollment-key", "", "Machine enrollment `key`, instead of --id and --secret: enroll this machine with it (once) and install the service with the client it makes")
	cmd.Flags().StringVar(&opts.EnrollmentName, "enrollment-name", "", "Name of the machine client --enrollment-key makes (default: this host's name)")
	cmd.MarkFlagsMutuallyExclusive("enrollment-key", "id")
	cmd.MarkFlagsMutuallyExclusive("enrollment-key", "secret")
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
