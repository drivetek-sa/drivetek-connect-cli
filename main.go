package main

import (
	"github.com/t1nk333r/drivetek-connect-cli/cmd"
	"github.com/t1nk333r/drivetek-connect-cli/internal/svcmgr"
)

func main() {
	// On Windows, a process started by the Service Control Manager to host
	// a service installed via `drivetek-connect service install` never reaches
	// normal CLI dispatch - it runs the service directly and blocks until
	// stopped. No-op on other platforms (see svcmgr_notwindows.go).
	svcmgr.RunCLI = cmd.ExecuteArgs
	if svcmgr.MaybeRunHostedService() {
		return
	}

	cmd.Execute()
}
