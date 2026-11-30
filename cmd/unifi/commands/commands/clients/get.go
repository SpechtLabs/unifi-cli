package clients

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	clientsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/clients"
)

// getConfig holds the flags of `unifi clients get`.
type getConfig struct {
	filter   string
	sort     string
	reverse  bool
	limit    int
	wired    bool
	wireless bool
	guests   bool
	blocked  bool
	network  string

	application *app.App
}

// newGetCommand returns `unifi clients get`.
func newGetCommand(opts *options) *cobra.Command {
	cfg := &getConfig{application: opts.application}

	cmd := &cobra.Command{
		Use:     "get [client]",
		Aliases: []string{"list", "ls"},
		Short:   "List connected clients, or show one",
		Long: "List the clients connected to the site.\n\n" +
			"Narrow the list with the shortcut flags or with --filter, which takes a\n" +
			"filter expression such as `type == \"WIRELESS\" && experience < 60`.\n" +
			"Fields:\n\n" + support.FieldList(query.ClientFields()) + "\n\n" +
			"Sorting by signal, usage or connection time adds that column to the\n" +
			"table. Clients that are blocked are listed after the others, and on a\n" +
			"terminal a last line counts what is listed.",
		Example: "  unifi clients get\n" +
			"  unifi clients get --wireless --sort signal\n" +
			"  unifi clients get --network IoT --output wide\n" +
			"  unifi clients get --filter 'experience < 60'\n" +
			"  unifi clients get --filter 'name contains \"camera\" && rxBytes > size(\"1GB\")'\n" +
			"  unifi clients get --sort usage --limit 10\n" +
			"  unifi clients get macbook --output yaml",
		Args:              support.RangeArgs(0, "client"),
		ValidArgsFunction: completion.FirstArg(completion.Clients(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGet(cmd, cfg, args)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&cfg.filter, "filter", "", `filter expression, such as 'type == "WIRELESS" && experience < 60'`)
	flags.StringVar(&cfg.sort, "sort", "", "sort key: "+strings.Join(query.ClientSortKeys(), ", "))
	flags.BoolVar(&cfg.reverse, "reverse", false, "reverse the sort order")
	flags.IntVar(&cfg.limit, "limit", 0, "show at most this many clients")
	flags.BoolVar(&cfg.wired, "wired", false, "only wired clients")
	flags.BoolVar(&cfg.wireless, "wireless", false, "only wireless clients")
	flags.BoolVar(&cfg.guests, "guests", false, "only guests")
	flags.BoolVar(&cfg.blocked, "blocked", false, "only blocked clients")
	flags.StringVar(&cfg.network, "network", "", "only clients on this network")

	cmd.MarkFlagsMutuallyExclusive("wired", "wireless")
	_ = cmd.RegisterFlagCompletionFunc("sort", completion.Fixed(query.ClientSortKeys()...))
	_ = cmd.RegisterFlagCompletionFunc("filter", completion.Filter(query.ClientFields()))
	_ = cmd.RegisterFlagCompletionFunc("network", networks(opts.application))
	_ = cmd.RegisterFlagCompletionFunc("limit", completion.None)

	return cmd
}

// runGet lists the clients or shows the one named by the argument.
func runGet(cmd *cobra.Command, cfg *getConfig, args []string) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	if limitErr := support.CheckLimit(cfg.limit, "clients"); limitErr != nil {
		return limitErr
	}

	defer scope.Working("Listing clients").Stop()

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	clients, clientsErr := session.Client.Clients(scope.Context(), session.Site)
	if clientsErr != nil {
		return clientsErr
	}

	viewOptions := clientsview.Options{Wide: scope.Wide(), Now: cfg.application.Now(), SortKey: cfg.sort}

	if len(args) == 1 {
		client, findErr := query.FindClient(clients, args[0])
		if findErr != nil {
			return findErr
		}

		return scope.Emit(client, func() string {
			return scope.Table(clientsview.Table(scope.Theme, []api.Client{client}, viewOptions))
		})
	}

	if networkErr := cfg.checkNetwork(scope, session, clients); networkErr != nil {
		return networkErr
	}

	selected, selectErr := cfg.selectClients(clients)
	if selectErr != nil {
		return selectErr
	}

	return scope.Emit(selected, func() string {
		rendered := scope.Table(clientsview.Table(scope.Theme, selected, viewOptions))

		// The tally is for someone reading a terminal. A pipe gets the
		// table alone, also when COLUMNS gives it a width.
		if !scope.OutputIsTerminal() {
			return rendered
		}

		return layout.Rows(1, rendered, clientsview.Footer(scope.Theme, selected))
	})
}

// checkNetwork tells a network without clients from a network that does not
// exist: the first is an empty list, the second a typo worth an error. The
// networks clients are on are known from the list; only when --network
// matches none of them the configured networks are asked for.
func (cfg *getConfig) checkNetwork(scope *support.Scope, session app.Session, clients []api.Client) humane.Error {
	if cfg.network == "" {
		return nil
	}

	known := map[string]bool{}

	for _, client := range clients {
		if client.Network != "" {
			known[client.Network] = true
		}
	}

	if slices.ContainsFunc(slices.Collect(maps.Keys(known)), func(name string) bool { return strings.EqualFold(name, cfg.network) }) {
		return nil
	}

	if descriptor, registered := cfg.application.Registry().Lookup(string(resource.KindNetwork)); registered {
		configured, listErr := session.Client.ListResources(scope.Context(), session.Site, descriptor)
		if listErr != nil {
			// The check is a courtesy; without the list of networks an
			// unknown name is just an empty result.
			scope.App.Logger().Warn("networks could not be listed to check --network", "error", listErr.Error())

			return nil
		}

		for _, network := range configured {
			known[network.Metadata.Name] = true
		}
	}

	names := slices.Sorted(maps.Keys(known))
	if slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(name, cfg.network) }) {
		return nil
	}

	return humane.New(fmt.Sprintf("There is no network named %q.", cfg.network),
		fmt.Sprintf("Use one of: %s.", strings.Join(names, ", ")),
		"List the networks with `unifi networks get`.")
}

// networks completes the names of the configured networks.
func networks(application *app.App) completion.Func {
	descriptor, registered := application.Registry().Lookup(string(resource.KindNetwork))
	if !registered {
		return completion.None
	}

	return completion.Resources(application, descriptor)
}

// selectClients applies the shortcut flags, the filter, the sort order and
// the limit. Without an explicit sort key, clients that are blocked come
// after the others: they are not on the network, and mixed into the list by
// name they pass for clients that are.
func (cfg *getConfig) selectClients(clients []api.Client) ([]api.Client, error) {
	kept := make([]api.Client, 0, len(clients))

	for _, client := range clients {
		if cfg.keeps(client) {
			kept = append(kept, client)
		}
	}

	filtered, filterErr := query.FilterClients(kept, cfg.filter)
	if filterErr != nil {
		return nil, filterErr
	}

	if sortErr := query.SortClients(filtered, cfg.sort, cfg.reverse); sortErr != nil {
		return nil, sortErr
	}

	if cfg.sort == "" {
		slices.SortStableFunc(filtered, func(left, right api.Client) int {
			return cmp.Compare(blockedRank(left), blockedRank(right))
		})
	}

	if cfg.limit > 0 && len(filtered) > cfg.limit {
		filtered = filtered[:cfg.limit]
	}

	return filtered, nil
}

// blockedRank orders blocked clients after the others.
func blockedRank(client api.Client) int {
	if client.Blocked {
		return 1
	}

	return 0
}

// keeps reports whether a client passes the shortcut flags.
func (cfg *getConfig) keeps(client api.Client) bool {
	switch {
	case cfg.wired && client.Type != api.ClientWired:
		return false
	case cfg.wireless && client.Type != api.ClientWireless:
		return false
	case cfg.guests && !client.Guest:
		return false
	case cfg.blocked && !client.Blocked:
		return false
	case cfg.network != "" && !strings.EqualFold(client.Network, cfg.network):
		return false
	}

	return true
}
