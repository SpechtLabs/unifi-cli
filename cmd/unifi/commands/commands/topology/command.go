// Package topology implements `unifi topology`: the site drawn as a
// diagram, the internet on top, the gateway below it and every switch,
// access point and client under the device it is attached to, with link
// speeds and the traffic currently flowing on the connectors.
//
//	command.go  the command, its flags and its two modes
//	options.go  the collaborators and flag-backed state
package topology

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/topology"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	topologyview "github.com/spechtlabs/unifi-cli/pkg/tui/views/topology"
)

// NewCommand returns the `unifi topology` command.
func NewCommand(options ...Option) *cobra.Command {
	cfg := newConfig(options...)

	cmd := &cobra.Command{
		Use:     "topology",
		Aliases: []string{"topo"},
		Short:   "Draw the network topology of the site",
		Long: "Draw the site as a diagram: the internet on top, the gateway below it, and\n" +
			"every switch and access point under the device it uplinks to. The connectors\n" +
			"carry the link speed, the port and the traffic currently flowing.\n\n" +
			"The diagram falls back to an indented layout when the terminal is too narrow\n" +
			"for it. With --watch it opens a full-screen view that refreshes itself:\n" +
			"v shows the clients, l cycles the layout, c toggles dark and light, the\n" +
			"arrow keys and pgup/pgdn scroll, r refreshes and q quits.",
		Example: "  unifi topology\n" +
			"  unifi topology --clients\n" +
			"  unifi topology --layout tree\n" +
			"  unifi topology --watch --refresh 2s\n" +
			"  unifi topology --output json",
		GroupID: support.GroupMonitor,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, cfg)
		},
	}

	flags := cmd.Flags()
	flags.BoolVarP(&cfg.watch, "watch", "w", false, "open the full-screen view that refreshes itself")
	flags.BoolVar(&cfg.clients, "clients", false, "draw the clients below the devices they are attached to")
	flags.StringVar(&cfg.layout, "layout", string(topologyview.LayoutAuto), "layout: "+strings.Join(layoutNames(), ", "))
	flags.StringVar(&cfg.refresh, "refresh", "", "interval between refreshes with --watch, such as 5s (default: the configured one)")

	_ = cmd.RegisterFlagCompletionFunc("layout", completion.Fixed(layoutNames()...))
	_ = cmd.RegisterFlagCompletionFunc("refresh", completion.Fixed("1s", "2s", "5s", "10s", "30s", "1m"))

	return cmd
}

// layoutNames lists the values of --layout.
func layoutNames() []string {
	layouts := topologyview.Layouts()
	names := make([]string, 0, len(layouts))

	for _, layout := range layouts {
		names = append(names, string(layout))
	}

	return names
}

// parseLayout validates --layout.
func parseLayout(name string) (topologyview.Layout, humane.Error) {
	for _, layout := range topologyview.Layouts() {
		if string(layout) == strings.ToLower(name) {
			return layout, nil
		}
	}

	return "", humane.New(fmt.Sprintf("%q is not a topology layout.", name),
		fmt.Sprintf("Use one of: %s.", strings.Join(layoutNames(), ", ")))
}

// run draws the topology once or opens the full-screen view.
func run(cmd *cobra.Command, cfg *config) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	layout, layoutErr := parseLayout(cfg.layout)
	if layoutErr != nil {
		return layoutErr
	}

	refresh, refreshErr := scope.RefreshInterval(cfg.refresh)
	if refreshErr != nil {
		return refreshErr
	}

	if cfg.watch && !scope.Structured() {
		if terminalErr := scope.RequireTerminal("--watch"); terminalErr != nil {
			return terminalErr
		}
	}

	if !cfg.watch || scope.Structured() {
		return cfg.frame(scope, layout)
	}

	// The live view opens before anything slow happens: the keychain and
	// the controller are only touched by its connector, once the first
	// frame is on screen.
	contextName, site, previewErr := scope.Preview()
	if previewErr != nil {
		return previewErr
	}

	// The same theme for the other background: what `c` switches to, and
	// what the view follows when the terminal reports a change.
	alternate := scope.ThemeForBackground(scope.Theme.Scheme == theme.Light)

	return scope.RunLiveView(topologyview.NewModel(
		topologyview.WithTheme(scope.Theme),
		topologyview.WithAlternateTheme(alternate),
		topologyview.WithSchemeDetection(scope.SchemeIsAuto()),
		topologyview.WithRefresh(refresh),
		topologyview.WithClients(cfg.clients),
		topologyview.WithLayout(layout),
		topologyview.WithContextName(contextName),
		topologyview.WithSiteName(site.Name),
		topologyview.WithConnector(cfg.connector(scope)),
	))
}

// frame draws the topology once, or emits the tree.
func (cfg *config) frame(scope *support.Scope, layout topologyview.Layout) error {
	defer scope.Working("Mapping the network").Stop()

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	data, fetchErr := fetch(scope.Context(), scope, session, cfg.clients)
	if fetchErr != nil {
		return fetchErr
	}

	tree := topology.Build(data.devices, data.clients, topology.Options{Clients: cfg.clients})

	return scope.Emit(tree, func() string {
		return topologyview.Render(scope.Theme, topologyview.Site{Tree: tree, WANs: data.wans},
			scope.WidthOr(support.DefaultWidth), topologyview.Options{Layout: layout})
	})
}

// connector returns the command the live view connects with: it resolves
// the session and hands the view its loader and its cache. The view uses
// the dashboard's loader limited to what it draws: the devices, the clients
// and the WANs arrive independently, and the last snapshot is drawn at once
// on the next start.
func (cfg *config) connector(scope *support.Scope) func() tea.Cmd {
	return func() tea.Cmd {
		return func() tea.Msg {
			session, sessionErr := scope.Session()
			if sessionErr != nil {
				return topologyview.ConnectedMsg{Err: sessionErr}
			}

			ctx := scope.Context()

			caches := cfg.snapshotCache
			if caches == nil {
				caches = scope.Snapshots(session, support.SnapshotTopology)
			}

			// Only what the topology draws is fetched: the devices, the
			// clients and the statistics that carry the WANs.
			topologyParts := []dashboard.Part{dashboard.PartDevices, dashboard.PartClients, dashboard.PartStats}
			stream := support.StreamSnapshots(ctx, scope.DashboardLoader(session, topologyParts...), caches)

			return topologyview.ConnectedMsg{
				ContextName: session.Resolved.Context.Name,
				SiteName:    session.Site.Name,
				Load: topologyview.StreamLoader(func(deliver func(dashboard.Snapshot)) (dashboard.Snapshot, humane.Error) {
					return stream(session.Site, deliver)
				}),
				Lookup: topologyview.CacheLookup(func() (dashboard.Snapshot, bool) {
					return support.CachedSnapshot(ctx, caches, session.Site)
				}),
			}
		}
	}
}

// siteData is what a single frame of the topology is drawn from.
type siteData struct {
	devices []api.Device
	clients []api.Client
	wans    []api.WAN
}

// fetch loads what the topology draws: the devices, the clients when they
// are wanted, and the WANs. The WANs only decorate the diagram, so failing
// to load them is logged instead of failing the command.
func fetch(ctx context.Context, scope *support.Scope, session app.Session, withClients bool) (siteData, humane.Error) {
	data := siteData{}

	devices, devicesErr := session.Client.Devices(ctx, session.Site)
	if devicesErr != nil {
		return data, devicesErr
	}

	data.devices = devices

	if withClients {
		clients, clientsErr := session.Client.Clients(ctx, session.Site)
		if clientsErr != nil {
			return data, clientsErr
		}

		data.clients = clients
	}

	stats, statsErr := session.Client.Stats(ctx, session.Site)
	if statsErr != nil {
		scope.App.Logger().Warn("topology: the WANs could not be loaded", "error", statsErr.Error())

		return data, nil
	}

	data.wans = stats.WANs

	return data, nil
}
