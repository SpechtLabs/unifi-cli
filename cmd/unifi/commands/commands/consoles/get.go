package consoles

import (
	"context"
	"fmt"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	consolesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/consoles"
)

// listTimeout bounds the call that lists the account's consoles.
const listTimeout = 30 * time.Second

// newGetCommand returns `unifi consoles get`.
func newGetCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:     "get [console]",
		Aliases: []string{"list", "ls"},
		Short:   "List the consoles of the account, or show one",
		Long: "List the consoles the UI account of the selected context can access, with\n" +
			"their model, UniFi OS version and connection to the cloud. The console the\n" +
			"context talks to is marked. Add a context for another console with\n" +
			"`unifi login --console <name>`.",
		Example: "  unifi consoles get\n" +
			"  unifi consoles get --output wide\n" +
			"  unifi consoles get --context cloud --output json",
		Args:              support.RangeArgs(0, "console"),
		ValidArgsFunction: completion.FirstArg(completion.Consoles(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			scope, scopeErr := support.Begin(cmd, opts.application)
			if scopeErr != nil {
				return scopeErr
			}

			defer scope.Working("Listing consoles").Stop()

			resolved, consoles, listErr := list(scope, opts.application)
			if listErr != nil {
				return listErr
			}

			viewOptions := consolesview.Options{
				Wide:      scope.Wide(),
				Now:       opts.application.Now(),
				CurrentID: resolved.Controller.ConsoleID,
			}

			if len(args) == 1 {
				console, findErr := find(consoles, args[0])
				if findErr != nil {
					return findErr
				}

				return scope.Emit(console, func() string {
					return consolesview.List(scope.Theme, []api.Console{console}, scope.Width, viewOptions)
				})
			}

			return scope.Emit(consoles, func() string {
				return consolesview.List(scope.Theme, consoles, scope.Width, viewOptions)
			})
		},
	}
}

// list returns the consoles of the selected context's account. Only cloud
// accounts know consoles.
func list(scope *support.Scope, application *app.App) (config.Resolved, []api.Console, humane.Error) {
	resolved, resolveErr := application.Resolve(scope.Context(), scope.Selection())
	if resolveErr != nil {
		return config.Resolved{}, nil, resolveErr
	}

	if resolved.Account.Type != config.AccountCloud {
		return config.Resolved{}, nil, humane.New(
			fmt.Sprintf("The context %q uses a local account, which knows only its own controller and no consoles.", resolved.Context.Name),
			"Consoles are listed by the UniFi Site Manager: sign in with `unifi login` (without `--local`) to add a cloud context.",
			"Use `--context <name>` to select a cloud context; `unifi ctx get` lists them with their type.",
			"Inspect this context's controller with `unifi ctx describe`.")
	}

	secret, secretErr := application.Secret(scope.Context(), resolved.Account)
	if secretErr != nil {
		return config.Resolved{}, nil, secretErr
	}

	callCtx, cancel := context.WithTimeout(scope.Context(), listTimeout)
	defer cancel()

	consoles, consolesErr := application.SiteManager(secret.APIKey, app.CloudOf(resolved.Controller)).Consoles(callCtx)
	if consolesErr != nil {
		return config.Resolved{}, nil, humane.Wrap(consolesErr,
			fmt.Sprintf("The consoles of the account %q could not be listed.", resolved.Account.Name),
			"Check the context with `unifi ctx describe`.",
			"Sign in again with `unifi login` if the API key was revoked.")
	}

	return resolved, consoles, nil
}

// find resolves a console by name or ID.
func find(consoles []api.Console, reference string) (api.Console, humane.Error) {
	names := make([]string, 0, len(consoles))

	for _, console := range consoles {
		if strings.EqualFold(console.Name, reference) || console.ID == reference {
			return console, nil
		}

		names = append(names, console.Name)
	}

	available := "none"
	if len(names) > 0 {
		available = strings.Join(names, ", ")
	}

	return api.Console{}, humane.New(fmt.Sprintf("The account has no console named %q.", reference),
		fmt.Sprintf("Available consoles: %s.", available),
		"List them with `unifi consoles get`.")
}
