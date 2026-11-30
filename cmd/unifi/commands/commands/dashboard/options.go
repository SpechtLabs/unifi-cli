package dashboard

import "github.com/spechtlabs/unifi-cli/internal/app"

// config holds the command's collaborators and its flags.
type config struct {
	application *app.App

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
