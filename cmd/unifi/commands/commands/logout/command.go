// Package logout implements `unifi logout`, which removes a context and the
// API key stored for it: the reverse of `unifi login`.
package logout

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
)

// flagAll is the flag that signs out of every context.
const flagAll = "all"

// NewCommand returns the `unifi logout` command.
func NewCommand(options ...Option) *cobra.Command {
	cfg := newConfig(options...)
	all := false

	cmd := &cobra.Command{
		Use:     "logout [context]",
		Short:   "Sign out: remove a context and its stored API key",
		GroupID: support.GroupCLI,
		Long: "Sign out of a context; without an argument, of the current one.\n\n" +
			"The context is removed from the configuration. Its account and controller\n" +
			"go with it when no other context uses them, and so does the account's API\n" +
			"key in the credential store.\n\n" +
			"The API key itself stays valid. Revoke it where you created it (" + "unifi.ui.com →\n" +
			"Settings → API Keys, or the console's Settings → Control Plane →\n" +
			"Integrations) if it should stop working.",
		Example: "  unifi logout\n" +
			"  unifi logout lab --yes\n" +
			"  unifi logout --all",
		Args:              support.RangeArgs(0, "context"),
		ValidArgsFunction: completion.FirstArg(completion.Contexts(cfg.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, cfg, args, all)
		},
	}

	cmd.Flags().BoolVar(&all, flagAll, false, "sign out of every context")
	support.AddYesFlag(cmd)

	return cmd
}

// run removes the selected contexts after confirmation.
func run(cmd *cobra.Command, cfg *config, args []string, all bool) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	file, loadErr := cfg.application.Config(scope.Context())
	if loadErr != nil {
		return loadErr
	}

	if all && len(args) > 0 {
		return humane.New("`--all` signs out of every context and cannot be combined with a context name.",
			"Drop the name, or drop `--all`.")
	}

	if all && len(file.Contexts) == 0 {
		return scope.Done("There are no contexts to sign out of.")
	}

	names, question, done := file.ContextNames(), "", ""

	if all {
		question = fmt.Sprintf("Sign out of all %d contexts?", len(names))
		done = fmt.Sprintf("Signed out of all %d contexts.", len(names))
	} else {
		name, nameErr := selected(file, scope.Selection().Context, args)
		if nameErr != nil {
			return nameErr
		}

		names = []string{name}
		question = fmt.Sprintf("Sign out of the context %q?", name)
		done = fmt.Sprintf("Signed out of the context %q.", name)
	}

	if confirmErr := scope.Confirm(question); confirmErr != nil {
		return confirmErr
	}

	removal, removeErr := support.RemoveContexts(scope.Context(), cfg.application, names)
	if removeErr != nil {
		return removeErr
	}

	return scope.Success(removal, done, support.RemovalHints(removal)...)
}

// selected names the context to sign out of: the argument, the --context
// flag, or the current context.
func selected(file appconfig.File, flag string, args []string) (string, humane.Error) {
	name := flag
	if len(args) == 1 {
		name = args[0]
	}

	if name == "" {
		name = file.CurrentContext
	}

	if name == "" {
		return "", humane.New("No context is selected, so there is nothing to sign out of.",
			"Name the context: `unifi logout <context>`; list them with `unifi ctx get`.",
			"Or sign out of everything with `unifi logout --all`.")
	}

	if _, exists := file.Context(name); !exists {
		return "", humane.New(fmt.Sprintf("Context %q does not exist.", name),
			"List your contexts with `unifi ctx get`.")
	}

	return name, nil
}
