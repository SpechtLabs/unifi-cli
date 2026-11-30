package sites

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	sitesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/sites"
)

// newGetCommand returns `unifi sites get`.
func newGetCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:     "get [site]",
		Aliases: []string{"list", "ls"},
		Short:   "List the sites of the controller, or show one",
		Long: "List the sites of the selected context's controller. The site commands\n" +
			"act on by default is marked: the context's default site, or the one\n" +
			"given with --site.",
		Example: "  unifi sites get\n" +
			"  unifi sites get --context lake\n" +
			"  unifi sites get \"Lake House\" --output json",
		Args:              support.RangeArgs(0, "site"),
		ValidArgsFunction: completion.FirstArg(completion.Sites(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGet(cmd, opts, args)
		},
	}
}

// runGet lists the sites or shows the one named by the argument.
func runGet(cmd *cobra.Command, opts *options, args []string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	resolved, sites, listErr := list(scope, opts.application)
	if listErr != nil {
		return listErr
	}

	// The marked site is the one a command would act on. When none can be
	// chosen (several sites, no default) the list simply has no mark.
	wanted := scope.Selection().Site
	if wanted == "" {
		wanted = resolved.Context.Site
	}

	current, _ := app.PickSite(sites, wanted)
	entries := sitesview.Entries(sites, current.ID)

	if len(args) == 1 {
		site, pickErr := app.PickSite(sites, args[0])
		if pickErr != nil {
			return pickErr
		}

		entry := sitesview.Entries([]api.Site{site}, current.ID)[0]

		return scope.Emit(entry, func() string {
			return sitesview.List(scope.Theme, []sitesview.Entry{entry}, scope.Width)
		})
	}

	return scope.Emit(entries, func() string {
		return sitesview.List(scope.Theme, entries, scope.Width)
	})
}

// list connects the selected context and lists its controller's sites.
func list(scope *support.Scope, application *app.App) (config.Resolved, []api.Site, humane.Error) {
	selection := scope.Selection()

	defer scope.Working("Listing sites").Stop()

	resolved, client, connectErr := application.Connect(scope.Context(), app.Selection{Context: selection.Context})
	if connectErr != nil {
		return config.Resolved{}, nil, connectErr
	}

	sites, sitesErr := client.Sites(scope.Context())
	if sitesErr != nil {
		return config.Resolved{}, nil, humane.Wrap(sitesErr,
			fmt.Sprintf("The sites of the controller %q could not be listed.", resolved.Controller.Name),
			"Check the context with `unifi ctx describe`.")
	}

	return resolved, sites, nil
}
