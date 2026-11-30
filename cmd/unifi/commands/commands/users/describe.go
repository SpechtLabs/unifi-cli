package users

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	usersview "github.com/spechtlabs/unifi-cli/pkg/tui/views/users"
)

// newDescribeCommand returns `unifi users describe`.
func newDescribeCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:               "describe <user>",
		Short:             "Show everything known about one administrator",
		Example:           "  unifi users describe admin\n  unifi users describe viewer@example.net --output json",
		Args:              support.ExactArgs("user"),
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

			admin, findErr := query.FindAdmin(all, args[0])
			if findErr != nil {
				return findErr
			}

			return scope.Emit(admin, func() string {
				return usersview.Describe(scope.Theme, admin, scope.Width, usersview.Options{Now: opts.application.Now()})
			})
		},
	}
}
