// Package events implements the `unifi events` subject: reading and
// following the controller's system log, including the audit log of what
// administrators changed.
//
//	command.go  the structural subject command
//	options.go  the collaborators shared by every verb
//	get.go      `unifi events get`
//	follow.go   `unifi events get --follow`
package events

import "github.com/spechtlabs/unifi-cli/internal/app"

// options holds the collaborators shared by every verb.
type options struct {
	application *app.App
}

// Option configures the events subject.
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
