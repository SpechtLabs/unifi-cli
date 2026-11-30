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

	// MaxAttempts is how often a request is tried in total.
	MaxAttempts = 4

	// DefaultRetryBackoff is the wait before the first retry when the server
	// names none; it doubles with every further attempt (500 ms, 1 s, 2 s)
	// and is spread by RetryJitter.
	DefaultRetryBackoff = 500 * time.Millisecond

	// MaxRetryBackoff caps the wait the client picks on its own.
	MaxRetryBackoff = 5 * time.Second

	// MaxRetryAfter is the longest wait a server may ask for through
	// Retry-After. A longer one is not waited out: the request fails right
	// away and the error says how long the server wants.
	MaxRetryAfter = 30 * time.Second

	// RetryJitter spreads the client's own backoff by up to this share in
	// either direction, so parallel requests do not retry in lockstep.
	RetryJitter = 0.2

	// DefaultMaxResponseBytes is the largest response body a client reads.
	DefaultMaxResponseBytes int64 = maxResponseBytes

	// DefaultMaxConcurrency is how many requests a client has in flight at
	// most. A rate limited client halves it, down to one.
	DefaultMaxConcurrency = 6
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
	cacheTTL           time.Duration
	maxConcurrency     int
	maxResponseBytes   int64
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

// WithCacheTTL makes the client reuse the response of an identical read for
// the given time, and share one request between identical reads issued at
// the same moment. Any successful write through the client forgets all
// responses. Zero, the default, disables both.
func WithCacheTTL(ttl time.Duration) Option {
	return func(options *options) { options.cacheTTL = ttl }
}

// WithMaxResponseBytes sets the largest response body the client reads; a
// larger one is an error. The default is DefaultMaxResponseBytes.
func WithMaxResponseBytes(limit int64) Option {
	return func(options *options) { options.maxResponseBytes = limit }
}

// WithMaxConcurrency bounds the requests the client has in flight.
func WithMaxConcurrency(limit int) Option {
	return func(options *options) { options.maxConcurrency = limit }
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

	if resolved.maxResponseBytes <= 0 {
		resolved.maxResponseBytes = DefaultMaxResponseBytes
	}

	if resolved.maxConcurrency <= 0 {
		resolved.maxConcurrency = DefaultMaxConcurrency
	}

	return resolved
}
