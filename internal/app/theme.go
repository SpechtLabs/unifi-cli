package app

import (
	"context"
	"io/fs"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// ThemeSelection is what the --theme and --color-scheme flags selected.
type ThemeSelection struct {
	// Name names the theme; empty uses the configured one.
	Name string

	// Scheme forces "dark" or "light"; empty or "auto" uses the configured
	// scheme, and detects the terminal background when that is "auto" too.
	Scheme string
}

// ThemeCatalog returns the catalog of built-in and user themes.
func (app *App) ThemeCatalog() theme.Catalog {
	return theme.Catalog{User: app.options.themes}
}

// Scheme resolves the color scheme from the flag, the preferences and the
// terminal.
func (app *App) Scheme(ctx context.Context, flag string) theme.Scheme {
	wanted := config.ColorScheme(flag)
	if wanted == "" || wanted == config.SchemeAuto {
		wanted = app.Preferences(ctx).ColorScheme
	}

	switch wanted {
	case config.SchemeDark:
		return theme.Dark
	case config.SchemeLight:
		return theme.Light
	case config.SchemeAuto:
	}

	if app.options.darkBackground() {
		return theme.Dark
	}

	return theme.Light
}

// Theme resolves the theme. A theme that cannot be loaded is an error the
// caller may report, but the returned theme is always usable: it falls back
// to the built-in default.
func (app *App) Theme(ctx context.Context, selection ThemeSelection) (theme.Theme, humane.Error) {
	preferences := app.Preferences(ctx)
	scheme := app.Scheme(ctx, selection.Scheme)

	name := selection.Name
	if name == "" {
		name = preferences.Theme
	}

	resolved, resolveErr := app.ThemeCatalog().Resolve(name, scheme)
	if resolveErr != nil {
		resolved = theme.Default(scheme)
	}

	if preferences.Glyphs != "" {
		resolved.Glyphs = theme.GlyphsFor(theme.GlyphSet(preferences.Glyphs))
	}

	return resolved, resolveErr
}

// themesFS is the type of the user's themes directory.
type themesFS = fs.FS
