package sparkline

import "github.com/spechtlabs/unifi-cli/pkg/tui/theme"

// options holds a sparkline's data and presentation switches.
type options struct {
	values  []float64
	minimum *float64
	maximum *float64
	tone    theme.Tone
	series  *int
}

// Option configures a Sparkline.
type Option func(*options)

// WithValues supplies the data points, oldest first.
func WithValues(values ...float64) Option {
	return func(options *options) { options.values = values }
}

// WithMin fixes the value drawn at the lowest level. The default is zero,
// or the smallest value when that is negative.
func WithMin(minimum float64) Option {
	return func(options *options) { options.minimum = &minimum }
}

// WithMax fixes the value drawn at the highest level, so several sparklines
// share a scale. The default is the largest value.
func WithMax(maximum float64) Option {
	return func(options *options) { options.maximum = &maximum }
}

// WithTone colors the sparkline in a tone. The default is primary.
func WithTone(tone theme.Tone) Option {
	return func(options *options) { options.tone = tone }
}

// WithSeries colors the sparkline as the n-th chart series instead of in a
// tone.
func WithSeries(series int) Option {
	return func(options *options) { options.series = &series }
}

// resolveOptions applies the option functions over the defaults; nil
// options are ignored.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{tone: theme.TonePrimary}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	return resolved
}
