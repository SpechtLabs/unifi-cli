package login

import (
	"os"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// config holds the command's collaborators.
type config struct {
	application *app.App
	prompter    support.Prompter
	open        support.Opener
	hostname    func() (string, error)

	// certificateDir is where pinned certificates are kept; empty means
	// "certs" in the configuration directory.
	certificateDir string
}

// Option configures the login command.
type Option func(*config)

// WithApp injects the wired application.
func WithApp(application *app.App) Option {
	return func(config *config) { config.application = application }
}

// WithPrompter injects how questions are asked. Without it the command asks
// on the terminal when one is attached and relies on its flags otherwise.
func WithPrompter(prompter support.Prompter) Option {
	return func(config *config) { config.prompter = prompter }
}

// WithOpener injects how the API keys page is opened in the browser.
func WithOpener(open support.Opener) Option {
	return func(config *config) { config.open = open }
}

// WithHostname injects how the machine's host name is looked up. It labels
// the API key the experimental sign-in creates.
func WithHostname(hostname func() (string, error)) Option {
	return func(config *config) { config.hostname = hostname }
}

// WithCertificateDir overrides where pinned certificates are kept.
func WithCertificateDir(directory string) Option {
	return func(config *config) { config.certificateDir = directory }
}

// newConfig applies the options over the production defaults.
func newConfig(options ...Option) *config {
	resolved := &config{}

	for _, option := range options {
		if option != nil {
			option(resolved)
		}
	}

	if resolved.application == nil {
		resolved.application = app.New()
	}

	if resolved.open == nil {
		resolved.open = support.OpenBrowser
	}

	if resolved.hostname == nil {
		resolved.hostname = os.Hostname
	}

	if resolved.certificateDir == "" {
		resolved.certificateDir = support.PinDirectory(resolved.application)
	}

	return resolved
}
