package loader

import (
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
)

// DefaultTimeout bounds one snapshot unless WithTimeout says otherwise.
const DefaultTimeout = 15 * time.Second

// EventLimit is the number of recent events a snapshot carries: enough to
// fill the dashboard's Events tab on a tall screen.
const EventLimit = 50

// options holds the loader's collaborators and settings.
type options struct {
	siteManager sitemanager.Client
	consoleID   string
	contextName string
	timeout     time.Duration
	clock       func() time.Time
	parts       []dashboard.Part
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

// WithParts limits the loader to the given parts, for a view that draws
// from a few of them only and should not wait for, or pay for, the rest.
// The parts that are left out stay empty and are neither pending nor
// failed. Without it every part is fetched.
func WithParts(parts ...dashboard.Part) Option {
	return func(options *options) { options.parts = parts }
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

	if resolved.clock == nil {
		resolved.clock = time.Now
	}

	return resolved
}
