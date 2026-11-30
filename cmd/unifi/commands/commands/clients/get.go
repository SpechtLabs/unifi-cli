package clients

import (
	"strings"

	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/query"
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
			"Narrow the list with the shortcut flags or with --filter, which takes\n" +
			"comma-separated terms such as `type=WIRELESS,signalDbm<-70` or a bare word\n" +
			"that matches any text field. Fields: " + strings.Join(query.ClientFields(), ", ") + ".",
		Example: "  unifi clients get\n" +
			"  unifi clients get --wireless --sort signal\n" +
			"  unifi clients get --network IoT --output wide\n" +
			"  unifi clients get --filter 'experience<60'\n" +
			"  unifi clients get --sort usage --limit 10\n" +
			"  unifi clients get macbook --output yaml",
		Args:              support.RangeArgs(0, "client"),
		ValidArgsFunction: completion.FirstArg(completion.Clients(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGet(cmd, cfg, args)
		},
	}

	flags := cmd.Flags()
	flags.StringVarP(&cfg.filter, "filter", "f", "", "filter expression, such as 'type=WIRELESS,signalDbm<-70'")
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
	_ = cmd.RegisterFlagCompletionFunc("filter", completion.None)
	_ = cmd.RegisterFlagCompletionFunc("network", completion.None)

	return cmd
}

// runGet lists the clients or shows the one named by the argument.
func runGet(cmd *cobra.Command, cfg *getConfig, args []string) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	clients, clientsErr := session.Client.Clients(scope.Context(), session.Site)
	if clientsErr != nil {
		return clientsErr
	}

	viewOptions := clientsview.Options{Wide: scope.Wide(), Now: cfg.application.Now()}

	if len(args) == 1 {
		client, findErr := query.FindClient(clients, args[0])
		if findErr != nil {
			return findErr
		}

		return scope.Emit(client, func() string {
			return clientsview.List(scope.Theme, []api.Client{client}, scope.Width, viewOptions)
		})
	}

	selected, selectErr := cfg.selectClients(clients)
	if selectErr != nil {
		return selectErr
	}

	return scope.Emit(selected, func() string {
		return clientsview.List(scope.Theme, selected, scope.Width, viewOptions)
	})
}

// selectClients applies the shortcut flags, the filter, the sort order and
// the limit.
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

	if cfg.limit > 0 && len(filtered) > cfg.limit {
		filtered = filtered[:cfg.limit]
	}

	return filtered, nil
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
