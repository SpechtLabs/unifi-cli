package table

// options holds a table's content and presentation switches.
type options struct {
	columns    []Column
	rows       [][]Cell
	empty      string
	hideHeader bool
	keepAll    bool
}

// Option configures a Table.
type Option func(*options)

// WithColumns supplies the columns.
func WithColumns(columns ...Column) Option {
	return func(options *options) { options.columns = columns }
}

// WithRows supplies the rows, one slice of cells per row.
func WithRows(rows ...[]Cell) Option {
	return func(options *options) { options.rows = rows }
}

// WithEmptyMessage supplies the text shown instead of a table without rows.
func WithEmptyMessage(message string) Option {
	return func(options *options) { options.empty = message }
}

// WithoutHeader controls whether the heading row is rendered.
func WithoutHeader(hidden bool) Option {
	return func(options *options) { options.hideHeader = hidden }
}

// WithEveryColumn controls whether a table that does not fit keeps the
// columns it would otherwise leave out, see Column.Priority. Such a table is
// rendered wider than the width, which is what `--output wide` asks for.
func WithEveryColumn(keep bool) Option {
	return func(options *options) { options.keepAll = keep }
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
