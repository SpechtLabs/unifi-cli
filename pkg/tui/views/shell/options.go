package shell

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// options holds the collaborators of a Model.
type options struct {
	banner     string
	newContext func() (context.Context, context.CancelFunc)
	print      func(text string) tea.Cmd
	report     func(err error)
}

// Option configures a Model.
type Option func(*options)

// WithBanner sets the text printed once when the shell starts.
func WithBanner(banner string) Option {
	return func(options *options) { options.banner = banner }
}

// WithContextFactory sets how the model derives the context of each
// command. Canceling the returned context interrupts the command.
func WithContextFactory(newContext func() (context.Context, context.CancelFunc)) Option {
	return func(options *options) { options.newContext = newContext }
}

// WithPrinter sets how the model prints lines above the prompt. The default
// is tea.Println, which keeps them in the terminal's scrollback.
func WithPrinter(print func(text string) tea.Cmd) Option {
	return func(options *options) { options.print = print }
}

// WithErrorReporter sets where the model reports problems that must not
// disturb the prompt, such as a failed background refresh.
func WithErrorReporter(report func(err error)) Option {
	return func(options *options) { options.report = report }
}

// resolveOptions applies the options over the defaults.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, option := range optionFunctions {
		if option != nil {
			option(&resolved)
		}
	}

	if resolved.newContext == nil {
		resolved.newContext = func() (context.Context, context.CancelFunc) {
			return context.WithCancel(context.Background())
		}
	}

	if resolved.print == nil {
		resolved.print = func(text string) tea.Cmd { return tea.Println(text) }
	}

	if resolved.report == nil {
		resolved.report = func(error) {}
	}

	return resolved
}
