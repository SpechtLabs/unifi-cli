// Package devices implements the `unifi devices` subject: listing, inspecting
// and operating the gateways, switches and access points of a site.
//
//	command.go   the structural subject command
//	options.go   the collaborators shared by every verb
//	get.go       `unifi devices get [device]`
//	describe.go  `unifi devices describe <device>`
//	actions.go   `unifi devices restart|adopt|forget|locate <device>`
//	configure.go `unifi devices set|edit <device>`
//	upgrade.go   `unifi devices upgrade [device] [--all]`
package devices

import "github.com/spechtlabs/unifi-cli/internal/app"

// options holds the collaborators shared by every verb.
type options struct {
	application *app.App
}

// Option configures the devices subject.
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
