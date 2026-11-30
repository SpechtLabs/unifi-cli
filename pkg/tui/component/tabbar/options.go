package tabbar

// options holds a tab bar's content and presentation switches.
type options struct {
	labels []string
	active int
}

// Option configures a Bar.
type Option func(*options)

// WithLabels supplies the tab labels in display order.
func WithLabels(labels ...string) Option {
	return func(options *options) { options.labels = labels }
}

// WithActive sets the index of the active tab. An index out of range is
// clamped.
func WithActive(index int) Option {
	return func(options *options) { options.active = index }
}

// resolveOptions applies the option functions; nil options are ignored.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	resolved.active = max(0, min(resolved.active, len(resolved.labels)-1))

	return resolved
}
