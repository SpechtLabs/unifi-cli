package users

import (
	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	usersview "github.com/spechtlabs/unifi-cli/pkg/tui/views/users"
)

// newGetCommand returns `unifi users get`.
func newGetCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:     "get [user]",
		Aliases: []string{"list", "ls"},
		Short:   "List administrators, or show one",
		Long: "List the administrators of the controller with their role and when they\n" +
			"last signed in. Name one by login name or e-mail address to show only\n" +
			"that administrator.",
		Example: "  unifi users get\n" +
			"  unifi users get --output wide\n" +
			"  unifi users get admin --output yaml",
		Args:              support.RangeArgs(0, "user"),
		ValidArgsFunction: completion.FirstArg(completion.Admins(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			scope, scopeErr := support.Begin(cmd, opts.application)
			if scopeErr != nil {
				return scopeErr
			}

			all, adminsErr := load(scope)
			if adminsErr != nil {
				return adminsErr
			}

			viewOptions := usersview.Options{Wide: scope.Wide(), Now: opts.application.Now()}

			if len(args) == 1 {
				admin, findErr := query.FindAdmin(all, args[0])
				if findErr != nil {
					return findErr
				}

				return scope.Emit(admin, func() string {
					return scope.Table(usersview.Table(scope.Theme, []api.Admin{admin}, viewOptions))
				})
			}

			return scope.Emit(all, func() string {
				return scope.Table(usersview.Table(scope.Theme, all, viewOptions))
			})
		},
	}
}

// load lists the administrators of the selected context's controller.
func load(scope *support.Scope) ([]api.Admin, humane.Error) {
	defer scope.Working("Listing administrators").Stop()

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return nil, sessionErr
	}

	return session.Client.Admins(scope.Context(), session.Site)
}
