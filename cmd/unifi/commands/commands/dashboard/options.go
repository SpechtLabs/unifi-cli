package dashboard

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// config holds the command's collaborators and its flags.
type config struct {
	application   *app.App
	snapshotCache support.SnapshotCacheProvider

	once        bool
	watch       bool
	refresh     string
	widgets     []string
	listWidgets bool
}

// Option configures the dashboard command.
type Option func(*config)

// WithApp injects the wired application.
func WithApp(application *app.App) Option {
	return func(config *config) { config.application = application }
}

// WithSnapshotCache replaces where the live view keeps the last snapshot of
// a site, which it paints at once on the next start while fresh data
// loads. The default is the application's cache; tests inject their own.
func WithSnapshotCache(provider support.SnapshotCacheProvider) Option {
	return func(config *config) { config.snapshotCache = provider }
}

// newConfig applies the options over the production defaults.
func newConfig(options ...Option) *config {
	resolved := &config{}

	for _, option := range options {
		if option != nil {
			option(resolved)
		}
	}

	if resolved.application == nil {
		resolved.application = app.New()
	}

	return resolved
}
