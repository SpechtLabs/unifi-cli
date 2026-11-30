package unifi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

const (
	// DefaultPageSize is the page size requested from the official API's
	// list endpoints, the largest the API accepts.
	DefaultPageSize = 200

	// DefaultEventLimit is how many events are returned when a query sets
	// no limit.
	DefaultEventLimit = 100
)

// Option configures a Client.
type Option func(*options)

type options struct {
	apiKey             string
	httpClient         *http.Client
	logger             *slog.Logger
	insecureSkipVerify bool
	caFile             string
	userAgent          string
	timeout            time.Duration
	retryBackoff       time.Duration
	headers            map[string]string
	clock              func() time.Time
	pageSize           int
}

// WithAPIKey sets the API key sent as X-API-KEY.
func WithAPIKey(apiKey string) Option {
	return func(options *options) { options.apiKey = apiKey }
}

// WithHTTPClient injects the HTTP client; the TLS options are then ignored.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(options *options) { options.httpClient = httpClient }
}

// WithLogger sets the logger for requests, retries and fallbacks.
func WithLogger(logger *slog.Logger) Option {
	return func(options *options) { options.logger = logger }
}

// WithInsecureSkipVerify disables TLS certificate verification.
func WithInsecureSkipVerify(skip bool) Option {
	return func(options *options) { options.insecureSkipVerify = skip }
}

// WithCAFile trusts the PEM certificates in the given file.
func WithCAFile(path string) Option {
	return func(options *options) { options.caFile = path }
}

// WithUserAgent sets the User-Agent header, for example "unifi-cli/1.2.3".
func WithUserAgent(userAgent string) Option {
	return func(options *options) { options.userAgent = userAgent }
}

// WithTimeout bounds every HTTP attempt.
func WithTimeout(timeout time.Duration) Option {
	return func(options *options) { options.timeout = timeout }
}

// WithRetryBackoff sets the wait before the first retry of a read.
func WithRetryBackoff(backoff time.Duration) Option {
	return func(options *options) { options.retryBackoff = backoff }
}

// WithHeaders sets static headers added to every request.
func WithHeaders(headers map[string]string) Option {
	return func(options *options) { options.headers = headers }
}

// WithClock sets the clock that bounds statistics and event queries.
func WithClock(clock func() time.Time) Option {
	return func(options *options) { options.clock = clock }
}

// WithPageSize sets the page size requested from list endpoints.
func WithPageSize(pageSize int) Option {
	return func(options *options) { options.pageSize = pageSize }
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

	if resolved.clock == nil {
		resolved.clock = time.Now
	}

	if resolved.pageSize <= 0 || resolved.pageSize > DefaultPageSize {
		resolved.pageSize = DefaultPageSize
	}

	return resolved
}

// transportOptions forwards the connection settings to the transport.
func (options options) transportOptions() []transport.Option {
	return []transport.Option{
		transport.WithAPIKey(options.apiKey),
		transport.WithHTTPClient(options.httpClient),
		transport.WithLogger(options.logger),
		transport.WithInsecureSkipVerify(options.insecureSkipVerify),
		transport.WithCAFile(options.caFile),
		transport.WithUserAgent(options.userAgent),
		transport.WithTimeout(options.timeout),
		transport.WithRetryBackoff(options.retryBackoff),
		transport.WithHeaders(options.headers),
	}
}
