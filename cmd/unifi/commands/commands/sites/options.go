// Package sites implements the `unifi sites` subject: listing the sites of
// the selected context's controller and choosing the default one.
//
//	command.go  the structural subject command
//	options.go  the collaborators shared by every verb
//	get.go      `unifi sites get [site]`
//	use.go      `unifi sites use <site>`
package sites

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// options holds the collaborators shared by every verb.
type options struct {
	application *app.App
	prompter    support.Prompter
}

// Option configures the sites subject.
type Option func(*options)

// WithApp injects the wired application.
func WithApp(application *app.App) Option {
	return func(options *options) { options.application = application }
}

// WithPrompter injects how questions are asked. Without it the verbs ask on
// the terminal when one is attached and rely on their arguments otherwise.
func WithPrompter(prompter support.Prompter) Option {
	return func(options *options) { options.prompter = prompter }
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
