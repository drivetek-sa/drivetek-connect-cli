package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/apply"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/auth"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/auth/login"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/auth/logout"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/authdaemon"
	companioncmd "github.com/t1nk333r/drivetek-connect-cli/cmd/companion"
	configcmd "github.com/t1nk333r/drivetek-connect-cli/cmd/config"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/configure"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/down"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/list"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/logs"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/resetdns"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/scp"
	selectcmd "github.com/t1nk333r/drivetek-connect-cli/cmd/select"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/service"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/ssh"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/status"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/up"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/update"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/version"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/watchdog"
	"github.com/t1nk333r/drivetek-connect-cli/internal/api"
	"github.com/t1nk333r/drivetek-connect-cli/internal/companion"
	"github.com/t1nk333r/drivetek-connect-cli/internal/config"
	"github.com/t1nk333r/drivetek-connect-cli/internal/logger"
	"github.com/t1nk333r/drivetek-connect-cli/internal/notice"
	versionpkg "github.com/t1nk333r/drivetek-connect-cli/internal/version"
)

// Initialize a root Cobra command.
//
// Set initResources to false when generating documentation to avoid
// parsing configuration files and instantiating the API client, among
// other such external resources. This is to avoid depending on external
// state when doing doc generation.
func RootCommand(initResources bool) (*cobra.Command, error) {
	cmd := &cobra.Command{
		Use:          "drivetek-connect",
		Short:        "Drivetek Connect CLI",
		SilenceUsage: true,
		CompletionOptions: cobra.CompletionOptions{
			HiddenDefaultCmd: true,
		},
		PersistentPreRunE: mainCommandPreRun,
	}

	cmd.AddCommand(auth.AuthCommand())
	if authDaemonCmd := authdaemon.AuthDaemonCmd(); authDaemonCmd != nil {
		cmd.AddCommand(authDaemonCmd)
	}
	cmd.AddCommand(apply.ApplyCommand())
	if companionCmd := companioncmd.CompanionCmd(); companionCmd != nil {
		cmd.AddCommand(companionCmd)
	}
	cmd.AddCommand(selectcmd.SelectCmd())
	cmd.AddCommand(list.ListCmd())
	cmd.AddCommand(configcmd.ConfigCmd())
	cmd.AddCommand(configure.ConfigureCmd())

	// Platform-specific commands - nil on unsupported platforms
	if upCmd := up.UpCmd(); upCmd != nil {
		cmd.AddCommand(upCmd)
	}
	if downCmd := down.DownCmd(); downCmd != nil {
		cmd.AddCommand(downCmd)
	}
	if logsCmd := logs.LogsCmd(); logsCmd != nil {
		cmd.AddCommand(logsCmd)
	}
	if statusCmd := status.StatusCmd(); statusCmd != nil {
		cmd.AddCommand(statusCmd)
	}
	if resetDNSCmd := resetdns.ResetDNSCmd(); resetDNSCmd != nil {
		cmd.AddCommand(resetDNSCmd)
	}
	if watchdogCmd := watchdog.WatchdogCmd(); watchdogCmd != nil {
		cmd.AddCommand(watchdogCmd)
	}

	cmd.AddCommand(service.ServiceCmd())
	cmd.AddCommand(ssh.SSHCmd())
	cmd.AddCommand(scp.SCPCmd())
	cmd.AddCommand(update.UpdateCmd())
	cmd.AddCommand(version.VersionCmd())
	cmd.AddCommand(login.LoginCmd())
	cmd.AddCommand(logout.LogoutCmd())

	if !initResources {
		return cmd, nil
	}

	cfg, err := config.LoadConfig()
	if err != nil {
		return nil, err
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	logger.InitLogger(cfg.LogLevel)

	ctx := context.Background()
	ctx = config.WithConfig(ctx, cfg)
	cmd.SetContext(ctx)

	return cmd, nil
}

func commandNeedsAuthInit(cmd *cobra.Command) bool {
	// `up site` runs Newt standalone, exactly like the newt binary itself -
	// it takes its own id/secret/endpoint and never needs a Drivetek Connect
	// account or the companion daemon.
	if cmd.Name() == "site" && commandHasAncestor(cmd, "up") {
		return false
	}
	// `service` installs/manages systemd units and always takes its own
	// id/secret/endpoint (site) or id/secret (client) explicitly, so it
	// never needs a Drivetek Connect account or the companion daemon either.
	if cmd.Name() == "service" || commandHasAncestor(cmd, "service") {
		return false
	}
	for c := cmd; c != nil; c = c.Parent() {
		if c.Name() == "companion" || c.Name() == "config" {
			return false
		}
	}
	return true
}

func commandNeedsCompanionReady(cmd *cobra.Command) bool {
	if !commandNeedsAuthInit(cmd) {
		return false
	}
	return !commandExemptFromCompanionReady(cmd)
}

func commandExemptFromCompanionReady(cmd *cobra.Command) bool {
	switch cmd.Name() {
	case "version", "update", "login", "logout", "account", "org":
		return true
	}

	if cmd.Name() == "status" && commandHasAncestor(cmd, "auth") {
		return true
	}

	// A machine client (`up client` with its own id/secret) never uses the
	// desktop app's account, so it must not wait for the desktop app to be
	// ready. This matters under a service, which runs as SYSTEM/root where
	// the desktop app is never logged in.
	if cmd.Name() == "client" && commandHasAncestor(cmd, "up") && hasMachineClientCredentials(cmd) {
		return true
	}

	return false
}

// hasMachineClientCredentials reports whether `up client` was given machine
// client credentials, by flag or by the environment variables its PreRunE
// falls back to (which the service sets).
func hasMachineClientCredentials(cmd *cobra.Command) bool {
	id := os.Getenv("DRIVETEK_CONNECT_CLIENT_ID")
	secret := os.Getenv("DRIVETEK_CONNECT_CLIENT_SECRET")
	if f := cmd.Flags().Lookup("id"); f != nil && f.Changed {
		id = f.Value.String()
	}
	if f := cmd.Flags().Lookup("secret"); f != nil && f.Changed {
		secret = f.Value.String()
	}
	// The root process `up` starts gets the credentials outside its
	// command line (cmd/up/client's subprocessCredentials), as a machine
	// client did before with --id and --secret.
	if os.Getenv("DRIVETEK_CONNECT_SUBPROCESS") == "1" &&
		(os.Getenv("DRIVETEK_CONNECT_CREDENTIALS_FILE") != "" || os.Getenv("DRIVETEK_CONNECT_CREDENTIALS_FROM_KEYRING") == "1") {
		return true
	}
	return id != "" && secret != ""
}

func commandHasAncestor(cmd *cobra.Command, name string) bool {
	for p := cmd.Parent(); p != nil; p = p.Parent() {
		if p.Name() == name {
			return true
		}
	}
	return false
}

func initAuthContext(ctx context.Context, cfg *config.Config) (context.Context, error) {
	if _, ok := api.ClientFromContext(ctx); ok {
		return ctx, nil
	}

	companionState, accountStore, err := companion.Resolve(cfg)
	if err != nil {
		return ctx, err
	}

	var apiBaseURL string
	var sessionToken string

	if activeAccount, _ := accountStore.ActiveAccount(); activeAccount != nil {
		apiBaseURL = activeAccount.Host
		sessionToken = activeAccount.SessionToken
	}

	client, err := api.InitClient(apiBaseURL, sessionToken, cfg.SessionCookieName)
	if err != nil {
		return ctx, err
	}

	ctx = api.WithAPIClient(ctx, client)
	ctx = config.WithAccountStore(ctx, accountStore)
	ctx = companion.WithState(ctx, companionState)
	return ctx, nil
}

func mainCommandPreRun(cmd *cobra.Command, args []string) error {
	cfg := config.ConfigFromContext(cmd.Context())
	if cfg == nil {
		return fmt.Errorf("configuration not loaded")
	}

	if err := notice.ShowPending(cfg); err != nil {
		logger.Debug("Failed to show pending notices: %v", err)
	}

	if commandHasAncestor(cmd, "config") {
		// Config commands must work without an account (or with the desktop
		// app not running), but use the active org when there is one.
		if ctx, err := initAuthContext(cmd.Context(), cfg); err == nil {
			cmd.SetContext(ctx)
		} else {
			logger.Debug("Continuing without account for %q: %v", cmd.Name(), err)
		}
	} else if commandNeedsAuthInit(cmd) {
		ctx, err := initAuthContext(cmd.Context(), cfg)
		if err != nil {
			return err
		}
		cmd.SetContext(ctx)
		cfg = config.ConfigFromContext(ctx)

		if commandNeedsCompanionReady(cmd) {
			if err := companion.GuardReady(ctx); err != nil {
				return err
			}
		}
	}

	// Skip update checks when running self-update or companion commands.
	cmdName := cmd.Name()
	if cmdName == "update" || !commandNeedsAuthInit(cmd) {
		logger.Debug("Skipping update check for %q command", cmdName)
		return nil
	}

	ensureRuntimeDirs(cfg)

	// Check for updates asynchronously
	if !cfg.DisableUpdateCheck {
		logger.Debug("Starting update check for %q command", cmdName)
		versionpkg.CheckForUpdateAsync(func(release *versionpkg.GitHubRelease) {
			logger.Warning("A new version is available: %s (current: %s)", release.TagName, versionpkg.Display())
			logger.Info("Run 'drivetek-connect update' to update to the latest version")
			fmt.Println()
		})
	} else {
		logger.Debug("Update check disabled by configuration")
	}

	return nil
}

// Make sure all required directories exist once
// before executing any subcommands.
func ensureRuntimeDirs(cfg *config.Config) {
	configDir, err := config.GetConfigDir()
	if err != nil {
		logger.Warning("failed to create configuration directory: %v", err)
	} else {
		err = os.MkdirAll(configDir, 0o755)
		if err != nil {
			logger.Warning("failed to create %s: %v", configDir, err)
		}
	}

	if cfg.LogFile != "" {
		logPathDirname := filepath.Dir(cfg.LogFile)

		err = os.MkdirAll(logPathDirname, 0o755)
		if err != nil {
			logger.Warning("failed to create %s: %v", logPathDirname, err)
		}
	}
}

// Execute is called by main.go
// ExecuteArgs runs the CLI with args instead of os.Args, stopping it when
// ctx is cancelled.
func ExecuteArgs(ctx context.Context, args []string) error {
	cmd, err := RootCommand(true)
	if err != nil {
		return err
	}
	// Keep the context RootCommand set up (it carries the config) and only
	// add ctx's cancellation to it.
	runCtx, cancel := context.WithCancel(cmd.Context())
	defer cancel()
	stopAfter := context.AfterFunc(ctx, cancel)
	defer stopAfter()

	cmd.SetArgs(args)
	return cmd.ExecuteContext(runCtx)
}

func Execute() {
	cmd, err := RootCommand(true)
	if err != nil {
		logger.Error("%v", err)
		os.Exit(1)
	}

	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
