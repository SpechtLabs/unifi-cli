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

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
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

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	if !cfg.watch || scope.Structured() {
		data, fetchErr := fetch(scope.Context(), scope, session, cfg.clients)
		if fetchErr != nil {
			return fetchErr
		}

		tree := topology.Build(data.Devices, data.Clients, topology.Options{Clients: cfg.clients})

		return scope.Emit(tree, func() string {
			return topologyview.Render(scope.Theme, topologyview.Site{Tree: tree, WANs: data.WANs},
				scope.WidthOr(support.DefaultWidth), topologyview.Options{Layout: layout})
		})
	}

	ctx := scope.Context()
	themes, themeIndex := scope.ThemeChoices()

	alternate := themes[themeIndex].Light
	if scope.Theme.Scheme == theme.Light {
		alternate = themes[themeIndex].Dark
	}

	return scope.RunProgram(topologyview.NewModel(
		topologyview.WithTheme(scope.Theme),
		topologyview.WithAlternateTheme(alternate),
		topologyview.WithRefresh(refresh),
		topologyview.WithClients(cfg.clients),
		topologyview.WithLayout(layout),
		topologyview.WithContextName(session.Resolved.Context.Name),
		topologyview.WithSiteName(session.Site.Name),
		topologyview.WithLoader(func() tea.Cmd {
			return func() tea.Msg {
				data, fetchErr := fetch(ctx, scope, session, true)

				return topologyview.LoadedMsg{Data: data, Err: fetchErr}
			}
		}),
	))
}

// fetch loads what the topology draws: the devices, the clients when they
// are wanted, and the WANs. The WANs only decorate the diagram, so failing
// to load them is logged instead of failing the command.
func fetch(ctx context.Context, scope *support.Scope, session app.Session, withClients bool) (topologyview.Data, humane.Error) {
	data := topologyview.Data{FetchedAt: scope.App.Now()}

	devices, devicesErr := session.Client.Devices(ctx, session.Site)
	if devicesErr != nil {
		return data, devicesErr
	}

	data.Devices = devices

	if withClients {
		clients, clientsErr := session.Client.Clients(ctx, session.Site)
		if clientsErr != nil {
			return data, clientsErr
		}

		data.Clients = clients
	}

	stats, statsErr := session.Client.Stats(ctx, session.Site)
	if statsErr != nil {
		scope.App.Logger().Warn("topology: the WANs could not be loaded", "error", statsErr.Error())

		return data, nil
	}

	data.WANs = stats.WANs

	return data, nil
}
