package users

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi users` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "users",
		Aliases: []string{"user", "admins"},
		Short:   "List and inspect the controller's administrators",
		Long: "List and inspect the administrators who may sign in to the controller.\n\n" +
			"Administrators are read-only here: invite, change and remove them in the\n" +
			"UniFi console under Settings > Admins & Users.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(
		newGetCommand(opts),
		newDescribeCommand(opts),
	)

	return cmd
}
