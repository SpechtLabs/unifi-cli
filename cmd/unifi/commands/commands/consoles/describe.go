package consoles

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	consolesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/consoles"
)

// newDescribeCommand returns `unifi consoles describe`.
func newDescribeCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "describe <console>",
		Short: "Show everything the account knows about one console",
		Long:  "Show one console of the account, named by its name or its ID.",
		Example: "  unifi consoles describe \"Dream Machine Pro Max\"\n" +
			"  unifi consoles describe \"Dream Machine Pro Max\" --output yaml",
		Args:              support.ExactArgs("console"),
		ValidArgsFunction: completion.FirstArg(completion.Consoles(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			scope, scopeErr := support.Begin(cmd, opts.application)
			if scopeErr != nil {
				return scopeErr
			}

			resolved, consoles, listErr := list(scope, opts.application)
			if listErr != nil {
				return listErr
			}

			console, findErr := find(consoles, args[0])
			if findErr != nil {
				return findErr
			}

			return scope.Emit(console, func() string {
				return consolesview.Describe(scope.Theme, console, scope.Width, consolesview.Options{
					Now:       opts.application.Now(),
					CurrentID: resolved.Controller.ConsoleID,
				})
			})
		},
	}
}
