// Package theme implements the `unifi theme` subject: listing, selecting,
// previewing and scaffolding themes.
//
//	command.go   the structural subject command
//	options.go   the collaborators shared by every verb
//	get.go       `unifi theme get [theme]`
//	use.go       `unifi theme use <theme>`
//	preview.go   `unifi theme preview [theme]`
//	new.go       `unifi theme create <name>`
//	edit.go      `unifi theme edit <theme>` and `unifi theme delete <theme>`
//	scaffold.go  the commented theme file `new` writes
//	path.go      `unifi theme path`
package theme

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// options holds the collaborators shared by every verb.
type options struct {
	application *app.App
	themesDir   string
	prompter    support.Prompter
	editor      support.Editor
}

// Option configures the theme subject.
type Option func(*options)

// WithApp injects the wired application.
func WithApp(application *app.App) Option {
	return func(options *options) { options.application = application }
}

// WithThemesDir overrides the directory `new` writes theme files to, for
// tests.
func WithThemesDir(directory string) Option {
	return func(options *options) { options.themesDir = directory }
}

// WithPrompter injects how questions are asked. Without it the verbs ask on
// the terminal when one is attached and rely on their arguments otherwise.
func WithPrompter(prompter support.Prompter) Option {
	return func(options *options) { options.prompter = prompter }
}

// WithEditor injects how `edit` opens a theme file, for tests.
func WithEditor(editor support.Editor) Option {
	return func(options *options) { options.editor = editor }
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

	if resolved.editor == nil {
		resolved.editor = support.EnvironmentEditor(resolved.application)
	}

	if resolved.themesDir == "" {
		resolved.themesDir = resolved.application.Paths().ThemesDir
	}

	return resolved
}
