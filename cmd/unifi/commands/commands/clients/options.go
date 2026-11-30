// Package clients implements the `unifi clients` subject: listing, inspecting
// and managing the devices connected to the network.
//
//	command.go   the structural subject command
//	options.go   the collaborators shared by every verb
//	get.go       `unifi clients get [client]`
//	describe.go  `unifi clients describe <client>`
//	actions.go   `unifi clients block|unblock|reconnect|forget <client>`
package clients

import "github.com/spechtlabs/unifi-cli/internal/app"

// options holds the collaborators shared by every verb.
type options struct {
	application *app.App
}

// Option configures the clients subject.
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
