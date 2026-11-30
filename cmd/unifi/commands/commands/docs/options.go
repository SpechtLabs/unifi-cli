// Package docs implements the hidden `unifi docs` subject, which generates
// the Markdown CLI reference of the documentation website from the command
// tree itself, so the reference can never drift from the binary.
//
//	command.go   the structural subject command
//	options.go   the collaborators shared by every verb
//	generate.go  `unifi docs generate --dir <dir>`
//	pages.go     which pages exist and what goes on them
//	markdown.go  turning help text into lint-clean Markdown
package docs

import "github.com/spechtlabs/unifi-cli/internal/app"

// options holds the collaborators shared by every verb.
type options struct {
	application *app.App
}

// Option configures the docs subject.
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
