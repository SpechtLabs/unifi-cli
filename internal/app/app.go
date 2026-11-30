// Package app is unifi-cli's instruction manual: it wires the building
// blocks from pkg/ into the running application. It defines no behavior of
// its own beyond choosing which block talks to which.
//
// An App is built once per process by the root command and handed to every
// subcommand. It loads the configuration, resolves contexts into connected
// sessions, and resolves the theme.
//
//	app.go       the App and its lazily loaded parts
//	options.go   the functional options and their production defaults
//	session.go   turning a context into a connected client and a site
//	theme.go     resolving the theme and color scheme
//	cache.go     what is cached about controllers, and for how long
//	lazylog.go   opening the application log on the first record
//	defaults.go  the production implementations plugged in by default
package app

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.opentelemetry.io/otel/trace"

	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Build identifies the running binary.
type Build struct {
	// Version is the release version, "dev" for local builds.
	Version string `json:"version" yaml:"version"`

	// Commit is the git commit the binary was built from.
	Commit string `json:"commit" yaml:"commit"`

	// Date is when the binary was built.
	Date string `json:"date" yaml:"date"`
}

// App is the wired application.
type App struct {
	options options

	mu         sync.Mutex
	file       config.File
	fileLoaded bool
	closers    []func(context.Context)

	// secrets memoizes the secrets read from the credential store, so that
	// a command asks the OS keychain at most once per account.
	secrets map[string]credential.Secret

	// cacheDisabled is set by --no-cache.
	cacheDisabled bool

	// scheme memoizes the detected color scheme of the terminal.
	scheme         theme.Scheme
	schemeDetected bool

	// logLevel is the level of the application log when the app opened the
	// log itself; logLevelFixed tells that the environment set it.
	logLevel      *slog.LevelVar
	logLevelFixed bool
	tracing       trace.TracerProvider
	tracingOnce   sync.Once
}

// New wires an application. Every collaborator has a production default, so
// New() alone yields the real application; tests inject fakes through
// options.
func New(optionFunctions ...Option) *App {
	application := &App{options: resolveOptions(optionFunctions)}
	application.start()

	return application
}

// Build returns the binary's build information.
func (app *App) Build() Build {
	return app.options.build
}

// Paths tells where the application keeps its files.
func (app *App) Paths() config.Paths {
	return app.options.paths
}

// Logger returns the application log.
func (app *App) Logger() *slog.Logger {
	return app.options.logger
}

// Now returns the current time from the application's clock.
func (app *App) Now() time.Time {
	return app.options.clock()
}

// Registry returns the catalog of configuration kinds.
func (app *App) Registry() resource.Registry {
	return app.options.registry
}

// Credentials returns the secret store.
func (app *App) Credentials() credential.Store {
	return app.options.credentials
}

// ConfigLocation names where the configuration is stored.
func (app *App) ConfigLocation() string {
	return app.options.configStore.Location()
}

// Config returns the configuration, loading it on first use.
func (app *App) Config(ctx context.Context) (config.File, humane.Error) {
	file, loadErr := app.loadConfig(ctx)
	if loadErr != nil {
		return config.File{}, loadErr
	}

	// Tracing is set up by whoever loads the configuration first, with the
	// context of that caller; later calls find it done.
	app.startTracing(ctx, file.Preferences.Telemetry.OTLPEndpoint)

	return file, nil
}

// loadConfig returns the configuration, reading it once.
func (app *App) loadConfig(ctx context.Context) (config.File, humane.Error) {
	app.mu.Lock()
	defer app.mu.Unlock()

	if app.fileLoaded {
		return app.file, nil
	}

	file, loadErr := app.options.configStore.Load(ctx)
	if loadErr != nil {
		return config.File{}, loadErr
	}

	app.file, app.fileLoaded = file, true
	app.applyLogLevel(file.Preferences.Log.Level)

	return file, nil
}

// SaveConfig stores the configuration and makes it the loaded one.
func (app *App) SaveConfig(ctx context.Context, file config.File) humane.Error {
	if saveErr := app.options.configStore.Save(ctx, file); saveErr != nil {
		return saveErr
	}

	app.mu.Lock()
	app.file, app.fileLoaded = file, true
	app.secrets = nil
	app.applyLogLevel(file.Preferences.Log.Level)
	app.mu.Unlock()

	// A changed configuration may point at other controllers, accounts or
	// sites: what was cached about them is dropped rather than reasoned
	// about.
	app.InvalidateCache(ctx)

	return nil
}

// Preferences returns the user's preferences, or the defaults when the
// configuration cannot be loaded: presentation must never fail a command.
func (app *App) Preferences(ctx context.Context) config.Preferences {
	file, loadErr := app.Config(ctx)
	if loadErr != nil {
		return config.Default().Preferences
	}

	return file.Preferences
}

// onClose registers a function to run when the application shuts down.
func (app *App) onClose(closer func(context.Context)) {
	app.mu.Lock()
	defer app.mu.Unlock()

	app.closers = append(app.closers, closer)
}

// Close releases what the application opened: it flushes traces and closes
// the log. It is safe to call more than once.
func (app *App) Close(ctx context.Context) {
	app.mu.Lock()
	closers := app.closers
	app.closers = nil
	app.mu.Unlock()

	for _, closer := range slices.Backward(closers) {
		closer(ctx)
	}
}

// LookupEnv looks up an environment variable through the application's
// injected environment.
func (app *App) LookupEnv(key string) (string, bool) {
	return app.options.lookupEnv(key)
}

// Environ returns the environment as "KEY=value" pairs, for libraries that
// detect terminal capabilities from it.
func (app *App) Environ() []string {
	return app.options.environ
}
