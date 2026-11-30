package app

import (
	"context"
	"io/fs"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/tui/background"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// ThemeSelection is what the --theme and --color-scheme flags selected.
type ThemeSelection struct {
	// Name names the theme; empty uses the configured one.
	Name string

	// Scheme forces "dark" or "light"; empty or "auto" uses the configured
	// scheme, and detects the terminal background when that is "auto" too.
	Scheme string

	// Terminal tells that the theme styles text on a terminal. Only then is
	// the terminal's background worth finding out: output that is piped or
	// machine-readable carries no color, and gets the dark variant without
	// anything being asked.
	Terminal bool
}

// terminalBackground is what the cache remembers about a terminal.
type terminalBackground struct {
	// Dark tells whether the background is dark.
	Dark bool `json:"dark"`

	// Answered tells whether the terminal said so itself. A terminal that
	// did not answer is remembered too, so that it is not asked again on
	// every command.
	Answered bool `json:"answered"`
}

// ThemeCatalog returns the catalog of built-in and user themes.
func (app *App) ThemeCatalog() theme.Catalog {
	return theme.Catalog{User: app.options.themes}
}

// SchemeIsAuto reports whether the color scheme follows the terminal's
// background: neither the flag nor the preferences fix it. Interactive
// programs may then follow the terminal when it reports a change.
func (app *App) SchemeIsAuto(ctx context.Context, flag string) bool {
	wanted := config.ColorScheme(flag)
	if wanted == "" || wanted == config.SchemeAuto {
		wanted = app.Preferences(ctx).ColorScheme
	}

	return wanted != config.SchemeDark && wanted != config.SchemeLight
}

// Scheme resolves the color scheme from the flag and the preferences. When
// both say "auto" it is the scheme that was detected for this terminal
// earlier in the process, and dark when nothing was detected; it never asks
// the terminal itself. See Theme for the detection.
func (app *App) Scheme(ctx context.Context, flag string) theme.Scheme {
	return app.resolveScheme(ctx, ThemeSelection{Scheme: flag})
}

// resolveScheme resolves the color scheme of a selection.
func (app *App) resolveScheme(ctx context.Context, selection ThemeSelection) theme.Scheme {
	wanted := config.ColorScheme(selection.Scheme)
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

	// An injected detection is the whole answer.
	if app.options.darkBackground != nil {
		return schemeOf(app.options.darkBackground())
	}

	app.mu.Lock()
	detected, known := app.scheme, app.schemeDetected
	app.mu.Unlock()

	switch {
	case known:
		return detected
	case !selection.Terminal:
		return theme.Dark
	}

	detected = app.detectScheme(ctx)

	app.mu.Lock()
	defer app.mu.Unlock()

	app.scheme, app.schemeDetected = detected, true

	return detected
}

// detectScheme finds out whether the terminal's background is dark, in the
// order of cost: what was found out for this terminal before, what the
// environment says, and what the terminal answers when asked. The question
// has a budget of a tenth of a second and is asked at most once a day per
// terminal, because the answer, or the lack of one, is cached. Inside tmux
// and screen the terminal is not asked: they do not reliably pass the
// question on. Without any source the scheme is dark.
func (app *App) detectScheme(ctx context.Context) theme.Scheme {
	lookupEnv := app.options.lookupEnv
	identity := background.Identity(lookupEnv)

	var remembered terminalBackground
	if app.Cache().Get(ctx, CacheTerminal, identity, &remembered) {
		return schemeOf(remembered.Dark || !remembered.Answered)
	}

	if dark, known := background.FromEnvironment(lookupEnv); known {
		return schemeOf(dark)
	}

	if background.Multiplexed(lookupEnv) {
		return theme.Dark
	}

	dark, answered := app.options.queryTerminal()
	app.store(ctx, CacheTerminal, identity, terminalBackground{Dark: dark, Answered: answered}, TerminalTTL)

	return schemeOf(dark || !answered)
}

// schemeOf names the scheme of a background.
func schemeOf(dark bool) theme.Scheme {
	if dark {
		return theme.Dark
	}

	return theme.Light
}

// Theme resolves the theme. A theme that cannot be loaded is an error the
// caller may report, but the returned theme is always usable: it falls back
// to the built-in default.
func (app *App) Theme(ctx context.Context, selection ThemeSelection) (theme.Theme, humane.Error) {
	preferences := app.Preferences(ctx)
	scheme := app.resolveScheme(ctx, selection)

	name := selection.Name
	if name == "" {
		name = preferences.Theme
	}

	resolved, resolveErr := app.ThemeCatalog().Resolve(name, scheme)
	if resolveErr != nil {
		resolved = theme.Default(scheme)
	}

	if preferences.Glyphs != "" {
		// The preference decides the border too: an ASCII glyph set with
		// box-drawing borders would defeat its purpose.
		resolved = resolved.WithGlyphSet(theme.GlyphSet(preferences.Glyphs))
	}

	return resolved, resolveErr
}

// themesFS is the type of the user's themes directory.
type themesFS = fs.FS
