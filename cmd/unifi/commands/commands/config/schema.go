package config

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
)

// The documents a schema exists for.
const (
	schemaConfig = "config"
	schemaTheme  = "theme"
)

// newSchemaCommand returns `unifi config schema`.
func newSchemaCommand(_ *options) *cobra.Command {
	return &cobra.Command{
		Use:   "schema <config|theme>",
		Short: "Print the JSON schema of the configuration or of a theme file",
		Long: "Print the JSON schema of the configuration file or of a theme file.\n\n" +
			"The schema goes to standard output unchanged, so it can be saved for an\n" +
			"editor or a validator. Files written by unifi-cli already reference the\n" +
			"published schemas:\n\n" +
			"  " + appconfig.SchemaURL + "\n" +
			"  " + appconfig.ThemeSchemaURL,
		Example: "  unifi config schema config > config.schema.json\n" +
			"  unifi config schema theme | jq '.properties | keys'",
		Args: support.ChoiceArg("config|theme", schemaConfig, schemaTheme),
		ValidArgsFunction: completion.FirstArg(completion.Fixed(
			schemaConfig+"\tthe configuration file",
			schemaTheme+"\ta theme file",
		)),
		RunE: func(cmd *cobra.Command, args []string) error {
			schema, schemaErr := schemaFor(args[0])
			if schemaErr != nil {
				return schemaErr
			}

			if _, writeErr := cmd.OutOrStdout().Write(schema); writeErr != nil {
				return humane.Wrap(writeErr, "The schema could not be written.",
					"Check that the terminal or the pipe the command writes to is still open.")
			}

			return nil
		},
	}
}

// schemaFor returns the schema of a document kind.
func schemaFor(kind string) ([]byte, humane.Error) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case schemaConfig:
		return appconfig.Schema()
	case schemaTheme, "themes":
		return appconfig.ThemeSchema()
	}

	return nil, humane.New(fmt.Sprintf("There is no schema for %q.", kind),
		"Use `unifi config schema config` or `unifi config schema theme`.")
}
