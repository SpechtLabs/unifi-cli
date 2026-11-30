package commands

import "github.com/spechtlabs/unifi-cli/internal/app"

// deps holds what the root command hands to its subcommands.
type deps struct {
	application *app.App
}

// Option configures the root command.
type Option func(*deps)

// WithApp injects the wired application. Tests pass one built on fakes.
func WithApp(application *app.App) Option {
	return func(deps *deps) { deps.application = application }
}

// resolveDeps applies the options over the production defaults.
func resolveDeps(options []Option) *deps {
	resolved := &deps{}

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
