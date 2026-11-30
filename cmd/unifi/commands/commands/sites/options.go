// Package sites implements the `unifi sites` subject: listing the sites of
// the selected context's controller and choosing the default one.
//
//	command.go  the structural subject command
//	options.go  the collaborators shared by every verb
//	get.go      `unifi sites get [site]`
//	use.go      `unifi sites use <site>`
package sites

import "github.com/spechtlabs/unifi-cli/internal/app"

// options holds the collaborators shared by every verb.
type options struct {
	application *app.App
}

// Option configures the sites subject.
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
