package barchart

// options holds a chart's data and presentation switches.
type options struct {
	bars    []Bar
	maximum *float64
	limit   int
	series  bool
	empty   string
}

// Option configures a Chart.
type Option func(*options)

// WithBars supplies the bars in display order. The chart does not sort.
func WithBars(bars ...Bar) Option {
	return func(options *options) { options.bars = bars }
}

// WithMax fixes the value of a full bar. The default is the largest value.
func WithMax(maximum float64) Option {
	return func(options *options) { options.maximum = &maximum }
}

// WithLimit shows only the first count bars. Zero or less shows all.
func WithLimit(count int) Option {
	return func(options *options) { options.limit = count }
}

// WithSeriesColors colors each bar without a tone of its own as the next
// chart series instead of in the primary color.
func WithSeriesColors(series bool) Option {
	return func(options *options) { options.series = series }
}

// WithEmptyMessage supplies the text shown instead of a chart without bars.
func WithEmptyMessage(message string) Option {
	return func(options *options) { options.empty = message }
}

// resolveOptions applies the option functions; nil options are ignored.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	return resolved
}
