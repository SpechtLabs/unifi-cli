// Package logout implements `unifi logout`, which removes a context and the
// API key stored for it: the reverse of `unifi login`. A key that
// `unifi login --sso` created can also be revoked at Ubiquiti.
//
//	command.go  the cobra command, its flags and the removal of contexts
//	options.go  the collaborators
//	revoke.go   revoking the API key a sign-in created
package logout

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
)

// The names of the command's flags.
const (
	flagAll    = "all"
	flagRevoke = "revoke-key"
	flagKeep   = "keep-key"
)

// keysURL is where the API keys of a UI account are managed.
const keysURL = "https://unifi.ui.com/settings/api-keys"

// flags holds the values of the command's flags.
type flags struct {
	all    bool
	revoke bool
	keep   bool
}

// Result is the outcome of a sign-out.
type Result struct {
	support.Removal `yaml:",inline"`

	// RevokedKeys names the API keys that were revoked at Ubiquiti.
	RevokedKeys []string `json:"revokedKeys" yaml:"revokedKeys"`

	// KeptKeys names the API keys a sign-in created that are still valid at
	// Ubiquiti, although their accounts were removed.
	KeptKeys []string `json:"keptKeys" yaml:"keptKeys"`
}

// NewCommand returns the `unifi logout` command.
func NewCommand(options ...Option) *cobra.Command {
	cfg := newConfig(options...)
	values := &flags{}

	cmd := &cobra.Command{
		Use:     "logout [context]",
		Short:   "Sign out: remove a context and its stored API key",
		GroupID: support.GroupCLI,
		Long: "Sign out of a context; without an argument, of the current one.\n\n" +
			"The context is removed from the configuration. Its account and controller\n" +
			"go with it when no other context uses them, and so does the account's API\n" +
			"key in the credential store.\n\n" +
			"Removing the key from this machine does not invalidate it. A key that\n" +
			"`unifi login --sso` created can be revoked at Ubiquiti as part of the\n" +
			"sign-out: on a terminal you are asked, in scripts pass --revoke-key. That\n" +
			"needs a session with your UI account; when the one saved at sign-in has\n" +
			"expired you are asked for your password again, and without a terminal the\n" +
			"key is kept and the command fails after signing out. With --yes and\n" +
			"neither flag, the key is kept.\n\n" +
			"A key you created yourself is never revoked: delete it where you created\n" +
			"it (" + keysURL + ", or the console's Settings →\n" +
			"Control Plane → Integrations) if it should stop working.",
		Example: "  unifi logout\n" +
			"  unifi logout lab --yes\n" +
			"  unifi logout --yes --revoke-key\n" +
			"  unifi logout --all",
		Args:              support.RangeArgs(0, "context"),
		ValidArgsFunction: completion.FirstArg(completion.Contexts(cfg.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, cfg, values, args)
		},
	}

	cmd.Flags().BoolVar(&values.all, flagAll, false, "sign out of every context")
	cmd.Flags().BoolVar(&values.revoke, flagRevoke, false, "also revoke the API key at Ubiquiti, if unifi login --sso created it")
	cmd.Flags().BoolVar(&values.keep, flagKeep, false, "leave the API key valid at Ubiquiti without asking")
	cmd.MarkFlagsMutuallyExclusive(flagRevoke, flagKeep)
	support.AddYesFlag(cmd)

	return cmd
}

// run removes the selected contexts after confirmation.
func run(cmd *cobra.Command, cfg *config, values *flags, args []string) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	file, loadErr := cfg.application.Config(scope.Context())
	if loadErr != nil {
		return loadErr
	}

	if values.all && len(args) > 0 {
		return humane.New("`--all` signs out of every context and cannot be combined with a context name.",
			"Drop the name, or drop `--all`.")
	}

	if values.all && len(file.Contexts) == 0 {
		return scope.Done("There are no contexts to sign out of.")
	}

	names, question, done := file.ContextNames(), "", ""

	if values.all {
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

	session := &signOut{scope: scope, cfg: cfg, values: values, prompter: scope.Prompter(cfg.prompter)}

	if confirmErr := session.confirm(question); confirmErr != nil {
		return confirmErr
	}

	// The keys are revoked first: revoking needs the account entries and the
	// saved session, which the removal deletes.
	revocation := session.revokeKeys(file, names)

	// A sign-out that happened is reported even when a key could not be
	// deleted from the credential store afterwards; that failure follows.
	removal, removeErr := support.RemoveContexts(scope.Context(), cfg.application, names)
	if removeErr != nil && len(removal.Contexts) == 0 {
		return removeErr
	}

	result := Result{Removal: removal, RevokedKeys: revocation.revoked, KeptKeys: revocation.kept}

	if successErr := scope.Success(result, done, append(support.RemovalHints(removal), revocation.hints()...)...); successErr != nil {
		return successErr
	}

	if removeErr != nil {
		return removeErr
	}

	// A key that was to be revoked and was not is a failure, even though the
	// sign-out itself went through.
	return revocation.failure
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
