package docs

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the hidden `unifi docs` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "docs",
		Short:   "Generate the documentation of unifi-cli",
		GroupID: support.GroupCLI,
		Hidden:  true,
	})

	cmd.AddCommand(
		newGenerateCommand(opts),
	)

	return cmd
}
