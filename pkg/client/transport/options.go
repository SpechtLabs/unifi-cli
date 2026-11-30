package transport

import (
	"log/slog"
	"net/http"
	"time"
)

const (
	// DefaultTimeout bounds one request including its retries' individual
	// attempts.
	DefaultTimeout = 30 * time.Second

	// DefaultUserAgent is sent when no user agent is configured.
	DefaultUserAgent = "unifi-cli/dev"

	// MaxAttempts is how often an idempotent request is tried in total.
	MaxAttempts = 3

	// DefaultRetryBackoff is the wait before the first retry; it doubles with
	// every further attempt up to MaxRetryBackoff.
	DefaultRetryBackoff = 250 * time.Millisecond

	// MaxRetryBackoff caps the wait between two attempts, including waits
	// requested by the server through Retry-After.
	MaxRetryBackoff = 5 * time.Second
)

// Option configures a Client.
type Option func(*options)

type options struct {
	apiKey             string
	headers            map[string]string
	cookie             string
	httpClient         *http.Client
	insecureSkipVerify bool
	caFile             string
	logger             *slog.Logger
	userAgent          string
	timeout            time.Duration
	retryBackoff       time.Duration
	clock              func() time.Time
}

// WithAPIKey sets the API key sent as X-API-KEY on every request.
func WithAPIKey(apiKey string) Option {
	return func(options *options) { options.apiKey = apiKey }
}

// WithHeaders sets static headers added to every request.
func WithHeaders(headers map[string]string) Option {
	return func(options *options) { options.headers = headers }
}

// WithCookie sets the Cookie header sent on every request.
func WithCookie(cookie string) Option {
	return func(options *options) { options.cookie = cookie }
}

// WithHTTPClient injects the HTTP client. When set, the TLS options are
// ignored because the injected client owns its transport.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(options *options) { options.httpClient = httpClient }
}

// WithInsecureSkipVerify disables TLS certificate verification, for
// controllers with a self-signed certificate.
func WithInsecureSkipVerify(skip bool) Option {
	return func(options *options) { options.insecureSkipVerify = skip }
}

// WithCAFile trusts the PEM certificates in the given file in addition to the
// system roots.
func WithCAFile(path string) Option {
	return func(options *options) { options.caFile = path }
}

// WithLogger sets the logger requests, retries and failures are reported to.
func WithLogger(logger *slog.Logger) Option {
	return func(options *options) { options.logger = logger }
}

// WithUserAgent sets the User-Agent header, for example "unifi-cli/1.2.3".
func WithUserAgent(userAgent string) Option {
	return func(options *options) { options.userAgent = userAgent }
}

// WithTimeout bounds every single HTTP attempt.
func WithTimeout(timeout time.Duration) Option {
	return func(options *options) { options.timeout = timeout }
}

// WithRetryBackoff sets the wait before the first retry.
func WithRetryBackoff(backoff time.Duration) Option {
	return func(options *options) { options.retryBackoff = backoff }
}

// WithClock sets the clock used to time requests and to interpret
// Retry-After dates.
func WithClock(clock func() time.Time) Option {
	return func(options *options) { options.clock = clock }
}

// resolve applies the options and fills production defaults.
func resolve(setters []Option) options {
	resolved := options{}
	for _, setter := range setters {
		if setter != nil {
			setter(&resolved)
		}
	}

	if resolved.logger == nil {
		resolved.logger = slog.New(slog.DiscardHandler)
	}

	if resolved.userAgent == "" {
		resolved.userAgent = DefaultUserAgent
	}

	if resolved.timeout <= 0 {
		resolved.timeout = DefaultTimeout
	}

	if resolved.retryBackoff <= 0 {
		resolved.retryBackoff = DefaultRetryBackoff
	}

	if resolved.clock == nil {
		resolved.clock = time.Now
	}

	return resolved
}
