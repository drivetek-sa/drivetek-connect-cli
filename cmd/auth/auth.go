package auth

import (
	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/auth/login"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/auth/logout"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/auth/status"
)

func AuthCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Authentication commands",
		Long:  "Manage authentication and sessions",
	}

	cmd.AddCommand(login.LoginCmd())
	cmd.AddCommand(logout.LogoutCmd())
	cmd.AddCommand(status.StatusCmd())

	return cmd
}
