package keyvalue

// options holds a list's content and presentation switches.
type options struct {
	pairs      []Pair
	sections   []Section
	labelWidth int
	wrap       bool
}

// Option configures a List.
type Option func(*options)

// WithPairs supplies pairs shown before any section, without a heading.
func WithPairs(pairs ...Pair) Option {
	return func(options *options) { options.pairs = pairs }
}

// WithSections supplies the titled sections.
func WithSections(sections ...Section) Option {
	return func(options *options) { options.sections = sections }
}

// WithLabelWidth fixes the width of the label column, to align several
// lists with each other. Zero or less sizes it to the widest label.
func WithLabelWidth(width int) Option {
	return func(options *options) { options.labelWidth = width }
}

// WithWrap controls whether values wider than the list wrap onto further
// lines instead of being truncated.
func WithWrap(wrap bool) Option {
	return func(options *options) { options.wrap = wrap }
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
