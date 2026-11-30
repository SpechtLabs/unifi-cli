package support

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard/loader"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	dashboardview "github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard"
)

// RunProgram runs a full-screen bubbletea program on the command's streams
// until the user quits or the command's context ends, and returns the
// model as the program left it, so a command can read how it ended.
func (scope *Scope) RunProgram(model tea.Model) (tea.Model, humane.Error) {
	// The program takes over the terminal: nothing else may draw on it,
	// neither now nor when the program's own commands connect.
	scope.silenceProgress()

	program := tea.NewProgram(model,
		tea.WithContext(scope.Context()),
		tea.WithInput(scope.Cmd.InOrStdin()),
		tea.WithOutput(scope.Cmd.OutOrStdout()),
		tea.WithEnvironment(scope.App.Environ()),
	)

	final, runErr := program.Run()
	if runErr == nil || errors.Is(runErr, tea.ErrInterrupted) || errors.Is(runErr, tea.ErrProgramKilled) {
		return final, nil
	}

	return final, humane.Wrap(runErr, "The full-screen view stopped unexpectedly.",
		"Run the command with `--once` to draw a single frame instead.",
		fmt.Sprintf("Details are in the log: %s", scope.App.Paths().LogFile))
}

// Failure is implemented by the models of the live views: it returns why a
// view could not connect when it was quit in that state.
type Failure interface {
	Err() humane.Error
}

// RunLiveView runs a live view and ends with the error the view could not
// connect with, if it was quit while showing it: the error is then printed
// once more after the full-screen view is gone, and the command fails.
func (scope *Scope) RunLiveView(model tea.Model) humane.Error {
	final, runErr := scope.RunProgram(model)
	if runErr != nil {
		return runErr
	}

	if failed, reports := final.(Failure); reports {
		return failed.Err()
	}

	return nil
}

// Preview resolves what a live view shows before it is connected: the
// context's name and the name of the site that was asked for. It reads the
// configuration only, so it is instant; a context that does not exist fails
// here, before the full-screen view opens.
func (scope *Scope) Preview() (contextName string, site api.Site, previewErr humane.Error) {
	selection := scope.Selection()

	resolved, resolveErr := scope.App.Resolve(scope.Context(), selection)
	if resolveErr != nil {
		return "", api.Site{}, resolveErr
	}

	siteName := selection.Site
	if siteName == "" {
		siteName = resolved.Context.Site
	}

	return resolved.Context.Name, api.Site{Name: siteName}, nil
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
func (scope *Scope) DashboardLoader(session app.Session, parts ...dashboard.Part) dashboard.Loader {
	options := []loader.Option{
		loader.WithParts(parts...),
		loader.WithContextName(session.Resolved.Context.Name),
		loader.WithClock(scope.App.Now),
	}

	if session.Resolved.Account.Type == config.AccountCloud && wantsISP(parts) {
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

// wantsISP reports whether a loader limited to parts needs the Site
// Manager: when it is not limited, or the ISP metrics are among the parts.
func wantsISP(parts []dashboard.Part) bool {
	return len(parts) == 0 || slices.Contains(parts, dashboard.PartISP)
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
			dark = dark.WithGlyphSet(theme.GlyphSet(glyphs))
			light = light.WithGlyphSet(theme.GlyphSet(glyphs))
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

// The names snapshots are cached under. The topology view loads only the
// parts it draws, so its snapshot is kept apart from the dashboard's: the
// dashboard must never start from a snapshot that lacks events.
const (
	// SnapshotDashboard names the dashboard's full snapshot.
	SnapshotDashboard = "dashboard"

	// SnapshotTopology names the snapshot of `unifi topology --watch`.
	SnapshotTopology = "topology"
)

// SnapshotCacheProvider opens the snapshot cache of one site of the
// session's controller. It returns nil when there is none, which turns
// caching off.
type SnapshotCacheProvider func(site api.Site) dashboard.SnapshotCache

// siteSnapshots is the dashboard.SnapshotCache of one site, kept in the
// application's cache under the same key Scope.LoadSnapshot uses.
type siteSnapshots struct {
	scope   *Scope
	session app.Session
	name    string
}

var _ dashboard.SnapshotCache = siteSnapshots{}

// Load returns the snapshot an earlier run stored.
func (snapshots siteSnapshots) Load(ctx context.Context) (dashboard.Snapshot, bool) {
	stored := dashboard.Snapshot{}
	store := snapshots.scope.App.Cache()

	if !store.Get(ctx, app.CacheSnapshot, snapshotKey(snapshots.session, snapshots.name), &stored) || stored.Empty() {
		return dashboard.Snapshot{}, false
	}

	return stored, true
}

// Store keeps a snapshot for the next start.
func (snapshots siteSnapshots) Store(ctx context.Context, snapshot dashboard.Snapshot) {
	application := snapshots.scope.App

	setErr := application.Cache().Set(ctx, app.CacheSnapshot, snapshotKey(snapshots.session, snapshots.name), snapshot, app.SnapshotTTL)
	if setErr != nil {
		application.Logger().Debug("the dashboard snapshot was not stored", "error", setErr.Error())
	}
}

// Snapshots returns the provider of the snapshot caches of the session's
// sites under a name, backed by the application's cache.
func (scope *Scope) Snapshots(session app.Session, name string) SnapshotCacheProvider {
	return func(site api.Site) dashboard.SnapshotCache {
		forSite := session
		forSite.Site = site

		return siteSnapshots{scope: scope, session: forSite, name: name}
	}
}

// CachedSnapshot returns the snapshot an earlier run stored for a site, for
// a live view to paint before fresh data arrives. The second result is
// false without a provider, a cache, or a stored snapshot.
func CachedSnapshot(ctx context.Context, provider SnapshotCacheProvider, site api.Site) (dashboard.Snapshot, bool) {
	if provider == nil {
		return dashboard.Snapshot{}, false
	}

	cache := provider(site)
	if cache == nil {
		return dashboard.Snapshot{}, false
	}

	return cache.Load(ctx)
}

// KeepSnapshot stores a snapshot for the next start when it is complete: a
// snapshot with failed parts would paint holes, so it is not kept.
func KeepSnapshot(ctx context.Context, provider SnapshotCacheProvider, snapshot dashboard.Snapshot) {
	if provider == nil || len(snapshot.Errors) > 0 || snapshot.Empty() {
		return
	}

	if cache := provider(snapshot.Site); cache != nil {
		cache.Store(ctx, snapshot)
	}
}

// StreamSnapshots returns the progressive load of a live view: it streams a
// site's snapshot part by part and keeps every complete one in the cache.
func StreamSnapshots(ctx context.Context, snapshots dashboard.Loader, provider SnapshotCacheProvider) func(site api.Site, deliver func(dashboard.Snapshot)) (dashboard.Snapshot, humane.Error) {
	return func(site api.Site, deliver func(dashboard.Snapshot)) (dashboard.Snapshot, humane.Error) {
		snapshot, loadErr := snapshots.Stream(ctx, site, deliver)
		if loadErr == nil {
			KeepSnapshot(ctx, provider, snapshot)
		}

		return snapshot, loadErr
	}
}
