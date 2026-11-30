package cloud

import (
	"io"
	"log/slog"
	"time"
)

// options holds the settings of a Server.
type options struct {
	apiKey string
	clock  func() time.Time
	logger *slog.Logger

	maxKeys int

	credentials    Credentials
	signInDisabled bool
}

// Credentials is what the fake UI account signs in with.
type Credentials struct {
	// Username is the e-mail address of the account.
	Username string

	// Password is the account's password.
	Password string

	// OneTimeCode is the one-time code the account accepts as its second
	// factor.
	OneTimeCode string
}

// Option configures a Server.
type Option func(*options)

// WithAPIKey replaces the API key the server accepts and hands out.
func WithAPIKey(apiKey string) Option {
	return func(options *options) { options.apiKey = apiKey }
}

// WithClock supplies the clock the ISP metrics and timestamps derive from,
// so tests and goldens stay deterministic.
func WithClock(clock func() time.Time) Option {
	return func(options *options) { options.clock = clock }
}

// WithLogger supplies a log for the requests the server handles.
func WithLogger(logger *slog.Logger) Option {
	return func(options *options) { options.logger = logger }
}

// WithMaxAPIKeys replaces how many API keys the demo account can hold
// before creating another one answers "forbidden". The default is
// DefaultMaxAPIKeys.
func WithMaxAPIKeys(maxKeys int) Option {
	return func(options *options) { options.maxKeys = maxKeys }
}

// WithDemoCredentials replaces the credentials of the demo account. Empty
// values keep DemoUsername, DemoPassword and DemoOneTimeCode, which are
// public: anyone who can reach a server that accepts them can sign in and
// create API keys.
func WithDemoCredentials(username, password, oneTimeCode string) Option {
	return func(options *options) {
		options.credentials = Credentials{Username: username, Password: password, OneTimeCode: oneTimeCode}
	}
}

// WithSignInDisabled makes the server refuse every sign-in. Use it for a
// server that is reachable from other machines and has only the public demo
// credentials; API keys keep working.
func WithSignInDisabled() Option {
	return func(options *options) { options.signInDisabled = true }
}

// resolveOptions applies the option functions and fills defaults.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	if resolved.apiKey == "" {
		resolved.apiKey = DefaultAPIKey
	}

	if resolved.clock == nil {
		resolved.clock = time.Now
	}

	if resolved.credentials.Username == "" {
		resolved.credentials.Username = DemoUsername
	}

	if resolved.credentials.Password == "" {
		resolved.credentials.Password = DemoPassword
	}

	if resolved.credentials.OneTimeCode == "" {
		resolved.credentials.OneTimeCode = DemoOneTimeCode
	}

	if resolved.maxKeys <= 0 {
		resolved.maxKeys = DefaultMaxAPIKeys
	}

	if resolved.logger == nil {
		resolved.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	return resolved
}
