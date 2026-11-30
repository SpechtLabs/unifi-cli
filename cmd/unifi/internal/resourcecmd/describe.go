package resourcecmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	resourcesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/resources"
)

// newDescribeCommand returns `describe <name>`.
func newDescribeCommand(config *config) *cobra.Command {
	descriptor := config.descriptor
	showSecrets := false

	cmd := &cobra.Command{
		Use:   fmt.Sprintf("describe <%s>", config.argument),
		Short: fmt.Sprintf("Show every field of one %s", descriptor.Singular),
		Long: fmt.Sprintf("Show every field of one %s.\n\n", descriptor.Singular) +
			"The kinds people look at most are laid out in words, with references\n" +
			"shown by name; the others list their fields under the paths that\n" +
			fmt.Sprintf("`%s set <%s> --set <path>=<value>` takes. `--output yaml` always\n", config.path(), config.argument) +
			"prints the complete object as the controller spells it.\n\n" +
			"Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`\n" +
			"prints them in `--output yaml` and `--output json`, never in the text view.\n" +
			"When several objects share the name, `--id` picks one.",
		Example: config.example(
			"describe "+config.quotedName(),
			"describe "+config.quotedName()+" --output json",
			"describe --id <id>",
		),
		Args:              config.referenceArgs(),
		ValidArgsFunction: completion.FirstArg(completion.ResourcesDescribed(config.application, descriptor, config.descriptions)),
		RunE: func(cmd *cobra.Command, args []string) error {
			scope, scopeErr := support.Begin(cmd, config.application)
			if scopeErr != nil {
				return scopeErr
			}

			defer scope.Working("Looking up the " + descriptor.Singular).Stop()

			session, sessionErr := scope.Session()
			if sessionErr != nil {
				return sessionErr
			}

			found, _, fetchErr := config.fetch(scope.Context(), session, selectorOf(cmd, args))
			if fetchErr != nil {
				return fetchErr
			}

			return scope.Emit(emitted(found, showSecrets), func() string {
				// The detail view names every reference, shown in the
				// table or not.
				options := resourcesview.Options{
					NameHeader: config.nameHeader,
					References: config.references(scope.Context(), session, true),
					Location:   config.application.Now().Location(),
				}

				return resourcesview.Describe(scope.Theme, descriptor, shown(found), scope.Width, options)
			})
		},
	}

	addIDFlag(cmd)
	config.addKeyFlags(cmd)
	addSecretsFlag(cmd, &showSecrets)

	return cmd
}
