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

	if resolved.maxKeys <= 0 {
		resolved.maxKeys = DefaultMaxAPIKeys
	}

	if resolved.logger == nil {
		resolved.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	return resolved
}
