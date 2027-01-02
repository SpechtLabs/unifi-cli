package buckle

import (
	"log/slog"

	sdk "github.com/SierraSoftworks/buckle/sdk/go"
	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/internal/app"
	plugin "github.com/spechtlabs/unifi-cli/pkg/buckle"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
)

// serveConfig holds the flags of `unifi buckle serve`.
type serveConfig struct {
	debug bool
}

// newServeCommand returns `unifi buckle serve`.
func newServeCommand(opts *options) *cobra.Command {
	cfg := &serveConfig{}

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Connect to a Buckle server and manage the UniFi sites it assigns",
		Long: "serve connects to the Buckle server in BUCKLE_SERVER and offers it the `unifi` driver,\n" +
			"until it is stopped. The server assigns the targets: each is one site of one\n" +
			"controller, with the address and API key in its spec, so serve reads no context\n" +
			"and no stored credentials of unifi-cli.\n\n" +
			"It identifies itself with the token in BUCKLE_IDENTITY_FILE, a Nomad workload\n" +
			"identity or a Kubernetes service account token, or enrolls once with the token in\n" +
			"BUCKLE_TOKEN. BUCKLE_NAME, BUCKLE_STATE_DIR, BUCKLE_CA_FILE and the other variables\n" +
			"of the Buckle SDK apply. It logs to standard error.",
		Args:    cobra.NoArgs,
		Example: "  BUCKLE_SERVER=https://buckle.home:7700 BUCKLE_TOKEN=... unifi buckle serve",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runServe(cmd, opts, cfg)
		},
	}

	cmd.Flags().BoolVar(&cfg.debug, "debug", false, "log in more detail")

	return cmd
}

// runServe serves the plugin until the command's context ends.
func runServe(cmd *cobra.Command, opts *options, cfg *serveConfig) error {
	level := slog.LevelInfo
	if cfg.debug {
		level = slog.LevelDebug
	}

	logger := slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), &slog.HandlerOptions{Level: level}))
	application := opts.application

	driver := plugin.New(
		plugin.WithVersion(application.Build().Version),
		plugin.WithLogger(logger),
		plugin.WithRegistry(application.Registry()),
		plugin.WithConnector(func(connection plugin.Connection) (unifi.Client, humane.Error) {
			baseURL, urlErr := app.NetworkURL(connection.Address)
			if urlErr != nil {
				return nil, urlErr
			}

			return application.Client(app.Connection{
				BaseURL:               baseURL,
				APIKey:                connection.APIKey,
				InsecureSkipTLSVerify: connection.InsecureSkipTLSVerify,
				CAFile:                connection.CAFile,
			}), nil
		}),
	)

	config := sdk.FromEnv()
	config.Log = logger

	if config.Server == "" {
		return humane.New("No Buckle server is set.",
			"Set BUCKLE_SERVER to its address, such as `https://buckle.home:7700`.")
	}

	if serveErr := sdk.Serve(cmd.Context(), driver.Plugin(), config); serveErr != nil {
		return humane.Wrap(serveErr, "The plugin stopped serving the Buckle server.",
			"Check BUCKLE_SERVER and the identity or token the plugin signs in with.",
			"`GET /api/v1/plugins` on the server lists plugins that wait to be let in.")
	}

	return nil
}
