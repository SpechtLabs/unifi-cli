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

	// CacheDir holds cached answers of controllers. It is empty when the
	// cache is switched off.
	CacheDir string `json:"cacheDir" yaml:"cacheDir"`
}

// newPathCommand returns `unifi config path`.
func newPathCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:     "path",
		Aliases: []string{"paths"},
		Short:   "Show where unifi-cli keeps its files",
		Long: "Show where unifi-cli keeps its files: the configuration file, the themes\n" +
			"directory, the log file, the credentials file that is used when the\n" +
			"machine has no OS keychain, and the cache.\n\n" +
			"Relocate the configuration with the UNIFI_CONFIG or XDG_CONFIG_HOME\n" +
			"environment variables, and the log and the cache with XDG_STATE_HOME.\n\n" +
			"The cache holds answers that are slow to fetch and rarely change, such as\n" +
			"a controller's sites and the candidates of shell completions, for minutes\n" +
			"at most; it never holds an API key or another secret. Nothing in it is\n" +
			"needed: delete the directory to clear it. `--no-cache` on any command, or\n" +
			"UNIFI_NO_CACHE=1 in the environment, bypasses it.",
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
				CacheDir:        opts.application.Cache().Location(),
			}

			return scope.Emit(found, func() string {
				return keyvalue.New(scope.Theme, keyvalue.WithPairs(
					keyvalue.Item("Config file", found.ConfigFile),
					keyvalue.Item("Themes", found.ThemesDir),
					keyvalue.Item("Log file", found.LogFile),
					keyvalue.Item("Credentials file", found.CredentialsFile),
					keyvalue.Item("Cache", cacheLocation(found.CacheDir)),
				)).Render(scope.Width)
			})
		},
	}
}

// cacheLocation names the cache directory, or says that there is none.
func cacheLocation(directory string) string {
	if directory == "" {
		return "off"
	}

	return directory
}
