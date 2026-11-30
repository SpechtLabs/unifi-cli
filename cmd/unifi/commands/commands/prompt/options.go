// Package prompt implements the `unifi prompt` subject: the shell prompt
// segment for the current context and the snippets that wire it into a
// prompt.
//
// It is the one deliberate exception to the rule that a subject command is
// purely structural: bare `unifi prompt` behaves as `unifi prompt show`,
// because that is the command a shell runs on every prompt and its name has
// to stay short. The parent therefore carries a RunE and the flags of `show`.
//
// The segment is rendered from the configuration file alone. It never touches
// the network, the keychain or the theme, so a prompt stays fast.
//
//	command.go  the subject command, which also runs `show`
//	options.go  the collaborators shared by every verb
//	show.go     `unifi prompt [show]`
//	init.go     `unifi prompt init <target>`
package prompt

import "github.com/spechtlabs/unifi-cli/internal/app"

// options holds the collaborators shared by every verb.
type options struct {
	application *app.App
}

// Option configures the prompt subject.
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
