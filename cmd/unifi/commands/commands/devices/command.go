package devices

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi devices` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "devices",
		Aliases: []string{"device"},
		Short:   "List, inspect, configure and operate gateways, switches and access points",
		GroupID: support.GroupNetwork,
	})

	cmd.AddCommand(
		newGetCommand(opts),
		newDescribeCommand(opts),
		newActionCommand(opts, restartAction),
		newActionCommand(opts, adoptAction),
		newActionCommand(opts, forgetAction),
		newUpgradeCommand(opts),
		newLocateCommand(opts),
	)

	cmd.AddCommand(newConfigureCommands(opts)...)

	return cmd
}
