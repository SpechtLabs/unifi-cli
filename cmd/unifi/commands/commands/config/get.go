package config

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// setting is one preference with its value.
type setting struct {
	// Key is the dotted preference key.
	Key string `json:"key" yaml:"key"`

	// Value is the preference's value.
	Value string `json:"value" yaml:"value"`

	// Description says what the preference controls.
	Description string `json:"description" yaml:"description"`
}

// newGetCommand returns `unifi config get`.
func newGetCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:     "get [key]",
		Aliases: []string{"list", "ls"},
		Short:   "List the preferences, or print the value of one",
		Long: "List the preferences with their values, or print the value of one.\n\n" +
			"With a key the bare value is printed, ready for use in a script. Keys are\n" +
			"dotted paths below `preferences` in the configuration file:\n\n" + keyHelp(),
		Example: "  unifi config get\n" +
			"  unifi config get theme\n" +
			"  unifi config get log.level --output json",
		Args:              support.RangeArgs(0, "key"),
		ValidArgsFunction: completion.FirstArg(completeKeys),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGet(cmd, opts, args)
		},
	}
}

// runGet prints one preference or lists all of them.
func runGet(cmd *cobra.Command, opts *options, args []string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	file, loadErr := opts.application.Config(scope.Context())
	if loadErr != nil {
		return loadErr
	}

	current := file.WithDefaults().Preferences

	if len(args) == 1 {
		entry, findErr := findPreference(args[0])
		if findErr != nil {
			return findErr
		}

		found := setting{Key: entry.key, Value: entry.read(current), Description: entry.description}

		return scope.Emit(found, func() string { return valueOrBlank(found.Value) })
	}

	all := preferences()
	settings := make([]setting, 0, len(all))

	for _, entry := range all {
		settings = append(settings, setting{Key: entry.key, Value: entry.read(current), Description: entry.description})
	}

	return scope.Emit(settings, func() string {
		rows := make([][]table.Cell, 0, len(settings))

		for _, entry := range settings {
			value := table.Toned(entry.Value, theme.TonePrimary)
			if entry.Value == "" {
				value = table.Toned("-", theme.ToneSubtle)
			}

			rows = append(rows, []table.Cell{
				table.Text(entry.Key),
				value,
				table.Toned(entry.Description, theme.ToneMuted),
			})
		}

		return table.New(scope.Theme,
			table.WithColumns(
				table.Column{Header: "Key"},
				table.Column{Header: "Value", Flex: true},
				table.Column{Header: "Description", Flex: true},
			),
			table.WithRows(rows...),
		).Render(scope.Width)
	})
}

// valueOrBlank keeps an empty value visible as an empty line, so a script
// reading the output always gets one line.
func valueOrBlank(value string) string {
	if value == "" {
		return " "
	}

	return value
}

// keyHelp lists the preference keys for help texts.
func keyHelp() string {
	var help strings.Builder

	for _, entry := range preferences() {
		help.WriteString("  " + entry.key + "\n      " + entry.description + "\n")
	}

	return help.String()
}

// completeKeys completes preference keys with their descriptions.
func completeKeys(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	all := preferences()
	candidates := make([]string, 0, len(all))

	for _, entry := range all {
		candidates = append(candidates, entry.key+"\t"+entry.description)
	}

	return candidates, cobra.ShellCompDirectiveNoFileComp
}
