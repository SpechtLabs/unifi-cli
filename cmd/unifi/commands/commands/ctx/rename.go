package ctx

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	contextsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/contexts"
)

// newRenameCommand returns `unifi ctx rename`.
func newRenameCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:               "rename <old> <new>",
		Aliases:           []string{"mv"},
		Short:             "Rename a context",
		Long:              "Rename a context. It stays the current context when it was.",
		Example:           "  unifi ctx rename dream-machine-pro-max home",
		Args:              support.ExactArgs("old", "new"),
		ValidArgsFunction: completion.FirstArg(completion.Contexts(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			scope, scopeErr := support.Begin(cmd, opts.application)
			if scopeErr != nil {
				return scopeErr
			}

			if strings.TrimSpace(args[1]) == "" || strings.ContainsAny(args[1], " \t/") {
				return humane.New("A context name cannot be empty or contain spaces or slashes.",
					"Pass a short name, for example `unifi ctx rename "+args[0]+" home`.")
			}

			file, loadErr := support.EditableConfig(scope.Context(), opts.application)
			if loadErr != nil {
				return loadErr
			}

			if _, findErr := find(file, args[0]); findErr != nil {
				return findErr
			}

			if renameErr := file.RenameContext(args[0], args[1]); renameErr != nil {
				return renameErr
			}

			if saveErr := opts.application.SaveConfig(scope.Context(), file); saveErr != nil {
				return saveErr
			}

			renamed, _ := file.Context(args[1])

			return scope.Success(contextsview.EntryOf(renamed, file),
				fmt.Sprintf("Renamed the context %q to %q.", args[0], args[1]))
		},
	}
}
