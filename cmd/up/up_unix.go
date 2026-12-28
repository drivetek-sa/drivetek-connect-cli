//go:build !windows

package up

import (
	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/up/client"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/up/site"
)

func UpCmd() *cobra.Command {
	// If no subcommand is specified, run the `client`
	// subcommand by default.
	cmd := client.ClientUpCmd()

	cmd.Use = "up"
	cmd.Short = "Start a connection"
	cmd.Long = `Bring up a connection.

If ran with no subcommand, 'client' is passed.
`

	cmd.AddCommand(client.ClientUpCmd())
	cmd.AddCommand(site.SiteUpCmd())
	cmd.AddCommand(site.ExitNodeUpCmd())

	return cmd
}
