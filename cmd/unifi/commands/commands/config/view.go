package config

import (
	"bytes"
	"strings"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/output"
)

// newViewCommand returns `unifi config view`.
func newViewCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:     "view",
		Aliases: []string{"show"},
		Short:   "Print the effective configuration",
		Long: "Print the effective configuration: the file's content with every\n" +
			"preference it leaves out filled with its default. The output is YAML unless\n" +
			"`--output json` is given. It never contains API keys.",
		Example: "  unifi config view\n" +
			"  unifi config view --output json | jq .preferences.theme",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scope, scopeErr := support.Begin(cmd, opts.application)
			if scopeErr != nil {
				return scopeErr
			}

			file, loadErr := opts.application.Config(scope.Context())
			if loadErr != nil {
				return loadErr
			}

			file = file.WithDefaults()

			if scope.Structured() {
				return scope.Emit(file, func() string { return "" })
			}

			var document bytes.Buffer
			if encodeErr := output.WriteYAML(&document, file); encodeErr != nil {
				return encodeErr
			}

			return scope.Print(strings.TrimRight(document.String(), "\n"))
		},
	}
}
