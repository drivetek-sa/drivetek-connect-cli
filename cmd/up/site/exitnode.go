package site

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	newtpkg "github.com/fosrl/newt/newt"
	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/internal/config"
	"github.com/t1nk333r/drivetek-connect-cli/internal/logger"
	"github.com/t1nk333r/drivetek-connect-cli/internal/olm"
)

// ExitNodeUpCmd returns `up exit-node`: the site connector held to one job,
// forwarding other people's internet traffic (third_party/newt's internet-only
// mode).
func ExitNodeUpCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "exit-node",
		Short: "Run this device as an exit node",
		Long: `Run this device as an exit node: people your administrator allows can send
their internet traffic through it, and websites see this device's address.

They reach the internet only. This device itself, its local network and
anything you reach through Drivetek Connect stay closed to them, whatever the
server asks for.

The credentials come from 'drivetek-connect exit-node offer', or from --id,
--secret and --endpoint. This accepts the same flags as 'drivetek-connect up
site'; those for anything but forwarding have no effect.`,
		DisableFlagParsing: true,
		SilenceUsage:       true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runExitNode(cmd.Context(), args)
		},
	}
}

func runExitNode(ctx context.Context, args []string) error {
	if usesExitNode() {
		return errors.New("this device's own traffic goes through an exit node; turn that off first with 'drivetek-connect select exit-node'")
	}
	configFile, err := ExitNodeConfigFile()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	running, cancel := context.WithCancel(ctx)
	defer cancel()
	used, _ := os.ReadFile(configFile)
	rejected := make(chan string, 1)
	err = run(running, args, configFile, func(cfg *newtpkg.Config) {
		cfg.InternetOnly = true
		cfg.OnRejected = func(reason string) {
			rejected <- reason
			cancel()
		}
	})
	if err != nil {
		return err
	}
	select {
	case reason := <-rejected:
		logger.Warning("The server no longer accepts this device as an exit node: %s", reason)
		logger.Info("Offer it again with 'drivetek-connect exit-node offer'; this then continues by itself")
		if waitForNewCredentials(ctx, configFile, used, 5*time.Second) {
			return reexec()
		}
	default:
	}
	return nil
}

// waitForNewCredentials waits until configFile holds something else than used,
// which may be the case already, and reports false when ctx ends first.
func waitForNewCredentials(ctx context.Context, configFile string, used []byte, every time.Duration) bool {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if now, err := os.ReadFile(configFile); err == nil && len(now) > 0 && !bytes.Equal(now, used) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
		}
	}
}

// ExitNodeConfigFile is where `exit-node offer` keeps this device's exit node
// credentials and `up exit-node` looks for them.
func ExitNodeConfigFile() (string, error) {
	dir, err := config.GetConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "exit-node.json"), nil
}

// usesExitNode reports whether a client running here sends this device's
// traffic through someone else's exit node.
func usesExitNode() bool {
	client := olm.NewClient("")
	if !client.IsRunning() {
		return false
	}
	status, err := client.GetStatus()
	return err == nil && status.GatewayActive
}
