package sso

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

const (
	// DefaultBaseURL is the production sign-in service.
	DefaultBaseURL = "https://sso.ui.com"

	// DefaultAPIBaseURL is the service API keys are managed on: the backend
	// of the API Keys page of the Site Manager web app.
	DefaultAPIBaseURL = "https://developer.svc.ui.com"

	// DefaultAPIKeyPath is the path of the key collection below the API base
	// URL, as the Site Manager web app uses it. Ubiquiti does not document it.
	DefaultAPIKeyPath = "/v1/keys"

	// WebAppOrigin is the origin of the Site Manager web app. Key requests
	// name it in their Origin and Referer headers, like the web app does.
	WebAppOrigin = "https://unifi.ui.com"

	// DefaultUserAgent identifies unifi-cli to the services.
	DefaultUserAgent = "unifi-cli"

	// serviceName is how errors and log lines name the services.
	serviceName = "UI account service"

	// requestTimeout bounds every single call.
	requestTimeout = 30 * time.Second
)

// options holds the dependencies and settings of a Client.
type options struct {
	baseURL    string
	apiBaseURL string
	apiKeyPath string
	httpClient *http.Client
	logger     *slog.Logger
	userAgent  string
	clock      func() time.Time
	backoff    time.Duration
}

// Option configures a Client.
type Option func(*options)

// WithBaseURL replaces the base URL of the sign-in service.
func WithBaseURL(baseURL string) Option {
	return func(options *options) { options.baseURL = baseURL }
}

// WithAPIBaseURL replaces the base URL of the service API keys are created on.
func WithAPIBaseURL(apiBaseURL string) Option {
	return func(options *options) { options.apiBaseURL = apiBaseURL }
}

// WithAPIKeyPath replaces the path of the key collection below the
// API base URL, for when Ubiquiti moves the undocumented endpoint.
func WithAPIKeyPath(apiKeyPath string) Option {
	return func(options *options) { options.apiKeyPath = apiKeyPath }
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

// WithClock sets the clock used to time requests for the application log.
func WithClock(clock func() time.Time) Option {
	return func(options *options) { options.clock = clock }
}

// WithRetryBackoff sets the wait before the first retry of an idempotent
// call that hit a rate limit, a gateway error or a dropped connection. It
// doubles with every further attempt. The default is
// transport.DefaultRetryBackoff. The sign-in and the creation of a key are
// never retried.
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

	resolved.baseURL = normalizeBase(resolved.baseURL, DefaultBaseURL)
	resolved.apiBaseURL = normalizeBase(resolved.apiBaseURL, DefaultAPIBaseURL)

	resolved.apiKeyPath = strings.TrimSpace(resolved.apiKeyPath)
	if resolved.apiKeyPath == "" {
		resolved.apiKeyPath = DefaultAPIKeyPath
	}

	if !strings.HasPrefix(resolved.apiKeyPath, "/") {
		resolved.apiKeyPath = "/" + resolved.apiKeyPath
	}

	if resolved.logger == nil {
		resolved.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	if resolved.userAgent == "" {
		resolved.userAgent = DefaultUserAgent
	}

	if resolved.clock == nil {
		resolved.clock = time.Now
	}

	return resolved
}

// normalizeBase trims a base URL and falls back to its default.
func normalizeBase(baseURL string, fallback string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return fallback
	}

	return baseURL
}
