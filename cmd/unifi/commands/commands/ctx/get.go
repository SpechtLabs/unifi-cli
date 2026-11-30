package ctx

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	contextsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/contexts"
)

// newGetCommand returns `unifi ctx get`.
func newGetCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:     "get [context]",
		Aliases: []string{"list", "ls"},
		Short:   "List the contexts, or show one",
		Long: "List the contexts of the configuration with the account, controller and\n" +
			"default site each one resolves to. The current context is marked.",
		Example: "  unifi ctx get\n" +
			"  unifi ctx get home\n" +
			"  unifi ctx get --output json",
		Args:              support.RangeArgs(0, "context"),
		ValidArgsFunction: completion.FirstArg(completion.Contexts(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGet(cmd, opts, args)
		},
	}
}

// runGet lists the contexts or shows the one named by the argument.
func runGet(cmd *cobra.Command, opts *options, args []string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	file, loadErr := opts.application.Config(scope.Context())
	if loadErr != nil {
		return loadErr
	}

	if len(args) == 1 {
		context, findErr := find(file, args[0])
		if findErr != nil {
			return findErr
		}

		entry := contextsview.EntryOf(context, file)

		return scope.Emit(entry, func() string {
			return render(scope, []contextsview.Entry{entry})
		})
	}

	entries := contextsview.Entries(file)

	return scope.Emit(entries, func() string {
		return render(scope, entries)
	})
}

// render draws the contexts, with where each controller is for --output
// wide.
func render(scope *support.Scope, entries []contextsview.Entry) string {
	if scope.Wide() {
		return contextsview.WideList(scope.Theme, entries, scope.Width)
	}

	return contextsview.List(scope.Theme, entries, scope.Width)
}
