//go:build windows

package client

import (
	"os"

	"github.com/t1nk333r/drivetek-connect-cli/internal/svcmgr"
)

// openLogFile opens the client log for appending without following a
// reparse point (see svcmgr.OpenLogFileNoFollow). On Windows the tunnel runs
// only under the client service, with --attach, which logs to the service
// log instead, so this is a safeguard.
func openLogFile(path string) (*os.File, error) {
	return svcmgr.OpenLogFileNoFollow(path)
}
