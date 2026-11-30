package config

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
)

// locations is where unifi-cli keeps its files.
type locations struct {
	// ConfigFile is the configuration file.
	ConfigFile string `json:"configFile" yaml:"configFile"`

	// ThemesDir holds the user's theme files.
	ThemesDir string `json:"themesDir" yaml:"themesDir"`

	// LogFile is the application log.
	LogFile string `json:"logFile" yaml:"logFile"`

	// CredentialsFile is the secret store used when no OS keychain is
	// available.
	CredentialsFile string `json:"credentialsFile" yaml:"credentialsFile"`
}

// newPathCommand returns `unifi config path`.
func newPathCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:     "path",
		Aliases: []string{"paths"},
		Short:   "Show where unifi-cli keeps its files",
		Long: "Show where unifi-cli keeps its files: the configuration file, the themes\n" +
			"directory, the log file and the credentials file that is used when the\n" +
			"machine has no OS keychain.\n\n" +
			"Relocate the configuration with the UNIFI_CONFIG or XDG_CONFIG_HOME\n" +
			"environment variables, and the log with XDG_STATE_HOME.",
		Example: "  unifi config path\n" +
			"  tail -f \"$(unifi config path --output json | jq -r .logFile)\"",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scope, scopeErr := support.Begin(cmd, opts.application)
			if scopeErr != nil {
				return scopeErr
			}

			paths := opts.application.Paths()
			found := locations{
				ConfigFile:      opts.configFile,
				ThemesDir:       paths.ThemesDir,
				LogFile:         paths.LogFile,
				CredentialsFile: paths.CredentialsFile,
			}

			return scope.Emit(found, func() string {
				return keyvalue.New(scope.Theme, keyvalue.WithPairs(
					keyvalue.Item("Config file", found.ConfigFile),
					keyvalue.Item("Themes", found.ThemesDir),
					keyvalue.Item("Log file", found.LogFile),
					keyvalue.Item("Credentials file", found.CredentialsFile),
				)).Render(scope.Width)
			})
		},
	}
}
