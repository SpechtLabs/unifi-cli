package ctx

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// newDeleteCommand returns `unifi ctx delete`.
func newDeleteCommand(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "delete <context>",
		Aliases: []string{"rm", "remove"},
		Short:   "Delete a context",
		Long: "Delete a context from the configuration.\n\n" +
			"The account and the controller go with it when no other context uses them,\n" +
			"and so does the account's API key in the credential store. The key itself\n" +
			"stays valid: revoke it where you created it if it should stop working.\n" +
			"`unifi logout` does the same for the current context.",
		Example: "  unifi ctx delete lab\n" +
			"  unifi ctx delete lab --yes",
		Args:              support.ExactArgs("context"),
		ValidArgsFunction: completion.FirstArg(completion.Contexts(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			scope, scopeErr := support.Begin(cmd, opts.application)
			if scopeErr != nil {
				return scopeErr
			}

			file, loadErr := opts.application.Config(scope.Context())
			if loadErr != nil {
				return loadErr
			}

			selected, findErr := find(file, args[0])
			if findErr != nil {
				return findErr
			}

			if confirmErr := scope.Confirm(fmt.Sprintf("Delete the context %q?", selected.Name)); confirmErr != nil {
				return confirmErr
			}

			// A removal that happened is reported even when a key could not
			// be deleted afterwards; that failure follows as the error.
			removal, removeErr := support.RemoveContexts(scope.Context(), opts.application, []string{selected.Name})
			if removeErr != nil && len(removal.Contexts) == 0 {
				return removeErr
			}

			if successErr := scope.Success(removal, fmt.Sprintf("Deleted the context %q.", selected.Name), support.RemovalHints(removal)...); successErr != nil {
				return successErr
			}

			if removeErr != nil {
				return removeErr
			}

			return nil
		},
	}

	support.AddYesFlag(cmd)

	return cmd
}
