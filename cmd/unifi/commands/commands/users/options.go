// Package users implements the `unifi users` subject: the administrators
// who may sign in to the controller. The controller API this CLI speaks only
// reads them, so the subject has no create, set or delete.
//
//	command.go   the structural subject command
//	options.go   the collaborators shared by every verb
//	get.go       `unifi users get [user]`
//	describe.go  `unifi users describe <user>`
package users

import "github.com/spechtlabs/unifi-cli/internal/app"

// options holds the collaborators shared by every verb.
type options struct {
	application *app.App
}

// Option configures the users subject.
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
