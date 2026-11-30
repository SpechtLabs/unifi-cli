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
			"The labels are the object's own field paths, so each can be passed to\n" +
			fmt.Sprintf("`%s set <%s> --set <path>=<value>` unchanged.\n\n", config.path(), config.argument) +
			"Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`\n" +
			"prints them in `--output yaml` and `--output json`, never in the text view.\n" +
			"When several objects share the name, `--id` picks one.",
		Example: config.example(
			"describe "+config.quotedName(),
			"describe "+config.quotedName()+" --output json",
			"describe --id <id>",
		),
		Args:              config.referenceArgs(),
		ValidArgsFunction: completion.FirstArg(completion.Resources(config.application, descriptor)),
		RunE: func(cmd *cobra.Command, args []string) error {
			scope, scopeErr := support.Begin(cmd, config.application)
			if scopeErr != nil {
				return scopeErr
			}

			session, sessionErr := scope.Session()
			if sessionErr != nil {
				return sessionErr
			}

			found, fetchErr := config.fetch(scope.Context(), session, selectorOf(cmd, args))
			if fetchErr != nil {
				return fetchErr
			}

			return scope.Emit(emitted(found, showSecrets), func() string {
				return resourcesview.Describe(scope.Theme, descriptor, shown(found), scope.Width, config.viewOptions(scope, session))
			})
		},
	}

	addIDFlag(cmd)
	addSecretsFlag(cmd, &showSecrets)

	return cmd
}
