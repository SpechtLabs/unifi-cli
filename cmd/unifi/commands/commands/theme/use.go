package theme

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	tuitheme "github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	themesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/themes"
)

// newUseCommand returns `unifi theme use`.
func newUseCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:     "use <theme>",
		Aliases: []string{"set"},
		Short:   "Select the theme unifi-cli renders with",
		Long: "Select the theme unifi-cli renders with and save it as a preference.\n\n" +
			"The theme is loaded for dark and for light terminals first, so a theme\n" +
			"file with a mistake is reported instead of selected.",
		Example: "  unifi theme use nord\n" +
			"  unifi theme use unifi",
		Args:              support.ExactArgs("theme"),
		ValidArgsFunction: completion.FirstArg(completion.Themes(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUse(cmd, opts, args[0])
		},
	}
}

// runUse validates the theme and saves it as the preference.
func runUse(cmd *cobra.Command, opts *options, name string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	if _, resolveErr := resolveVariants(opts.application, name); resolveErr != nil {
		return resolveErr
	}

	file, loadErr := opts.application.Config(scope.Context())
	if loadErr != nil {
		return loadErr
	}

	file.Preferences.Theme = name

	if saveErr := opts.application.SaveConfig(scope.Context(), file); saveErr != nil {
		return saveErr
	}

	return scope.Success(support.Result{Status: "ok", Message: fmt.Sprintf("Now using the theme %q.", name)},
		fmt.Sprintf("Now using the theme %q.", name),
		"See it with `unifi theme preview`.")
}

// resolveVariants loads a theme for both color schemes.
func resolveVariants(application *app.App, name string) (themesview.Variants, humane.Error) {
	definition, loadErr := application.ThemeCatalog().Definition(name)
	if loadErr != nil {
		return themesview.Variants{}, loadErr
	}

	if definition.Name == "" {
		definition.Name = name
	}

	dark, darkErr := definition.Resolve(tuitheme.Dark)
	if darkErr != nil {
		return themesview.Variants{}, humane.Wrap(darkErr, fmt.Sprintf("The dark variant of the theme %q is not valid.", name),
			"Fix the reported token in the theme file's `dark` section.")
	}

	light, lightErr := definition.Resolve(tuitheme.Light)
	if lightErr != nil {
		return themesview.Variants{}, humane.Wrap(lightErr, fmt.Sprintf("The light variant of the theme %q is not valid.", name),
			"Fix the reported token in the theme file's `light` section.")
	}

	return themesview.Variants{Name: name, Description: definition.Description, Dark: dark, Light: light}, nil
}
