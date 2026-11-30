package clients

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi clients` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "clients",
		Aliases: []string{"client"},
		Short:   "List, inspect and manage connected clients",
		GroupID: support.GroupNetwork,
	})

	cmd.AddCommand(
		newGetCommand(opts),
		newDescribeCommand(opts),
		newActionCommand(opts, blockAction),
		newActionCommand(opts, unblockAction),
		newActionCommand(opts, reconnectAction),
		newActionCommand(opts, forgetAction),
	)

	return cmd
}
