package selectcmd

import (
	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/select/account"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/select/exitnode"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/select/org"
)

func SelectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "select",
		Short: "Select account information to use",
		Long:  "Select account information to use",
	}

	cmd.AddCommand(account.AccountCmd())
	cmd.AddCommand(org.OrgCmd())
	cmd.AddCommand(exitnode.ExitNodeCmd())

	return cmd
}
