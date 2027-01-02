// Package buckle implements the `unifi buckle` subject: unifi-cli as a
// plugin of Buckle, the change orchestrator, which rolls out the networks,
// WiFi networks and port profiles of a Buckle repository to UniFi sites.
//
//	command.go   the structural subject command
//	options.go   the collaborators shared by every verb
//	serve.go     `unifi buckle serve`
package buckle

import "github.com/spechtlabs/unifi-cli/internal/app"

// options holds the collaborators shared by every verb.
type options struct {
	application *app.App
}

// Option configures the buckle subject.
type Option func(*options)

// WithApp injects the wired application.
func WithApp(application *app.App) Option {
	return func(options *options) { options.application = application }
}

// resolveOptions applies the options over the production defaults.
func resolveOptions(optionFunctions []Option) *options {
	resolved := &options{}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(resolved)
		}
	}

	if resolved.application == nil {
		resolved.application = app.New()
	}

	return resolved
}
