package theme

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// location is where the user's theme files live.
type location struct {
	// ThemesDir is the directory holding the user's theme files.
	ThemesDir string `json:"themesDir" yaml:"themesDir"`
}

// newPathCommand returns `unifi theme path`.
func newPathCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "path",
		Short: "Print the directory your own themes live in",
		Long: "Print the directory your own themes live in. Every <name>.yaml file in\n" +
			"it is a theme; one named like a built-in theme replaces it.",
		Example: "  unifi theme path\n" +
			"  ls \"$(unifi theme path)\"",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scope, scopeErr := support.Begin(cmd, opts.application)
			if scopeErr != nil {
				return scopeErr
			}

			found := location{ThemesDir: opts.themesDir}

			return scope.Emit(found, func() string { return found.ThemesDir })
		},
	}
}
