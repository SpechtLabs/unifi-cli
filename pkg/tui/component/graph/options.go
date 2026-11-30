package graph

import "strconv"

// The default chart series of the two plots.
const (
	defaultSeries       = 0
	defaultMirrorSeries = 1
)

// options holds a graph's data and presentation switches.
type options struct {
	values       []float64
	mirror       []float64
	maximum      *float64
	mirrorMax    *float64
	axis         bool
	formatter    func(float64) string
	series       int
	mirrorSeries int
	flat         bool
}

// Option configures a Graph.
type Option func(*options)

// WithValues supplies the series drawn upward from the baseline, oldest
// first. Negative values count as zero.
func WithValues(values ...float64) Option {
	return func(options *options) { options.values = values }
}

// WithMirror supplies a second series drawn downward from the baseline,
// mirroring the first, as for download above and upload below.
func WithMirror(values ...float64) Option {
	return func(options *options) { options.mirror = values }
}

// WithMax fixes the value at the top of the upward plot. The default is
// the series' largest value.
func WithMax(maximum float64) Option {
	return func(options *options) { options.maximum = &maximum }
}

// WithMirrorMax fixes the value at the bottom of the mirrored plot. The
// default is the mirrored series' largest value.
func WithMirrorMax(maximum float64) Option {
	return func(options *options) { options.mirrorMax = &maximum }
}

// WithAxis controls whether y-axis labels are drawn at the left of the
// plot.
func WithAxis(axis bool) Option {
	return func(options *options) { options.axis = axis }
}

// WithLabelFormatter supplies the function that formats y-axis labels,
// such as a rate formatter. The default prints whole numbers. A nil
// formatter keeps the default.
func WithLabelFormatter(formatter func(float64) string) Option {
	return func(options *options) { options.formatter = formatter }
}

// WithSeries selects the chart series the upward plot is colored as. The
// default is series 0.
func WithSeries(series int) Option {
	return func(options *options) { options.series = series }
}

// WithMirrorSeries selects the chart series the mirrored plot is colored
// as. The default is series 1.
func WithMirrorSeries(series int) Option {
	return func(options *options) { options.mirrorSeries = series }
}

// WithoutGradient controls whether the plots are painted in their flat
// series color instead of a vertical gradient that fades toward the
// baseline.
func WithoutGradient(flat bool) Option {
	return func(options *options) { options.flat = flat }
}

// resolveOptions applies the option functions over the defaults; nil
// options are ignored.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{series: defaultSeries, mirrorSeries: defaultMirrorSeries}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	if resolved.formatter == nil {
		resolved.formatter = func(value float64) string { return strconv.FormatFloat(value, 'f', 0, 64) }
	}

	return resolved
}
