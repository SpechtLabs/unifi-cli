package disk

import (
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/cache"
)

// The production defaults of a Store.
const (
	// DefaultMaxEntries is how many entries a namespace may hold.
	DefaultMaxEntries = 256

	// DefaultMaxValueBytes is the largest encoded value that is stored.
	DefaultMaxValueBytes = 4 << 20
)

// options holds the settings of a Store.
type options struct {
	clock         func() time.Time
	matcher       cache.SecretMatcher
	maxEntries    int
	maxValueBytes int
}

// Option configures a Store.
type Option func(*options)

// WithClock injects the clock entries expire by.
func WithClock(clock func() time.Time) Option {
	return func(options *options) { options.clock = clock }
}

// WithSecretMatcher replaces the check that keeps secrets out.
func WithSecretMatcher(matcher cache.SecretMatcher) Option {
	return func(options *options) { options.matcher = matcher }
}

// WithMaxEntries bounds how many entries a namespace may hold.
func WithMaxEntries(maxEntries int) Option {
	return func(options *options) { options.maxEntries = maxEntries }
}

// WithMaxValueBytes bounds the size of an encoded value. Larger values are
// not stored.
func WithMaxValueBytes(maxValueBytes int) Option {
	return func(options *options) { options.maxValueBytes = maxValueBytes }
}

// resolveOptions applies the option functions and fills production defaults.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	if resolved.clock == nil {
		resolved.clock = time.Now
	}

	if resolved.matcher == nil {
		resolved.matcher = cache.LooksSecret
	}

	if resolved.maxEntries <= 0 {
		resolved.maxEntries = DefaultMaxEntries
	}

	if resolved.maxValueBytes <= 0 {
		resolved.maxValueBytes = DefaultMaxValueBytes
	}

	return resolved
}
