package sites

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	sitesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/sites"
)

// newUseCommand returns `unifi sites use`.
func newUseCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:     "use [site]",
		Aliases: []string{"switch"},
		Short:   "Set the default site of the context",
		Long: "Make a site the default of the current context, or of the one named with\n" +
			"--context. The site is named by its name, its internal reference or its ID\n" +
			"and must exist on the controller. Without an argument, on a terminal, pick\n" +
			"the site from a list. Shorthand for `unifi ctx set --site`.",
		Example: "  unifi sites use \"Lake House\"\n" +
			"  unifi sites use default --context lake",
		Args:              support.RangeArgs(0, "site"),
		ValidArgsFunction: completion.FirstArg(completion.Sites(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			scope, scopeErr := support.Begin(cmd, opts.application)
			if scopeErr != nil {
				return scopeErr
			}

			resolved, sites, listErr := list(scope, opts.application)
			if listErr != nil {
				return listErr
			}

			site, pickErr := chosenSite(scope, opts, sites, resolved.Context.Site, args)
			if pickErr != nil {
				return pickErr
			}

			file, loadErr := support.EditableConfig(scope.Context(), opts.application)
			if loadErr != nil {
				return loadErr
			}

			edited := resolved.Context
			edited.Site = site.Name
			file.SetContext(edited)

			if saveErr := opts.application.SaveConfig(scope.Context(), file); saveErr != nil {
				return saveErr
			}

			entry := sitesview.Entry{Name: site.Name, ID: site.ID, InternalReference: site.InternalReference, Current: true}

			return scope.Success(entry,
				fmt.Sprintf("The context %q now uses the site %q by default.", edited.Name, site.Name))
		},
	}
}

// questionSite is the title of the site picker.
const questionSite = "Which site should commands use by default?"

// chosenSite returns the site to make the default: the one the argument
// names, or the one picked from the controller's sites on a terminal.
func chosenSite(scope *support.Scope, opts *options, sites []api.Site, current string, args []string) (api.Site, humane.Error) {
	if len(args) == 1 {
		return app.PickSite(sites, args[0])
	}

	names := make([]string, 0, len(sites))
	request := support.SelectRequest{Title: questionSite}

	for index, site := range sites {
		names = append(names, site.Name)
		request.Choices = append(request.Choices, support.Choice{Label: site.Name, Detail: site.InternalReference})

		if strings.EqualFold(site.Name, current) {
			request.Selected = index
		}
	}

	prompter := scope.Prompter(opts.prompter)
	if prompter == nil {
		return api.Site{}, humane.New("`unifi sites use` needs the name of a site, and no terminal is attached to pick one.",
			"Pass the name: `unifi sites use <site>`.",
			fmt.Sprintf("Available sites: %s.", strings.Join(names, ", ")))
	}

	chosen, askErr := prompter.Select(scope.Context(), request)
	if askErr != nil {
		return api.Site{}, askErr
	}

	return sites[chosen], nil
}
