package logo

// options holds a logo's content and presentation switches.
type options struct {
	tagline string
	version string
	compact bool
}

// Option configures a Logo.
type Option func(*options)

// WithTagline supplies the line shown next to the letters, such as
// "UniFi Network from your terminal".
func WithTagline(tagline string) Option {
	return func(options *options) { options.tagline = tagline }
}

// WithVersion supplies the version shown muted under the tagline.
func WithVersion(version string) Option {
	return func(options *options) { options.version = version }
}

// WithCompact renders the single-line variant: the name in plain letters
// followed by the tagline and the version.
func WithCompact(compact bool) Option {
	return func(options *options) { options.compact = compact }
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
