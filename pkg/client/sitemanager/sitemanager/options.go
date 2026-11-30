package sitemanager

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

const (
	// DefaultBaseURL is the production Site Manager API.
	DefaultBaseURL = "https://api.ui.com"

	// DefaultUserAgent identifies unifi-cli to the API.
	DefaultUserAgent = "unifi-cli"

	// serviceName is how errors and log lines name the API.
	serviceName = "Site Manager API"

	// requestTimeout bounds every single call to the API.
	requestTimeout = 30 * time.Second

	// defaultPageSize is the number of hosts requested per page.
	defaultPageSize = 100
)

// options holds the dependencies and settings of a Client.
type options struct {
	baseURL    string
	httpClient *http.Client
	logger     *slog.Logger
	userAgent  string
	pageSize   int
	clock      func() time.Time
	backoff    time.Duration
}

// Option configures a Client.
type Option func(*options)

// WithBaseURL replaces the API's base URL, for tests and the demo cloud.
func WithBaseURL(baseURL string) Option {
	return func(options *options) { options.baseURL = baseURL }
}

// WithHTTPClient supplies the HTTP client that sends the requests.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(options *options) { options.httpClient = httpClient }
}

// WithLogger supplies the application log for request diagnostics.
func WithLogger(logger *slog.Logger) Option {
	return func(options *options) { options.logger = logger }
}

// WithUserAgent replaces the User-Agent header sent with every request.
func WithUserAgent(userAgent string) Option {
	return func(options *options) { options.userAgent = userAgent }
}

// WithPageSize sets how many hosts are requested per page.
func WithPageSize(pageSize int) Option {
	return func(options *options) { options.pageSize = pageSize }
}

// WithClock sets the clock used to time requests for the application log.
func WithClock(clock func() time.Time) Option {
	return func(options *options) { options.clock = clock }
}

// WithRetryBackoff sets the wait before the first retry of a request that
// hit a rate limit, a gateway error or a dropped connection. It doubles
// with every further attempt. The default is transport.DefaultRetryBackoff.
func WithRetryBackoff(backoff time.Duration) Option {
	return func(options *options) { options.backoff = backoff }
}

// exchanger builds the HTTP plumbing from the resolved options. A nil HTTP
// client makes the transport build its own.
func (options options) exchanger() *transport.Exchanger {
	return transport.NewExchanger(serviceName,
		transport.WithHTTPClient(options.httpClient),
		transport.WithLogger(options.logger),
		transport.WithUserAgent(options.userAgent),
		transport.WithTimeout(requestTimeout),
		transport.WithRetryBackoff(options.backoff),
		transport.WithClock(options.clock),
	)
}

// resolveOptions applies the option functions and fills production defaults.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	resolved.baseURL = strings.TrimRight(strings.TrimSpace(resolved.baseURL), "/")
	if resolved.baseURL == "" {
		resolved.baseURL = DefaultBaseURL
	}

	if resolved.logger == nil {
		resolved.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	if resolved.userAgent == "" {
		resolved.userAgent = DefaultUserAgent
	}

	if resolved.pageSize <= 0 {
		resolved.pageSize = defaultPageSize
	}

	if resolved.clock == nil {
		resolved.clock = time.Now
	}

	return resolved
}
