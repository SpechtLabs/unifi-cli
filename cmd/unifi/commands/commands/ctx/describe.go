package ctx

import (
	"context"
	"time"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	contextsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/contexts"
)

// checkTimeout bounds the connectivity check of `unifi ctx describe`.
const checkTimeout = 15 * time.Second

// describeConfig holds the flags of `unifi ctx describe`.
type describeConfig struct {
	offline bool

	application *app.App
}

// newDescribeCommand returns `unifi ctx describe`.
func newDescribeCommand(opts *options) *cobra.Command {
	cfg := &describeConfig{application: opts.application}

	cmd := &cobra.Command{
		Use:   "describe [context]",
		Short: "Show everything about a context and check that it works",
		Long: "Show what a context resolves to: its account and where the API key is\n" +
			"stored, its controller and how it is reached, and its default site.\n\n" +
			"Unless --offline is given, the controller is asked for its version and its\n" +
			"sites, which proves that the address, the certificate and the API key all\n" +
			"work. This is the first thing to run when a command cannot connect.\n\n" +
			"The command doubles as a health check: it exits 1 when the controller\n" +
			"cannot be reached or rejects the API key, after showing what it found and\n" +
			"what to do about it. With --offline nothing is checked and it exits 0.",
		Example: "  unifi ctx describe\n" +
			"  unifi ctx describe home --offline\n" +
			"  unifi ctx describe home --output yaml\n" +
			"  unifi ctx describe home > /dev/null || echo \"home is down\"",
		Args:              support.RangeArgs(0, "context"),
		ValidArgsFunction: completion.FirstArg(completion.Contexts(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDescribe(cmd, cfg, args)
		},
	}

	cmd.Flags().BoolVar(&cfg.offline, "offline", false, "do not contact the controller")

	return cmd
}

// runDescribe shows one context and, unless told otherwise, checks it.
func runDescribe(cmd *cobra.Command, cfg *describeConfig, args []string) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	file, loadErr := cfg.application.Config(scope.Context())
	if loadErr != nil {
		return loadErr
	}

	selected, targetErr := target(scope, file, args)
	if targetErr != nil {
		return targetErr
	}

	account, _ := file.Account(selected.Account)
	controller, _ := file.Controller(selected.Controller)

	// A context that names a missing account or controller still shows what
	// it names, so the detail says what to repair.
	if account.Name == "" {
		account.Name = selected.Account
	}

	if controller.Name == "" {
		controller.Name = selected.Controller
	}

	detail := contextsview.Detail{
		Name:            selected.Name,
		Current:         selected.Name == file.CurrentContext,
		Site:            selected.Site,
		Account:         account,
		Controller:      controller,
		CredentialStore: support.CredentialBackend(scope.Context(), cfg.application, selected.Account),
		Now:             cfg.application.Now(),
	}

	if !cfg.offline {
		working := scope.Working("Checking the controller")
		detail.Check = check(scope.Context(), cfg.application, file, selected.Name)
		working.Stop()
	}

	if emitErr := scope.Emit(detail, func() string {
		return contextsview.Describe(scope.Theme, detail, scope.Width)
	}); emitErr != nil {
		return emitErr
	}

	// The view already says what is wrong and what to do; the exit code
	// tells scripts that the check failed.
	if detail.Check != nil && !detail.Check.Reachable {
		return support.ExitCodeError{Code: support.ExitError}
	}

	return nil
}

// check asks the context's controller for its version and its sites.
func check(ctx context.Context, application *app.App, file config.File, name string) *contextsview.Check {
	callCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	resolved, resolveErr := file.Resolve(name)
	if resolveErr != nil {
		return failed(resolveErr)
	}

	client, connectErr := application.ConnectResolved(callCtx, resolved)
	if connectErr != nil {
		return failed(connectErr)
	}

	info, infoErr := client.Info(callCtx)
	if infoErr != nil {
		// A pinned certificate that no longer matches is not explained
		// like any untrusted one.
		if mismatch := support.PinMismatch(support.PinDirectory(application), resolved.Controller, infoErr); mismatch != nil {
			return failed(mismatch)
		}

		return failed(infoErr)
	}

	sites, sitesErr := client.Sites(callCtx)
	if sitesErr != nil {
		return failed(sitesErr)
	}

	passed := &contextsview.Check{Reachable: true, Version: info.ApplicationVersion, Sites: make([]string, 0, len(sites))}
	for _, site := range sites {
		passed.Sites = append(passed.Sites, site.Name)
	}

	return passed
}

// failed turns the failure of a check into its outcome.
func failed(problem error) *contextsview.Check {
	message, advice, causes := support.Explain(problem)

	return &contextsview.Check{Problem: message, Advice: advice, Causes: causes}
}
