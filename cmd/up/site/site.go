// Package site implements `drivetek-connect up site`, which runs a Newt site
// tunnel embedded directly in the Drivetek Connect CLI. It accepts exactly the same
// command-line flags and environment variables as the standalone newt
// binary (see github.com/fosrl/newt), reusing newt's own config-loading and
// runtime packages rather than re-implementing them.
package site

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"github.com/fosrl/newt/clients/permissions"
	newtLogger "github.com/fosrl/newt/logger"
	newtpkg "github.com/fosrl/newt/newt"
	"github.com/fosrl/newt/newtconfig"
	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/internal/config"
	versionpkg "github.com/t1nk333r/drivetek-connect-cli/internal/version"
)

// SiteUpCmd returns the `up site` command. Flag parsing is delegated
// entirely to newtconfig (the same flag set the newt binary itself parses),
// so this command intentionally does not declare any cobra flags of its
// own - run `drivetek-connect up site --help` to see them.
func SiteUpCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "site",
		Short: "Start the site connector",
		Long: `Bring up a site tunnel with the site connector, embedded directly in the Drivetek Connect CLI.

This accepts the same flags and environment variables as the standalone
newt binary. Run 'drivetek-connect up site --help' to see them.`,
		DisableFlagParsing: true,
		SilenceUsage:       true,
		RunE: func(cmd *cobra.Command, args []string) error {
			defaultConfigFile, err := defaultSiteConfigFile()
			if err != nil {
				return fmt.Errorf("failed to resolve default config file location: %w", err)
			}
			return run(cmd.Context(), args, defaultConfigFile, nil)
		},
	}

	return cmd
}

// run runs the connector until ctx ends. adjust, if given, has the last word on
// the settings the flags, environment and config file add up to.
func run(ctx context.Context, args []string, defaultConfigFile string, adjust func(*newtpkg.Config)) error {
	newtLogger.Init(nil)

	// "cli" is the agent type the server defines for CLI sites; the agent
	// version is the upstream CLI release, as the stock CLI reports it.
	cfg, err := newtconfig.Load(newtconfig.Options{
		Args:              args,
		Version:           versionpkg.NewtVersion(),
		Agent:             "cli",
		AgentVersion:      versionpkg.Reported(),
		Platform:          runtime.GOOS,
		DefaultConfigFile: defaultConfigFile,
	})
	if err != nil {
		return fmt.Errorf("configuration error: %w", err)
	}

	if adjust != nil {
		adjust(&cfg)
	}

	if cfg.UseNativeMainInterface && !cfg.InternetOnly {
		if err := permissions.CheckNativeInterfacePermissions(); err != nil {
			return fmt.Errorf("insufficient permissions for native main tunnel interface: %w", err)
		}
	}

	// Restart in place (preserving the original "up site" arguments)
	// rather than exiting, matching the standalone newt binary's behavior
	// when a blueprint reload requires a fresh tunnel.
	cfg.OnRestart = reexec

	sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	n, err := newtpkg.Init(sigCtx, cfg)
	if err != nil {
		return fmt.Errorf("failed to initialize newt: %w", err)
	}

	resolvedCfg := n.GetConfig()

	// Prometheus/OTLP exporters and the admin server (/metrics, /healthz,
	// pprof) - honors --metrics, --metrics-admin-addr, --otlp, --pprof,
	// --region and their NEWT_*/SITE_* env equivalents, same as newt.
	stopTelemetry := n.StartTelemetry(sigCtx)
	defer stopTelemetry()

	startSelfUpdateChecks(sigCtx, resolvedCfg)

	n.Start(sigCtx)

	return nil
}

// defaultSiteConfigFile returns the site tunnel's config file path when run
// under the Drivetek Connect CLI: alongside the CLI's own config.json, in
// the same ~/.config/drivetek-connect-cli directory, but named site.json so
// the two don't collide. This only applies as a fallback default - --config-file and
// CONFIG_FILE still take precedence, and the standalone newt binary keeps
// using its own default (~/.config/newt-client/config.json) since it never
// sets newtconfig.Options.DefaultConfigFile.
func defaultSiteConfigFile() (string, error) {
	dir, err := config.GetConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "site.json"), nil
}
