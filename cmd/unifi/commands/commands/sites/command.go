package sites

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi sites` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "sites",
		Aliases: []string{"site"},
		Short:   "List the controller's sites and choose the default one",
		GroupID: support.GroupNetwork,
	})

	cmd.AddCommand(
		newGetCommand(opts),
		newUseCommand(opts),
	)

	return cmd
}
