package support

import (
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard/loader"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	dashboardview "github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard"
)

// RunProgram runs a full-screen bubbletea program on the command's streams
// until the user quits or the command's context ends.
func (scope *Scope) RunProgram(model tea.Model) humane.Error {
	program := tea.NewProgram(model,
		tea.WithContext(scope.Context()),
		tea.WithInput(scope.Cmd.InOrStdin()),
		tea.WithOutput(scope.Cmd.OutOrStdout()),
		tea.WithEnvironment(scope.App.Environ()),
	)

	_, runErr := program.Run()
	if runErr == nil || errors.Is(runErr, tea.ErrInterrupted) || errors.Is(runErr, tea.ErrProgramKilled) {
		return nil
	}

	return humane.Wrap(runErr, "The full-screen view stopped unexpectedly.",
		"Run the command with `--once` to draw a single frame instead.",
		fmt.Sprintf("Details are in the log: %s", scope.App.Paths().LogFile))
}

// RequireTerminal fails with advice when a full-screen view was asked for
// but the command does not run in a terminal.
func (scope *Scope) RequireTerminal(flag string) humane.Error {
	if scope.Interactive {
		return nil
	}

	return humane.New(
		fmt.Sprintf("`%s %s` needs a terminal, but the input or the output is redirected.", scope.Cmd.CommandPath(), flag),
		fmt.Sprintf("Run `%s` without `%s` to draw a single frame, which works in pipes and scripts.", scope.Cmd.CommandPath(), flag))
}

// RefreshInterval resolves the interval between refreshes of a live view:
// the flag when given, else the dashboard preference.
func (scope *Scope) RefreshInterval(flag string) (time.Duration, humane.Error) {
	text, source := flag, "--refresh"
	if text == "" {
		text, source = scope.App.Preferences(scope.Context()).Dashboard.Refresh, "preferences.dashboard.refresh"
	}

	if text == "" {
		text = config.DefaultRefresh
	}

	interval, parseErr := time.ParseDuration(text)
	if parseErr != nil || interval <= 0 {
		return 0, humane.New(
			fmt.Sprintf("%q is not a valid refresh interval (%s).", text, source),
			"Use a duration such as `5s`, `30s` or `1m`.")
	}

	return max(interval, dashboardview.MinRefresh), nil
}

// DashboardLoader builds the snapshot loader of a session. For cloud
// accounts it also wires the Site Manager, which serves the ISP metrics.
func (scope *Scope) DashboardLoader(session app.Session) dashboard.Loader {
	options := []loader.Option{
		loader.WithContextName(session.Resolved.Context.Name),
		loader.WithClock(scope.App.Now),
	}

	if session.Resolved.Account.Type == config.AccountCloud {
		secret, secretErr := scope.App.Secret(scope.Context(), session.Resolved.Account)
		if secretErr == nil {
			options = append(options,
				loader.WithSiteManager(scope.App.SiteManager(secret.APIKey, app.CloudOf(session.Resolved.Controller))),
				loader.WithConsoleID(session.Resolved.Controller.ConsoleID),
			)
		}
	}

	return loader.New(session.Client, options...)
}

// ThemeChoices resolves every theme of the catalog for both color schemes,
// for views that switch themes while running. The second result is the
// index of the scope's theme. Themes that fail to load are skipped; the
// scope's own theme is always among the choices.
func (scope *Scope) ThemeChoices() ([]dashboardview.ThemeChoice, int) {
	catalog := scope.App.ThemeCatalog()
	glyphs := scope.App.Preferences(scope.Context()).Glyphs
	choices := []dashboardview.ThemeChoice{}
	current := -1

	for _, entry := range catalog.Entries() {
		dark, darkErr := catalog.Resolve(entry.Name, theme.Dark)
		light, lightErr := catalog.Resolve(entry.Name, theme.Light)

		if darkErr != nil || lightErr != nil {
			continue
		}

		if glyphs != "" {
			dark.Glyphs = theme.GlyphsFor(theme.GlyphSet(glyphs))
			light.Glyphs = dark.Glyphs
		}

		if entry.Name == scope.Theme.Name {
			current = len(choices)
		}

		choices = append(choices, dashboardview.ThemeChoice{Name: entry.Name, Dark: dark, Light: light})
	}

	if current < 0 {
		choices = append([]dashboardview.ThemeChoice{{Name: scope.Theme.Name, Dark: scope.Theme, Light: scope.Theme}}, choices...)
		current = 0
	}

	return choices, current
}
