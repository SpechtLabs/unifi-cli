// Package dashboard implements `unifi dashboard`: the live overview of a
// site, built from the widgets the user configures. In a terminal it is a
// full-screen program; in pipes and with --once it draws a single frame.
//
//	command.go  the command, its flags and its two modes
//	options.go  the collaborators and flag-backed state
package dashboard

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
	dashboarddata "github.com/spechtlabs/unifi-cli/pkg/dashboard"
	dashboardview "github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard"
)

// NewCommand returns the `unifi dashboard` command.
func NewCommand(options ...Option) *cobra.Command {
	cfg := newConfig(options...)

	cmd := &cobra.Command{
		Use:     "dashboard",
		Aliases: []string{"dash"},
		Short:   "Show the live dashboard of the site",
		Long: "Show the dashboard of the site: health, internet, traffic, clients, devices\n" +
			"and events, laid out from the widgets configured under\n" +
			"`preferences.dashboard` in the configuration.\n\n" +
			"In a terminal the dashboard is a full-screen view that refreshes itself;\n" +
			"press ? for its keys. In a pipe, or with --once, it draws a single frame.\n" +
			"Widget types: " + strings.Join(widgetTypes(), ", ") + ".",
		Example: "  unifi dashboard\n" +
			"  unifi dashboard --refresh 2s\n" +
			"  unifi dashboard --once\n" +
			"  unifi dashboard --once --widget traffic --widget clients\n" +
			"  unifi dashboard --list-widgets\n" +
			"  unifi dashboard --output json",
		GroupID: support.GroupMonitor,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, cfg)
		},
	}

	flags := cmd.Flags()
	flags.BoolVar(&cfg.once, "once", false, "draw a single frame and exit, even in a terminal")
	flags.BoolVarP(&cfg.watch, "watch", "w", false, "open the full-screen view; fails when not in a terminal")
	flags.StringVar(&cfg.refresh, "refresh", "", "interval between refreshes, such as 5s (default: the configured one)")
	flags.StringArrayVar(&cfg.widgets, "widget", nil, "show only this widget type, and with --output only its data; repeat for several")
	flags.BoolVar(&cfg.listWidgets, "list-widgets", false, "list the widget types with their options")

	cmd.MarkFlagsMutuallyExclusive("once", "watch")
	_ = cmd.RegisterFlagCompletionFunc("widget", completion.Fixed(widgetTypes()...))
	_ = cmd.RegisterFlagCompletionFunc("refresh", completion.Fixed("1s", "2s", "5s", "10s", "30s", "1m"))

	return cmd
}

// widgetTypes lists the widget types in catalog order.
func widgetTypes() []string {
	entries := dashboardview.CatalogEntries()
	types := make([]string, 0, len(entries))

	for _, entry := range entries {
		types = append(types, entry.Type)
	}

	return types
}

// run draws the dashboard once or opens the full-screen view.
func run(cmd *cobra.Command, cfg *config) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	if cfg.listWidgets {
		return scope.Emit(dashboardview.CatalogEntries(), func() string {
			return dashboardview.Catalog(scope.Theme, scope.Width)
		})
	}

	layoutConfig, layoutErr := cfg.layout(scope)
	if layoutErr != nil {
		return layoutErr
	}

	refresh, refreshErr := scope.RefreshInterval(cfg.refresh)
	if refreshErr != nil {
		return refreshErr
	}

	if cfg.watch {
		if terminalErr := scope.RequireTerminal("--watch"); terminalErr != nil {
			return terminalErr
		}
	}

	if cfg.once || scope.Structured() || !scope.Interactive {
		defer scope.Working("Loading the dashboard").Stop()

		session, sessionErr := scope.Session()
		if sessionErr != nil {
			return sessionErr
		}

		return cfg.frame(scope, session, layoutConfig, cfg.caches(scope, session))
	}

	// The live view opens before anything slow happens: the keychain and
	// the controller are only touched by its connector, once the first
	// frame is on screen.
	contextName, site, previewErr := scope.Preview()
	if previewErr != nil {
		return previewErr
	}

	themes, themeIndex := scope.ThemeChoices()

	return scope.RunLiveView(dashboardview.NewModel(
		dashboardview.WithLayout(layoutConfig),
		dashboardview.WithRefresh(refresh),
		dashboardview.WithSite(site),
		dashboardview.WithContextName(contextName),
		dashboardview.WithThemes(themes),
		dashboardview.WithThemeIndex(themeIndex),
		dashboardview.WithScheme(scope.Theme.Scheme),
		dashboardview.WithSchemeDetection(scope.SchemeIsAuto()),
		dashboardview.WithConnector(cfg.connector(scope)),
	))
}

// caches returns where the snapshots of the session's sites are cached.
func (cfg *config) caches(scope *support.Scope, session app.Session) support.SnapshotCacheProvider {
	if cfg.snapshotCache != nil {
		return cfg.snapshotCache
	}

	return scope.Snapshots(session, support.SnapshotDashboard)
}

// connector returns the command the live view connects with: it resolves
// the session and hands the view its site, its loader and its cache.
func (cfg *config) connector(scope *support.Scope) func() tea.Cmd {
	return func() tea.Cmd {
		return func() tea.Msg {
			session, sessionErr := scope.Session()
			if sessionErr != nil {
				return dashboardview.ConnectedMsg{Err: sessionErr}
			}

			ctx := scope.Context()
			caches := cfg.caches(scope, session)

			return dashboardview.ConnectedMsg{
				ContextName: session.Resolved.Context.Name,
				Site:        session.Site,
				Sites:       session.Sites,
				Load:        dashboardview.StreamLoader(support.StreamSnapshots(ctx, scope.DashboardLoader(session), caches)),
				Lookup: dashboardview.CacheLookup(func(site api.Site) (dashboarddata.Snapshot, bool) {
					return support.CachedSnapshot(ctx, caches, site)
				}),
			}
		}
	}
}

// frame draws a single frame, or emits the snapshot. It always waits for
// fresh data: it never shows the cache, but leaves its result there for the
// next live view.
func (cfg *config) frame(scope *support.Scope, session app.Session, layoutConfig appconfig.Dashboard, caches support.SnapshotCacheProvider) error {
	snapshot, loadErr := scope.DashboardLoader(session).Load(scope.Context(), session.Site)
	if loadErr != nil {
		return loadErr
	}

	support.KeepSnapshot(scope.Context(), caches, snapshot)

	var value any = snapshot
	if len(cfg.widgets) > 0 {
		value = snapshot.Extract(dashboardview.Sources(layoutConfig))
	}

	return scope.Emit(value, func() string {
		return dashboardview.Render(scope.Theme, snapshot, layoutConfig, scope.WidthOr(support.DefaultWidth), 0)
	})
}

// layout returns the dashboard layout to draw: the configured one, or the
// widgets named by --widget wrapped into rows that fit the width.
func (cfg *config) layout(scope *support.Scope) (appconfig.Dashboard, humane.Error) {
	configured := scope.App.Preferences(scope.Context()).Dashboard
	if len(configured.Rows) == 0 {
		configured = appconfig.DefaultDashboard()
	}

	if len(cfg.widgets) == 0 {
		return configured, nil
	}

	known := widgetTypes()

	for _, widgetType := range cfg.widgets {
		if !slices.Contains(known, widgetType) {
			return appconfig.Dashboard{}, humane.New(
				fmt.Sprintf("%q is not a widget type.", widgetType),
				fmt.Sprintf("Use one of: %s.", strings.Join(known, ", ")),
				"List the widgets with their options with `unifi dashboard --list-widgets`.")
		}
	}

	return dashboardview.Only(configured, cfg.widgets, scope.WidthOr(support.DefaultWidth)), nil
}
