package loader

import (
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
)

// DefaultTimeout bounds one snapshot unless WithTimeout says otherwise.
const DefaultTimeout = 15 * time.Second

// DefaultEventLimit is the number of recent events a snapshot carries
// unless WithEventLimit says otherwise.
const DefaultEventLimit = 50

// options holds the loader's collaborators and settings.
type options struct {
	siteManager sitemanager.Client
	consoleID   string
	contextName string
	timeout     time.Duration
	eventLimit  int
	clock       func() time.Time
}

// Option configures a Loader.
type Option func(*options)

// WithSiteManager supplies the Site Manager client ISP metrics are fetched
// from. Without it snapshots carry no ISP metrics, as for local accounts.
func WithSiteManager(client sitemanager.Client) Option {
	return func(options *options) { options.siteManager = client }
}

// WithConsoleID names the console whose ISP metrics are selected.
func WithConsoleID(consoleID string) Option {
	return func(options *options) { options.consoleID = consoleID }
}

// WithContextName sets the context name snapshots are labeled with.
func WithContextName(name string) Option {
	return func(options *options) { options.contextName = name }
}

// WithTimeout bounds the time one snapshot may take.
func WithTimeout(timeout time.Duration) Option {
	return func(options *options) { options.timeout = timeout }
}

// WithEventLimit sets the number of recent events a snapshot carries.
func WithEventLimit(limit int) Option {
	return func(options *options) { options.eventLimit = limit }
}

// WithClock injects the clock snapshots are stamped with.
func WithClock(clock func() time.Time) Option {
	return func(options *options) { options.clock = clock }
}

// resolveOptions applies the options over the production defaults.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	if resolved.timeout <= 0 {
		resolved.timeout = DefaultTimeout
	}

	if resolved.eventLimit <= 0 {
		resolved.eventLimit = DefaultEventLimit
	}

	if resolved.clock == nil {
		resolved.clock = time.Now
	}

	return resolved
}
