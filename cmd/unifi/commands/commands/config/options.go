// Package config implements the `unifi config` subject: viewing, locating,
// editing and scaffolding the configuration file and its preferences.
//
//	command.go   the structural subject command
//	options.go   the collaborators shared by every verb
//	keys.go      the preference keys `get` and `set` understand
//	view.go      `unifi config view`
//	path.go      `unifi config path`
//	schema.go    `unifi config schema <config|theme>`
//	get.go       `unifi config get [key]`
//	set.go       `unifi config set <key> <value>`
//	edit.go      `unifi config edit`
//	init.go      `unifi config init`
//	starter.go   the commented starter configuration `init` writes
//	parse.go     validating a configuration file's bytes
package config

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/internal/app"
)

// Editor opens the file at path in the user's editor and returns when the
// editor exits. cmd supplies the streams the editor is attached to.
type Editor func(ctx context.Context, cmd *cobra.Command, path string) error

// options holds the collaborators shared by every verb.
type options struct {
	application *app.App
	configFile  string
	editor      Editor
}

// Option configures the config subject.
type Option func(*options)

// WithApp injects the wired application.
func WithApp(application *app.App) Option {
	return func(options *options) { options.application = application }
}

// WithConfigFile overrides the path of the configuration file that `edit`
// and `init` work on, for tests.
func WithConfigFile(path string) Option {
	return func(options *options) { options.configFile = path }
}

// WithEditor injects how `edit` opens the editor, for tests.
func WithEditor(editor Editor) Option {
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

	if resolved.configFile == "" {
		resolved.configFile = resolved.application.Paths().ConfigFile
	}

	if resolved.editor == nil {
		resolved.editor = environmentEditor(resolved.application)
	}

	return resolved
}
