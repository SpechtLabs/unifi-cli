package ctx

import (
	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	contextsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/contexts"
)

// newCurrentCommand returns `unifi ctx current`.
func newCurrentCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "current",
		Short: "Print the name of the current context",
		Long: "Print the name of the current context, and nothing else, so that scripts\n" +
			"can use it. Fails when no context is selected.",
		Example: "  unifi ctx current\n" +
			"  unifi ctx current --output json",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scope, scopeErr := support.Begin(cmd, opts.application)
			if scopeErr != nil {
				return scopeErr
			}

			file, loadErr := opts.application.Config(scope.Context())
			if loadErr != nil {
				return loadErr
			}

			if file.CurrentContext == "" {
				return humane.New("No context is selected.",
					"Select one with `unifi ctx use <name>`; list them with `unifi ctx get`.",
					"Sign in with `unifi login` to create your first context.")
			}

			context, findErr := find(file, file.CurrentContext)
			if findErr != nil {
				return humane.Wrap(findErr, "The current context no longer exists.",
					"Select another one with `unifi ctx use <name>`.")
			}

			return scope.Emit(contextsview.EntryOf(context, file), func() string {
				return context.Name
			})
		},
	}
}
