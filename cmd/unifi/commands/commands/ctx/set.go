package ctx

import (
	"context"
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	contextsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/contexts"
)

// The names of the flags of `unifi ctx set`.
const (
	flagAccount    = "account"
	flagController = "controller"
	flagName       = "name"
	flagOffline    = "offline"
)

// setConfig holds the flags of `unifi ctx set`.
type setConfig struct {
	site       string
	account    string
	controller string
	name       string
	offline    bool

	application *app.App
}

// newSetCommand returns `unifi ctx set`.
func newSetCommand(opts *options) *cobra.Command {
	cfg := &setConfig{application: opts.application}

	cmd := &cobra.Command{
		Use:   "set [context]",
		Short: "Change the site, account, controller or name of a context",
		Long: "Change fields of a context; without an argument, of the current one.\n\n" +
			"A new default site is checked against the controller, and stored under the\n" +
			"name the controller reports, unless --offline is given. An account or a\n" +
			"controller must already exist in the configuration: `unifi login` creates\n" +
			"them.",
		Example: "  unifi ctx set --site \"Lake House\"\n" +
			"  unifi ctx set home --name house\n" +
			"  unifi ctx set lab --controller udm --account local --offline",
		Args:              support.RangeArgs(0, "context"),
		ValidArgsFunction: completion.FirstArg(completion.Contexts(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSet(cmd, cfg, args)
		},
	}

	flags := cmd.Flags()
	flags.StringVarP(&cfg.site, support.FlagSite, "s", "", "new default site; empty selects the controller's default")
	flags.StringVar(&cfg.account, flagAccount, "", "account to authenticate with")
	flags.StringVar(&cfg.controller, flagController, "", "controller to talk to")
	flags.StringVar(&cfg.name, flagName, "", "new name of the context")
	flags.BoolVar(&cfg.offline, flagOffline, false, "do not check the site against the controller")

	cmd.MarkFlagsOneRequired(support.FlagSite, flagAccount, flagController, flagName)

	_ = cmd.RegisterFlagCompletionFunc(support.FlagSite, completion.Sites(opts.application))
	_ = cmd.RegisterFlagCompletionFunc(flagAccount, completion.Accounts(opts.application))
	_ = cmd.RegisterFlagCompletionFunc(flagController, completion.Controllers(opts.application))
	_ = cmd.RegisterFlagCompletionFunc(flagName, completion.None)

	return cmd
}

// runSet edits one context.
func runSet(cmd *cobra.Command, cfg *setConfig, args []string) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	file, loadErr := support.EditableConfig(scope.Context(), cfg.application)
	if loadErr != nil {
		return loadErr
	}

	selected, targetErr := target(scope, file, args)
	if targetErr != nil {
		return targetErr
	}

	edited, editErr := cfg.edit(selected, file, cmd)
	if editErr != nil {
		return editErr
	}

	file.SetContext(edited)

	if cmd.Flags().Changed(support.FlagSite) && cfg.site != "" && !cfg.offline {
		working := scope.Working("Checking the site")
		site, siteErr := cfg.checkSite(scope.Context(), file, edited.Name)
		working.Stop()

		if siteErr != nil {
			return siteErr
		}

		edited.Site = site
		file.SetContext(edited)
	}

	if cfg.name != "" && cfg.name != edited.Name {
		if renameErr := file.RenameContext(edited.Name, cfg.name); renameErr != nil {
			return renameErr
		}

		edited.Name = cfg.name
	}

	if saveErr := cfg.application.SaveConfig(scope.Context(), file); saveErr != nil {
		return saveErr
	}

	return scope.Success(contextsview.EntryOf(edited, file), fmt.Sprintf("Updated the context %q.", edited.Name))
}

// edit applies the account, controller and site flags to a context.
func (cfg *setConfig) edit(selected config.Context, file config.File, cmd *cobra.Command) (config.Context, humane.Error) {
	if cfg.account != "" {
		if _, exists := file.Account(cfg.account); !exists {
			return config.Context{}, humane.New(fmt.Sprintf("The account %q does not exist.", cfg.account),
				fmt.Sprintf("Known accounts: %s.", accountNames(file)),
				"Create an account by signing in with `unifi login`.")
		}

		selected.Account = cfg.account
	}

	if cfg.controller != "" {
		if _, exists := file.Controller(cfg.controller); !exists {
			return config.Context{}, humane.New(fmt.Sprintf("The controller %q does not exist.", cfg.controller),
				fmt.Sprintf("Known controllers: %s.", controllerNames(file)),
				"Add a controller by signing in with `unifi login`.")
		}

		selected.Controller = cfg.controller
	}

	if cmd.Flags().Changed(support.FlagSite) {
		selected.Site = strings.TrimSpace(cfg.site)
	}

	if strings.ContainsAny(cfg.name, " \t/") {
		return config.Context{}, humane.New("A context name cannot contain spaces or slashes.",
			"Pass a short name such as `--name home`.")
	}

	return selected, nil
}

// checkSite asks the context's controller whether the site exists and
// returns the site's name as the controller spells it.
func (cfg *setConfig) checkSite(ctx context.Context, file config.File, name string) (string, humane.Error) {
	callCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	offlineAdvice := "Pass `--" + flagOffline + "` to store the site without checking it."

	resolved, resolveErr := file.Resolve(name)
	if resolveErr != nil {
		return "", resolveErr
	}

	client, connectErr := cfg.application.ConnectResolved(callCtx, resolved)
	if connectErr != nil {
		return "", humane.Wrap(connectErr, "The site could not be checked against the controller.", offlineAdvice)
	}

	sites, sitesErr := client.Sites(callCtx)
	if sitesErr != nil {
		return "", humane.Wrap(sitesErr, "The site could not be checked against the controller.", offlineAdvice)
	}

	site, pickErr := app.PickSite(sites, cfg.site)
	if pickErr != nil {
		return "", pickErr
	}

	return site.Name, nil
}

// accountNames lists the account names for a message.
func accountNames(file config.File) string {
	names := make([]string, 0, len(file.Accounts))
	for _, account := range file.Accounts {
		names = append(names, account.Name)
	}

	return orNone(names)
}

// controllerNames lists the controller names for a message.
func controllerNames(file config.File) string {
	names := make([]string, 0, len(file.Controllers))
	for _, controller := range file.Controllers {
		names = append(names, controller.Name)
	}

	return orNone(names)
}

// orNone joins names for a message, or says that there are none.
func orNone(names []string) string {
	if len(names) == 0 {
		return "none"
	}

	return strings.Join(names, ", ")
}
