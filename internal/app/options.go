package app

import (
	"context"
	"log/slog"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/spechtlabs/unifi-cli/pkg/cache"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	"github.com/spechtlabs/unifi-cli/pkg/client/sso"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// ClientFactory builds a controller client for a connection.
type ClientFactory func(connection Connection) unifi.Client

// SiteManagerFactory builds a Site Manager client for an API key.
type SiteManagerFactory func(apiKey string, cloud Cloud) sitemanager.Client

// SSOFactory builds a UI account sign-in client.
type SSOFactory func(cloud Cloud) sso.Client

// options holds the application's collaborators.
type options struct {
	build Build
	paths config.Paths

	lookupEnv func(string) (string, bool)
	environ   []string
	home      string

	logger        *slog.Logger
	clock         func() time.Time
	registry      resource.Registry
	configStore   config.Store
	credentials   credential.Store
	cache         cache.Store
	queryTerminal func() (dark, answered bool)

	newTraceExporter TraceExporterFactory
	themes           themesFS
	darkBackground   func() bool
	newClient        ClientFactory
	newSiteManager   SiteManagerFactory
	newSSO           SSOFactory

	pathsSet    bool
	registrySet bool
}

// Option configures an App.
type Option func(*options)

// WithBuild supplies the binary's build information.
func WithBuild(build Build) Option {
	return func(options *options) { options.build = build }
}

// WithEnvironment injects the environment lookup, for tests.
func WithEnvironment(lookupEnv func(string) (string, bool)) Option {
	return func(options *options) { options.lookupEnv = lookupEnv }
}

// WithEnviron supplies the environment as "KEY=value" pairs, used to detect
// the terminal's color support.
func WithEnviron(environ []string) Option {
	return func(options *options) { options.environ = environ }
}

// WithHome overrides the user's home directory, for tests.
func WithHome(home string) Option {
	return func(options *options) { options.home = home }
}

// WithPaths overrides where the application keeps its files.
func WithPaths(paths config.Paths) Option {
	return func(options *options) { options.paths, options.pathsSet = paths, true }
}

// WithLogger injects the application log.
func WithLogger(logger *slog.Logger) Option {
	return func(options *options) { options.logger = logger }
}

// WithClock injects the clock, so tests render stable times.
func WithClock(clock func() time.Time) Option {
	return func(options *options) { options.clock = clock }
}

// WithRegistry overrides the catalog of configuration kinds.
func WithRegistry(registry resource.Registry) Option {
	return func(options *options) { options.registry, options.registrySet = registry, true }
}

// WithConfigStore injects the configuration store.
func WithConfigStore(store config.Store) Option {
	return func(options *options) { options.configStore = store }
}

// WithCredentials injects the secret store.
func WithCredentials(store credential.Store) Option {
	return func(options *options) { options.credentials = store }
}

// WithCache injects the cache. Without it the application caches in the
// state directory, or not at all when the paths name no cache directory.
func WithCache(store cache.Store) Option {
	return func(options *options) { options.cache = store }
}

// WithTerminalQuery injects how the terminal is asked for its background
// color, for tests. It reports whether the background is dark and whether
// the terminal answered.
func WithTerminalQuery(query func() (dark, answered bool)) Option {
	return func(options *options) { options.queryTerminal = query }
}

// TraceExporterFactory builds the exporter traces are sent to endpoint with.
type TraceExporterFactory func(ctx context.Context, endpoint string) (sdktrace.SpanExporter, error)

// WithTraceExporter injects how the trace exporter is built, for tests.
func WithTraceExporter(factory TraceExporterFactory) Option {
	return func(options *options) { options.newTraceExporter = factory }
}

// WithThemes injects the file system holding the user's theme files.
func WithThemes(themes themesFS) Option {
	return func(options *options) { options.themes = themes }
}

// WithDarkBackground injects the terminal background detection. An injected
// detection is the whole answer: neither the environment nor the cache nor
// the terminal is consulted.
func WithDarkBackground(detect func() bool) Option {
	return func(options *options) { options.darkBackground = detect }
}

// WithClientFactory injects how controller clients are built.
func WithClientFactory(factory ClientFactory) Option {
	return func(options *options) { options.newClient = factory }
}

// WithSiteManagerFactory injects how Site Manager clients are built.
func WithSiteManagerFactory(factory SiteManagerFactory) Option {
	return func(options *options) { options.newSiteManager = factory }
}

// WithSSOFactory injects how UI account sign-in clients are built.
func WithSSOFactory(factory SSOFactory) Option {
	return func(options *options) { options.newSSO = factory }
}
