package footer

// options holds a footer's content.
type options struct {
	bindings []Binding
	status   string
}

// Option configures a Footer.
type Option func(*options)

// WithBindings supplies the key hints, most important first: when the
// footer is too narrow, hints are dropped from the end.
func WithBindings(bindings ...Binding) Option {
	return func(options *options) { options.bindings = bindings }
}

// WithStatus supplies right-aligned text, such as a position or a
// refresh interval.
func WithStatus(status string) Option {
	return func(options *options) { options.status = status }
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
