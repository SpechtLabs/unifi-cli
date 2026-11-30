package logout

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// config holds the command's collaborators.
type config struct {
	application *app.App
	prompter    support.Prompter
}

// Option configures the logout command.
type Option func(*config)

// WithApp injects the wired application.
func WithApp(application *app.App) Option {
	return func(config *config) { config.application = application }
}

// WithPrompter injects how questions are asked. Without it the command asks
// on the terminal when one is attached and relies on its flags otherwise.
func WithPrompter(prompter support.Prompter) Option {
	return func(config *config) { config.prompter = prompter }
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
