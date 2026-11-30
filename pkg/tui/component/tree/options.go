package tree

// options holds a tree's content.
type options struct {
	roots []Node
	empty string
}

// Option configures a Tree.
type Option func(*options)

// WithRoots supplies the top-level nodes.
func WithRoots(roots ...Node) Option {
	return func(options *options) { options.roots = roots }
}

// WithEmptyMessage supplies the text shown instead of a tree without nodes.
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
