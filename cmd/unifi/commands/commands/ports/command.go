package ports

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi ports` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "ports",
		Aliases: []string{"port"},
		Short:   "See and change switch ports by name: PoE, profiles, names",
		Long: "See and change the ports of switches and gateways.\n\n" +
			"Devices and ports are named the way you named them: `\"Core Switch\" NAS`\n" +
			"is the port called NAS on the Core Switch. A port also answers to its\n" +
			"number, and verbs that act on several ports take lists and ranges such\n" +
			"as `5,6,7` or `1-4,NAS`.",
		GroupID: support.GroupNetwork,
	})

	cmd.AddCommand(
		newGetCommand(opts),
		newSetCommand(opts),
		newRenameCommand(opts),
		newPoECommand(opts),
		newCycleCommand(opts),
		newToggleCommand(opts, true),
		newToggleCommand(opts, false),
	)

	return cmd
}
