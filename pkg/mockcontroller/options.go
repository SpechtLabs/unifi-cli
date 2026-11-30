package mockcontroller

import (
	"log/slog"
	"net/http"
	"time"
)

const (
	// DefaultAPIKey is the API key with full access the mock accepts unless
	// configured otherwise.
	DefaultAPIKey = "demo-api-key"

	// DefaultReadOnlyAPIKey is the API key that may only read.
	DefaultReadOnlyAPIKey = "demo-readonly-key"

	// ApplicationVersion is the UniFi Network version the mock reports.
	ApplicationVersion = "10.0.160"

	// PathPrefix is where a UniFi OS console serves the Network application.
	PathPrefix = "/proxy/network"

	// UsersPath is where a UniFi OS console lists its administrators, in the
	// users application next to the Network application. WithFailure and
	// InjectFailure match it by this full path.
	UsersPath = "/proxy/users/api/v2/users"

	// DefaultSeed feeds the pseudo-random jitter of the generated series.
	DefaultSeed int64 = 20260314
)

// DemoTime is the fixed instant of the deterministic demo mode: a Saturday
// evening, so the traffic curve sits at its daily peak.
func DemoTime() time.Time {
	return time.Date(2026, time.March, 14, 20, 30, 0, 0, time.UTC)
}

// Option configures a Server.
type Option func(*options)

type failure struct {
	prefix string
	status int
}

type extraHandler struct {
	pattern string
	handler http.Handler
}

type options struct {
	clock          func() time.Time
	deterministic  bool
	seed           int64
	apiKey         string
	readOnlyAPIKey string
	logger         *slog.Logger
	latency        time.Duration
	failures       []failure
	extraHandlers  []extraHandler
}

// WithClock sets the clock every timestamp and generated series derives from.
func WithClock(clock func() time.Time) Option {
	return func(options *options) { options.clock = clock }
}

// WithDeterministic freezes the clock at DemoTime unless WithClock sets
// another one, so responses are byte-identical between runs.
func WithDeterministic() Option {
	return func(options *options) { options.deterministic = true }
}

// WithSeed sets the seed of the jitter in generated series.
func WithSeed(seed int64) Option {
	return func(options *options) { options.seed = seed }
}

// WithAPIKey sets the API key that has full access.
func WithAPIKey(apiKey string) Option {
	return func(options *options) { options.apiKey = apiKey }
}

// WithReadOnlyAPIKey sets the API key that gets 403 on every write. Without
// it, the default read-only key is accepted only as long as the full-access
// key is the default one too.
func WithReadOnlyAPIKey(apiKey string) Option {
	return func(options *options) { options.readOnlyAPIKey = apiKey }
}

// WithLogger sets the logger requests are reported to.
func WithLogger(logger *slog.Logger) Option {
	return func(options *options) { options.logger = logger }
}

// WithLatency delays every authenticated response by the given duration.
func WithLatency(latency time.Duration) Option {
	return func(options *options) { options.latency = latency }
}

// WithFailure makes every request whose path below /proxy/network starts with
// pathPrefix fail with the given status, for example ("/api/", 404) to
// emulate a controller that only offers the official API. It may be given
// several times; the first matching prefix wins.
func WithFailure(pathPrefix string, status int) Option {
	return func(options *options) {
		options.failures = append(options.failures, failure{prefix: pathPrefix, status: status})
	}
}

// WithExtraHandler mounts another handler next to the Network application.
//
// EXTENSION POINT: this is where the cloud (Site Manager and SSO) fake is
// mounted under "/cloud/". The pattern is a path prefix; requests below it
// bypass the Network application's authentication and go to handler as-is.
func WithExtraHandler(pattern string, handler http.Handler) Option {
	return func(options *options) {
		options.extraHandlers = append(options.extraHandlers, extraHandler{pattern: pattern, handler: handler})
	}
}

// resolve applies the options and fills defaults.
func resolve(setters []Option) options {
	resolved := options{seed: DefaultSeed}
	for _, setter := range setters {
		if setter != nil {
			setter(&resolved)
		}
	}

	if resolved.clock == nil {
		resolved.clock = time.Now
		if resolved.deterministic {
			resolved.clock = DemoTime
		}
	}

	if resolved.apiKey == "" {
		resolved.apiKey = DefaultAPIKey
	}

	// The well-known read-only key only exists next to the well-known
	// full-access key. A server with its own key has no read-only key
	// unless one is configured, so no published key opens it.
	if resolved.readOnlyAPIKey == "" && resolved.apiKey == DefaultAPIKey {
		resolved.readOnlyAPIKey = DefaultReadOnlyAPIKey
	}

	if resolved.logger == nil {
		resolved.logger = slog.New(slog.DiscardHandler)
	}

	return resolved
}
