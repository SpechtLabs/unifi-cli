package completion

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
)

// Accounts completes the account names of the configuration, described by
// their type.
func Accounts(application *app.App) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		file, loadErr := application.Config(cmd.Context())
		if loadErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		names := make([]string, 0, len(file.Accounts))
		for _, account := range file.Accounts {
			names = append(names, describe(account.Name, string(account.Type)))
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// Controllers completes the controller names of the configuration, described
// by their address or console ID.
func Controllers(application *app.App) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		file, loadErr := application.Config(cmd.Context())
		if loadErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		names := make([]string, 0, len(file.Controllers))
		for _, controller := range file.Controllers {
			target := controller.Address
			if target == "" {
				target = controller.ConsoleID
			}

			names = append(names, describe(controller.Name, target))
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// Consoles completes the console names of the selected context's cloud
// account, described by their model.
func Consoles(application *app.App) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
		defer cancel()

		resolved, resolveErr := application.Resolve(ctx, selection(cmd))
		if resolveErr != nil || resolved.Account.Type != config.AccountCloud {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		secret, secretErr := application.Secret(ctx, resolved.Account)
		if secretErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		consoles, consolesErr := application.SiteManager(secret.APIKey, app.CloudOf(resolved.Controller)).Consoles(ctx)
		if consolesErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		names := make([]string, 0, len(consoles))
		for _, console := range consoles {
			names = append(names, describe(console.Name, console.Model))
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}
