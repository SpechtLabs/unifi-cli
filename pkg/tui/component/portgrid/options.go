package portgrid

// options holds a faceplate's ports and presentation switches.
type options struct {
	ports      []Port
	hideLegend bool
	empty      string
}

// Option configures a Grid.
type Option func(*options)

// WithPorts supplies the ports in any order; the grid sorts them by index.
func WithPorts(ports ...Port) Option {
	return func(options *options) { options.ports = ports }
}

// WithoutLegend controls whether the legend line under the faceplate is
// omitted.
func WithoutLegend(hidden bool) Option {
	return func(options *options) { options.hideLegend = hidden }
}

// WithEmptyMessage supplies the text shown instead of a faceplate without
// ports.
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
