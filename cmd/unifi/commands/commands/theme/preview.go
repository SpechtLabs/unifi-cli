package theme

import (
	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	tuitheme "github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	themesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/themes"
)

// previewConfig holds the flags of `unifi theme preview`.
type previewConfig struct {
	all bool
}

// newPreviewCommand returns `unifi theme preview`.
func newPreviewCommand(opts *options) *cobra.Command {
	cfg := &previewConfig{}

	cmd := &cobra.Command{
		Use:     "preview [theme]",
		Aliases: []string{"show"},
		Short:   "Show a theme on real components",
		Long: "Show a theme on the components the commands and the dashboard are built\n" +
			"from: a header, a table, status marks, gauges, graphs and panels.\n\n" +
			"The dark and the light variant are both shown, each on its own\n" +
			"background, side by side when the terminal is wide enough. Without a\n" +
			"name the configured theme is shown. `--all` shows every theme as a\n" +
			"compact card in the color scheme of your terminal; pick another with\n" +
			"`--color-scheme`.",
		Example: "  unifi theme preview\n" +
			"  unifi theme preview nord\n" +
			"  unifi theme preview --all\n" +
			"  unifi theme preview --all --color-scheme light",
		Args:              support.RangeArgs(0, "theme"),
		ValidArgsFunction: completion.FirstArg(completion.Themes(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPreview(cmd, opts, cfg, args)
		},
	}

	cmd.Flags().BoolVar(&cfg.all, "all", false, "preview every theme compactly")

	return cmd
}

// runPreview renders the showcase of one theme or the gallery of all.
func runPreview(cmd *cobra.Command, opts *options, cfg *previewConfig, args []string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	if cfg.all {
		if len(args) > 0 {
			return humane.New("`--all` previews every theme, so it takes no theme name.",
				"Run `unifi theme preview --all`, or name one theme without `--all`.")
		}

		return previewAll(scope, opts)
	}

	name := scope.Theme.Name
	if len(args) == 1 {
		name = args[0]
	}

	if name == "" {
		name = tuitheme.DefaultName
	}

	variants, resolveErr := resolveVariants(opts.application, name)
	if resolveErr != nil {
		return resolveErr
	}

	definition, loadErr := opts.application.ThemeCatalog().Definition(name)
	if loadErr != nil {
		return loadErr
	}

	return scope.Emit(definition, func() string {
		return forOutput(scope, themesview.Preview(variants, scope.Width))
	})
}

// previewAll renders the gallery. Themes that fail to load are skipped and
// logged, so one broken theme file does not hide the others.
func previewAll(scope *support.Scope, opts *options) error {
	entries := opts.application.ThemeCatalog().Entries()
	all := make([]themesview.Variants, 0, len(entries))

	for _, entry := range entries {
		variants, resolveErr := resolveVariants(opts.application, entry.Name)
		if resolveErr != nil {
			opts.application.Logger().Warn("theme skipped in the preview", "theme", entry.Name, "error", resolveErr.Error())
			continue
		}

		all = append(all, variants)
	}

	schemeFlag, _ := scope.Cmd.Flags().GetString(support.FlagColorScheme)
	scheme := opts.application.Scheme(scope.Context(), schemeFlag)
	current := opts.application.Preferences(scope.Context()).Theme

	return scope.Emit(themesview.Entries(entries, current), func() string {
		return forOutput(scope, themesview.Gallery(all, scheme, scope.Width))
	})
}

// forOutput returns a preview as it should be written: painted on a
// terminal, and as plain text without the padding of the painted
// backgrounds when it goes to a file or a pipe.
func forOutput(scope *support.Scope, rendered string) string {
	if scope.OutputIsTerminal() {
		return rendered
	}

	return format.Plain(rendered)
}
