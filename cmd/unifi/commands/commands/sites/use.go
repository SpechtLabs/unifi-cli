package sites

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	sitesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/sites"
)

// newUseCommand returns `unifi sites use`.
func newUseCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:     "use <site>",
		Aliases: []string{"switch"},
		Short:   "Set the default site of the context",
		Long: "Make a site the default of the current context, or of the one named with\n" +
			"--context. The site is named by its name, its internal reference or its ID\n" +
			"and must exist on the controller. Shorthand for `unifi ctx set --site`.",
		Example: "  unifi sites use \"Lake House\"\n" +
			"  unifi sites use default --context lake",
		Args:              support.ExactArgs("site"),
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

			site, pickErr := app.PickSite(sites, args[0])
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
