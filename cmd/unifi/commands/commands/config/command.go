package config

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi config` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "config",
		Aliases: []string{"configuration"},
		Short:   "View and edit the configuration of unifi-cli",
		Long: "View and edit the configuration of unifi-cli.\n\n" +
			"The configuration file holds your accounts, controllers and contexts\n" +
			"(managed with `unifi login` and `unifi ctx`) and your preferences: theme,\n" +
			"output format, dashboard layout, logging and the prompt segment. API keys\n" +
			"are never stored in it; they live in the OS keychain or, on machines\n" +
			"without one or with UNIFI_CREDENTIAL_STORE=file, in the credentials file\n" +
			"next to it, which only you can read.",
		GroupID: support.GroupCLI,
	})

	cmd.AddCommand(
		newViewCommand(opts),
		newGetCommand(opts),
		newSetCommand(opts),
		newEditCommand(opts),
		newInitCommand(opts),
		newPathCommand(opts),
		newSchemaCommand(opts),
	)

	return cmd
}
