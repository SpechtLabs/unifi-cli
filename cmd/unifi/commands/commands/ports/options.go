// Package ports implements the `unifi ports` subject: seeing and changing
// the ports of switches and gateways, always by device name and port name or
// number, never by MAC address.
//
//	command.go   the structural subject command
//	options.go   the collaborators shared by every verb
//	get.go       `unifi ports get [device] [port]`
//	set.go       `unifi ports set|rename <device> <port>`
//	poe.go       `unifi ports poe|cycle <device> <ports>`
//	toggle.go    `unifi ports enable|disable <device> <ports>`
//	change.go    resolving targets and applying patches, shared by the verbs
package ports

import "github.com/spechtlabs/unifi-cli/internal/app"

// options holds the collaborators shared by every verb.
type options struct {
	application *app.App
}

// Option configures the ports subject.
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
