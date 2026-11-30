package heatmap

// defaultCellWidth is the narrowest a cell is drawn.
const defaultCellWidth = 2

// options holds a heatmap's data and presentation switches.
type options struct {
	columns   []string
	rows      []Row
	cellWidth int
	legend    bool
	empty     string
}

// Option configures a Heatmap.
type Option func(*options)

// WithColumns supplies the column labels, such as channel numbers.
func WithColumns(columns ...string) Option {
	return func(options *options) { options.columns = columns }
}

// WithRows supplies the rows, such as one per access point.
func WithRows(rows ...Row) Option {
	return func(options *options) { options.rows = rows }
}

// WithCellWidth sets the minimum width of a cell. Cells widen to fit the
// column labels. The default is two.
func WithCellWidth(width int) Option {
	return func(options *options) { options.cellWidth = max(1, width) }
}

// WithLegend controls whether a legend line explaining the shades is
// appended.
func WithLegend(legend bool) Option {
	return func(options *options) { options.legend = legend }
}

// WithEmptyMessage supplies the text shown instead of a heatmap without
// rows.
func WithEmptyMessage(message string) Option {
	return func(options *options) { options.empty = message }
}

// resolveOptions applies the option functions over the defaults; nil
// options are ignored.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{cellWidth: defaultCellWidth}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	return resolved
}
