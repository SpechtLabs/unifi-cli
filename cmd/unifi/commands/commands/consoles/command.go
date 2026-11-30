package consoles

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi consoles` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "consoles",
		Aliases: []string{"console"},
		Short:   "List and inspect the consoles of your UI account",
		Long: "List and inspect the UniFi consoles of the UI account behind the selected\n" +
			"context. Consoles are known to cloud accounts only: a context created with\n" +
			"`unifi login --local` talks to exactly one controller.",
		GroupID: support.GroupNetwork,
	})

	cmd.AddCommand(
		newGetCommand(opts),
		newDescribeCommand(opts),
	)

	return cmd
}
