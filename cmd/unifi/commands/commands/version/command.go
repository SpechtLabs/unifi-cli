// Package version implements `unifi version`, which prints the build
// information of the binary.
package version

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/logo"
)

// NewCommand returns the `unifi version` command.
func NewCommand(options ...Option) *cobra.Command {
	cfg := newConfig(options...)

	return &cobra.Command{
		Use:     "version",
		Short:   "Show the version of unifi-cli",
		GroupID: support.GroupCLI,
		Args:    cobra.NoArgs,
		Example: "  unifi version\n  unifi version --output json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			scope, scopeErr := support.Begin(cmd, cfg.application)
			if scopeErr != nil {
				return scopeErr
			}

			build := cfg.application.Build()

			return scope.Emit(build, func() string {
				banner := logo.New(scope.Theme,
					logo.WithTagline("Your UniFi network from the terminal"),
					logo.WithVersion(build.Version),
				).Render(scope.Width)

				details := keyvalue.New(scope.Theme, keyvalue.WithPairs(
					keyvalue.Item("Version", build.Version),
					keyvalue.Item("Commit", build.Commit),
					keyvalue.Item("Built", build.Date),
				)).Render(scope.Width)

				return layout.Rows(1, banner, details)
			})
		},
	}
}
