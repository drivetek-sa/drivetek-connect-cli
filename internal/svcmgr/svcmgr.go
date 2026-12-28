// Package svcmgr manages a persistent background service that supervises a
// `drivetek-connect up site` or `drivetek-connect up client` process, restarting it
// automatically on crash or reboot. It's backed by systemd on Linux,
// launchd on macOS, and a native Windows Service on Windows - each platform
// file implements the same Install/Uninstall/Status/Follow functions over
// the shared Spec type below.
package svcmgr

import "context"

// Well-known service names shared between the cmd/service package (which
// builds Specs) and the platform backends (which sometimes need to special-
// case a specific service - see svcmgr_windows.go's client handling).
const (
	SiteServiceName     = "drivetek-connect-cli-site"
	ClientServiceName   = "drivetek-connect-cli-client"
	ExitNodeServiceName = "drivetek-connect-cli-exit-node"
)

// SupervisedEnvVar is set in the environment of the `drivetek-connect up ...` child
// process run by the Windows service host. A supervised child must restart
// by exiting with RestartExitCode and letting the host relaunch it, rather
// than spawning its own replacement that the host would not know about.
const SupervisedEnvVar = "DRIVETEK_CONNECT_SERVICE_SUPERVISED"

// RestartExitCode is the exit code a supervised child uses to ask the
// service host to relaunch it (e.g. after a self-update or blueprint reload).
const RestartExitCode = 75

// Spec describes a service to install.
type Spec struct {
	// Name is a unique, filesystem/registry-safe identifier for the
	// service, e.g. "drivetek-connect-cli-site" or "drivetek-connect-cli-client".
	Name string
	// DisplayName is a human-readable name shown by the OS service manager.
	DisplayName string
	// Description is a short human-readable summary of what the service does.
	Description string
	// Args are the arguments passed to the current drivetek-connect executable to
	// start the supervised process, e.g. []string{"up", "site"} or
	// []string{"up", "client", "--attach"}. They must not contain
	// credentials - use EnvVars for those.
	Args []string
	// EnvVars are set in the supervised process's environment - used to
	// pass credentials without putting them on the command line, where
	// they'd be visible to any local user (e.g. via `ps`).
	EnvVars map[string]string
}

// RunCLI runs the CLI with args in this process, as if they had
// been given on the command line, until it returns or ctx is cancelled. main
// sets it; the Windows client service uses it to run `up client --attach`
// inside the service process (svcmgr can't import cmd, which imports it).
var RunCLI func(ctx context.Context, args []string) error
