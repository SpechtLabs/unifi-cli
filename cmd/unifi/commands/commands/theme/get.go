package theme

import (
	"bytes"
	"strings"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/output"
	themesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/themes"
)

// newGetCommand returns `unifi theme get`.
func newGetCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:     "get [theme]",
		Aliases: []string{"list", "ls"},
		Short:   "List the themes, or print the definition of one",
		Long: "List the built-in themes and your own, marking the configured one.\n\n" +
			"With a name, print that theme's definition as YAML with the themes it\n" +
			"extends merged in: a complete theme file, ready to save and adapt.",
		Example: "  unifi theme get\n" +
			"  unifi theme get nord\n" +
			"  unifi theme get nord > ~/.config/unifi-cli/themes/my-nord.yaml\n" +
			"  unifi theme get --output json",
		Args:              support.RangeArgs(0, "theme"),
		ValidArgsFunction: completion.FirstArg(completion.Themes(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGet(cmd, opts, args)
		},
	}
}

// runGet lists the themes or prints the definition of one.
func runGet(cmd *cobra.Command, opts *options, args []string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	catalog := opts.application.ThemeCatalog()

	if len(args) == 0 {
		current := opts.application.Preferences(scope.Context()).Theme
		entries := themesview.Entries(catalog.Entries(), current)

		return scope.Emit(entries, func() string {
			return themesview.List(scope.Theme, entries, scope.Width)
		})
	}

	definition, loadErr := catalog.Definition(args[0])
	if loadErr != nil {
		return loadErr
	}

	if definition.Name == "" {
		definition.Name = args[0]
	}

	if scope.Structured() {
		return scope.Emit(definition, func() string { return "" })
	}

	var document bytes.Buffer
	if encodeErr := output.WriteYAML(&document, definition); encodeErr != nil {
		return encodeErr
	}

	return scope.Print(strings.TrimRight(document.String(), "\n"))
}
