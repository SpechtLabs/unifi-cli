package buckle

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi buckle` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "buckle",
		Short:   "Serve UniFi sites to a Buckle server as a plugin",
		GroupID: support.GroupConfig,
	})

	cmd.AddCommand(newServeCommand(opts))

	return cmd
}
