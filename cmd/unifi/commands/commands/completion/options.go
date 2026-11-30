package completion

import "github.com/spechtlabs/unifi-cli/internal/app"

// config holds the command's collaborators.
type config struct {
	application *app.App
}

// Option configures the completion command.
type Option func(*config)

// WithApp injects the wired application. Generating a completion script needs
// nothing from it, so no application is built when none is injected.
func WithApp(application *app.App) Option {
	return func(config *config) { config.application = application }
}

// newConfig applies the options.
func newConfig(options ...Option) *config {
	resolved := &config{}

	for _, option := range options {
		if option != nil {
			option(resolved)
		}
	}

	return resolved
}
