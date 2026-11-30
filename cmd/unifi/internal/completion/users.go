package completion

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/internal/app"
)

// Admins completes administrator names, described by their e-mail address.
func Admins(application *app.App) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
		defer cancel()

		session, sessionErr := application.Session(ctx, selection(cmd))
		if sessionErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		admins, adminsErr := session.Client.Admins(ctx, session.Site)
		if adminsErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		names := make([]string, 0, len(admins))
		for _, admin := range admins {
			names = append(names, describe(admin.Name, admin.Email))
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}
