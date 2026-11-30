package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	sitemanagerclient "github.com/spechtlabs/unifi-cli/pkg/client/sitemanager/sitemanager"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager/sitemanagerotel"
	"github.com/spechtlabs/unifi-cli/pkg/client/sso"
	ssoclient "github.com/spechtlabs/unifi-cli/pkg/client/sso/sso"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	unificlient "github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifiotel"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	configfile "github.com/spechtlabs/unifi-cli/pkg/config/file"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/credential/chain"
	credentialenv "github.com/spechtlabs/unifi-cli/pkg/credential/env"
	credentialfile "github.com/spechtlabs/unifi-cli/pkg/credential/file"
	"github.com/spechtlabs/unifi-cli/pkg/credential/keyring"
	"github.com/spechtlabs/unifi-cli/pkg/logging"
	resourcecatalog "github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/background"
)

// EnvLogLevel overrides the configured log level, for one-off debugging.
const EnvLogLevel = "UNIFI_LOG_LEVEL"

// EnvCredentialStore selects where secrets are stored: "auto" (the default)
// tries the OS keychain and falls back to the credentials file, "keyring"
// uses only the keychain, and "file" never touches the keychain, which is
// what headless machines, containers and tests want.
const EnvCredentialStore = "UNIFI_CREDENTIAL_STORE" //nolint:gosec // G101: the name of an environment variable, not a credential

// The values of EnvCredentialStore.
const (
	CredentialStoreAuto    = "auto"
	CredentialStoreKeyring = "keyring"
	CredentialStoreFile    = "file"
)

// traceShutdownTimeout bounds how long exit waits for traces to flush.
const traceShutdownTimeout = 3 * time.Second

// serviceName identifies unifi-cli in traces.
const serviceName = "unifi-cli"

// resolveOptions applies the option functions and fills every collaborator
// that was not injected with its production implementation.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	if resolved.build.Version == "" {
		resolved.build = Build{Version: "dev", Commit: "none", Date: "unknown"}
	}

	if resolved.lookupEnv == nil {
		resolved.lookupEnv = os.LookupEnv
	}

	if resolved.clock == nil {
		resolved.clock = time.Now
	}

	if !resolved.registrySet {
		resolved.registry = resourcecatalog.Builtin()
	}

	if !resolved.pathsSet {
		home := resolved.home
		if home == "" {
			home, _ = os.UserHomeDir()
		}

		resolved.paths = config.ResolvePaths(home, resolved.lookupEnv)
	}

	if resolved.configStore == nil {
		resolved.configStore = configfile.New(resolved.paths.ConfigFile)
	}

	if resolved.themes == nil {
		resolved.themes = os.DirFS(resolved.paths.ThemesDir)
	}

	if resolved.cache == nil {
		resolved.cache = defaultCache(resolved)
	}

	if resolved.newTraceExporter == nil {
		resolved.newTraceExporter = defaultTraceExporter
	}

	if resolved.queryTerminal == nil {
		resolved.queryTerminal = func() (dark, answered bool) { return background.Detect(background.DefaultBudget) }
	}

	return resolved
}

// start opens what the application needs before its first command runs: the
// log and, built on it, the secret store. Collaborators that were injected
// are left alone.
func (app *App) start() {
	if app.options.logger == nil {
		// The level starts at info and follows `preferences.log.level` once
		// the configuration is first loaded, see applyLogLevel. The
		// environment variable wins over the configuration.
		level := &slog.LevelVar{}

		if name, set := app.options.lookupEnv(EnvLogLevel); set {
			if parsed, parseErr := logging.ParseLevel(name); parseErr == nil {
				level.Set(parsed)
				app.logLevelFixed = true
			}
		}

		app.logLevel = level

		// The log file is opened by the first record, not here: see lazyLog.
		lazy := &lazyLog{level: level}
		lazy.open = func() slog.Handler {
			log := logging.New(app.options.paths.LogFile, logging.WithLeveler(level))
			app.onClose(func(context.Context) { _ = log.Close() })

			return log.Logger().Handler()
		}

		app.options.logger = slog.New(&lazyHandler{log: lazy}).With("version", app.options.build.Version)
	}

	if app.options.credentials == nil {
		service := KeyringService(app.options.paths.ConfigFile, app.defaultConfigFile())

		stores := []credential.Store{credentialenv.New(credentialenv.WithLookup(app.options.lookupEnv))}

		backend, _ := app.options.lookupEnv(EnvCredentialStore)
		if backend != CredentialStoreFile {
			stores = append(stores, keyring.New(keyring.WithService(service), keyring.WithLogger(app.options.logger)))
		}

		if backend != CredentialStoreKeyring {
			stores = append(stores, credentialfile.New(app.options.paths.CredentialsFile))
		}

		// A value that names no store is reported where credentials are
		// first needed, so that commands that need none still run.
		app.options.credentials = chain.New(stores,
			chain.WithLogger(app.options.logger),
			chain.WithSetupError(CheckCredentialStore(backend)),
		)
	}

	if app.options.newClient == nil {
		app.options.newClient = app.defaultClient
	}

	if app.options.newSiteManager == nil {
		app.options.newSiteManager = app.defaultSiteManager
	}

	if app.options.newSSO == nil {
		app.options.newSSO = app.defaultSSO
	}
}

// CheckCredentialStore rejects a value of UNIFI_CREDENTIAL_STORE that names
// no store. An unset or empty variable means "auto".
func CheckCredentialStore(backend string) humane.Error {
	switch backend {
	case "", CredentialStoreAuto, CredentialStoreKeyring, CredentialStoreFile:
		return nil
	}

	return humane.New(
		fmt.Sprintf("%s is set to %q, which is not a credential store.", EnvCredentialStore, backend),
		fmt.Sprintf("Use %s, %s or %s.", CredentialStoreAuto, CredentialStoreKeyring, CredentialStoreFile),
		fmt.Sprintf("Or unset %s to use the OS keychain with the credentials file as the fallback.", EnvCredentialStore),
	)
}

// applyLogLevel makes the application log follow the configured level. It
// does nothing when the logger was injected or UNIFI_LOG_LEVEL set the level,
// and it keeps the current level when the configured one is not a level.
func (app *App) applyLogLevel(name string) {
	if app.logLevel == nil || app.logLevelFixed {
		return
	}

	if parsed, parseErr := logging.ParseLevel(name); parseErr == nil {
		app.logLevel.Set(parsed)
	}
}

// defaultConfigFile returns where the configuration file lives when
// UNIFI_CONFIG does not move it.
func (app *App) defaultConfigFile() string {
	home := app.options.home
	if home == "" {
		home, _ = os.UserHomeDir()
	}

	return config.ResolvePaths(home, func(key string) (string, bool) {
		if key == config.EnvConfigFile {
			return "", false
		}

		return app.options.lookupEnv(key)
	}).ConfigFile
}

// KeyringService names the OS keychain service the secrets of an
// installation are kept under. The installation whose configuration file is
// at its default location uses the plain service name. Any other
// configuration file, such as the one of a demo or a test run, gets a
// service of its own, so that it cannot overwrite the secrets of an account
// of the same name in the real installation.
func KeyringService(configFile, defaultConfigFile string) string {
	if configFile == "" || sameFile(configFile, defaultConfigFile) {
		return keyring.DefaultService
	}

	return keyring.DefaultService + ":" + absolute(configFile)
}

// sameFile reports whether two paths name the same location.
func sameFile(left, right string) bool {
	return absolute(left) == absolute(right)
}

// absolute returns the cleaned absolute form of a path, or the cleaned path
// when the working directory is unknown.
func absolute(path string) string {
	resolved, absErr := filepath.Abs(path)
	if absErr != nil {
		return filepath.Clean(path)
	}

	return resolved
}

// userAgent identifies unifi-cli to the APIs it calls.
func (app *App) userAgent() string {
	return serviceName + "/" + app.options.build.Version
}

// defaultClient builds the real controller client, wrapped with tracing.
func (app *App) defaultClient(connection Connection) unifi.Client {
	client := unificlient.New(connection.BaseURL,
		unificlient.WithAPIKey(connection.APIKey),
		unificlient.WithInsecureSkipVerify(connection.InsecureSkipTLSVerify),
		unificlient.WithCAFile(connection.CAFile),
		unificlient.WithLogger(app.options.logger),
		unificlient.WithUserAgent(app.userAgent()),
	)

	return unifiotel.New(client, unifiotel.WithTracerProvider(app.tracerProvider()))
}

// defaultSiteManager builds the real Site Manager client, wrapped with
// tracing.
func (app *App) defaultSiteManager(apiKey string, cloud Cloud) sitemanager.Client {
	clientOptions := []sitemanagerclient.Option{
		sitemanagerclient.WithLogger(app.options.logger),
		sitemanagerclient.WithUserAgent(app.userAgent()),
	}

	if cloud.Address != "" {
		clientOptions = append(clientOptions, sitemanagerclient.WithBaseURL(cloud.Address))
	}

	if httpClient := app.cloudHTTPClient(cloud); httpClient != nil {
		clientOptions = append(clientOptions, sitemanagerclient.WithHTTPClient(httpClient))
	}

	return sitemanagerotel.New(sitemanagerclient.New(apiKey, clientOptions...),
		sitemanagerotel.WithTracerProvider(app.tracerProvider()))
}

// defaultSSO builds the real UI account sign-in client.
func (app *App) defaultSSO(cloud Cloud) sso.Client {
	clientOptions := []ssoclient.Option{
		ssoclient.WithLogger(app.options.logger),
		ssoclient.WithUserAgent(app.userAgent()),
	}

	if cloud.Address != "" {
		clientOptions = append(clientOptions, ssoclient.WithBaseURL(cloud.Address), ssoclient.WithAPIBaseURL(cloud.Address))
	}

	if httpClient := app.cloudHTTPClient(cloud); httpClient != nil {
		clientOptions = append(clientOptions, ssoclient.WithHTTPClient(httpClient))
	}

	return ssoclient.New(clientOptions...)
}

// cloudHTTPClient returns an HTTP client with the TLS settings of a cloud
// that has its own: one that trusts the cloud's certificate authority or
// skips verification. It returns nil for every other cloud, which then uses
// the verifying client of its API client. Only a cloud at an overridden
// address has TLS settings: the production cloud is always verified with the
// system's authorities.
func (app *App) cloudHTTPClient(cloud Cloud) *http.Client {
	if cloud.Address == "" || (!cloud.InsecureSkipTLSVerify && cloud.CAFile == "") {
		return nil
	}

	httpClient, buildErr := transport.HTTPClient(
		transport.WithInsecureSkipVerify(cloud.InsecureSkipTLSVerify),
		transport.WithCAFile(cloud.CAFile),
	)
	if buildErr != nil {
		app.options.logger.Warn("the cloud is reached with the default TLS verification: its HTTP client could not be built",
			"address", cloud.Address, "caFile", cloud.CAFile, "error", buildErr.Error())

		return nil
	}

	return httpClient
}

// tracerProvider returns the tracer provider for API clients: the one
// startTracing set up, or a no-op while none was. It never builds one
// itself, so two clients built at the same moment cannot end up with two
// providers.
func (app *App) tracerProvider() trace.TracerProvider {
	app.mu.Lock()
	defer app.mu.Unlock()

	if app.tracing == nil {
		return noop.NewTracerProvider()
	}

	return app.tracing
}

// startTracing sets up tracing once per process, when the configuration is
// first loaded: an OTLP exporter when the preferences name an endpoint, and
// nothing otherwise. ctx is the context of the caller that loaded the
// configuration; the exporter outlives that call and is flushed when the
// application closes, so it keeps the context's values but not its
// cancellation.
func (app *App) startTracing(ctx context.Context, endpoint string) {
	app.tracingOnce.Do(func() {
		if endpoint == "" {
			return
		}

		provider := app.newTracerProvider(context.WithoutCancel(ctx), endpoint)

		app.mu.Lock()
		defer app.mu.Unlock()

		app.tracing = provider
	})
}

// newTracerProvider builds the tracer provider that exports to an endpoint.
func (app *App) newTracerProvider(ctx context.Context, endpoint string) trace.TracerProvider {
	exporter, exporterErr := app.options.newTraceExporter(ctx, endpoint)
	if exporterErr != nil {
		app.options.logger.Warn("tracing is disabled: the OTLP exporter could not be created", "endpoint", endpoint, "error", exporterErr.Error())

		return noop.NewTracerProvider()
	}

	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewSchemaless(
			semconv.ServiceName(serviceName),
			semconv.ServiceVersion(app.options.build.Version),
		)),
	)

	app.onClose(func(closeCtx context.Context) {
		shutdownCtx, cancel := context.WithTimeout(closeCtx, traceShutdownTimeout)
		defer cancel()

		if shutdownErr := provider.Shutdown(shutdownCtx); shutdownErr != nil {
			app.options.logger.Warn("traces could not be flushed", "error", shutdownErr.Error())
		}
	})

	return provider
}

// defaultTraceExporter exports traces over OTLP/HTTP.
func defaultTraceExporter(ctx context.Context, endpoint string) (sdktrace.SpanExporter, error) {
	return otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(endpoint))
}

// SSO builds a UI account sign-in client.
func (app *App) SSO(cloud Cloud) sso.Client {
	return app.options.newSSO(cloud)
}
