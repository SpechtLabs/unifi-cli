package config

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// newSetCommand returns `unifi config set`.
func newSetCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a preference",
		Long: "Set a preference and save the configuration.\n\n" +
			"The value is validated before anything is written: a theme must exist, an\n" +
			"enumerated preference must use one of its values, the dashboard refresh\n" +
			"must be a duration. Preferences that can be switched off take an empty\n" +
			"value. Keys:\n\n" + keyHelp(),
		Example: "  unifi config set theme nord\n" +
			"  unifi config set colorScheme dark\n" +
			"  unifi config set output json\n" +
			"  unifi config set prompt.format '{context} · {site}'\n" +
			"  unifi config set telemetry.otlpEndpoint http://localhost:4318\n" +
			"  unifi config set telemetry.otlpEndpoint \"\"",
		Args:              support.ExactArgs("key", "value"),
		ValidArgsFunction: completeSet(opts),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSet(cmd, opts, args[0], args[1])
		},
	}
}

// runSet validates and stores one preference.
func runSet(cmd *cobra.Command, opts *options, key, value string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	entry, findErr := findPreference(key)
	if findErr != nil {
		return findErr
	}

	stored, validateErr := entry.validate(opts.application, value)
	if validateErr != nil {
		return validateErr
	}

	file, loadErr := opts.application.Config(scope.Context())
	if loadErr != nil {
		return loadErr
	}

	entry.write(&file.Preferences, stored)

	if saveErr := opts.application.SaveConfig(scope.Context(), file); saveErr != nil {
		return saveErr
	}

	changed := setting{Key: entry.key, Value: stored, Description: entry.description}
	message := fmt.Sprintf("Set %s to %q.", entry.key, stored)

	if stored == "" {
		message = fmt.Sprintf("Cleared %s.", entry.key)
	}

	return scope.Success(changed, message)
}

// completeSet completes the key, then the values of an enumerated key.
func completeSet(opts *options) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return completeKeys(cmd, args, toComplete)
		}

		if len(args) > 1 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		entry, findErr := findPreference(args[0])
		if findErr != nil || entry.values == nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		return entry.values(opts.application), cobra.ShellCompDirectiveNoFileComp
	}
}
