package theme

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi theme` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "theme",
		Aliases: []string{"themes"},
		Short:   "List, preview and select themes",
		Long: "List, preview and select the theme unifi-cli renders with.\n\n" +
			"A theme defines the colors for dark and for light terminals, the border\n" +
			"style and the glyph set. Several themes are built in; your own live as\n" +
			"<name>.yaml in the themes directory and may extend a built-in one.\n" +
			"`--theme` and `--color-scheme` override the configured theme for one\n" +
			"command.",
		GroupID: support.GroupCLI,
	})

	cmd.AddCommand(
		newGetCommand(opts),
		newUseCommand(opts),
		newPreviewCommand(opts),
		newNewCommand(opts),
		newEditCommand(opts),
		newDeleteCommand(opts),
		newPathCommand(opts),
	)

	return cmd
}
