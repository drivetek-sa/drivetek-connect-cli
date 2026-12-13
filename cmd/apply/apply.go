package apply

import (
	"github.com/spf13/cobra"
	"github.com/t1nk333r/drivetek-connect-cli/cmd/apply/blueprint"
)

func ApplyCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "apply",
		Short: "Apply commands",
		Long:  "Apply resources to the server",
	}

	cmd.AddCommand(blueprint.BlueprintCmd())

	return cmd
}
