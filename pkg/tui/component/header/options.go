package header

// The default product mark and application name.
const (
	defaultProduct     = "UniFi"
	defaultApplication = "Network"
)

// options holds a header's content and presentation switches.
type options struct {
	product     string
	application string
	context     string
	site        string
	items       []Item
	fill        bool
}

// Option configures a Header.
type Option func(*options)

// WithProduct sets the product mark. The default is "UniFi".
func WithProduct(product string) Option {
	return func(options *options) { options.product = product }
}

// WithApplication sets the application name shown after the product mark.
// The default is "Network".
func WithApplication(application string) Option {
	return func(options *options) { options.application = application }
}

// WithContext sets the name of the active context.
func WithContext(context string) Option {
	return func(options *options) { options.context = context }
}

// WithSite sets the name of the active site.
func WithSite(site string) Option {
	return func(options *options) { options.site = site }
}

// WithItems supplies the right-aligned status items, most important last:
// when the header is too narrow, items are dropped from the front.
func WithItems(items ...Item) Option {
	return func(options *options) { options.items = items }
}

// WithFill controls whether the header is painted on the theme's surface
// color across its whole width, as a bar.
func WithFill(fill bool) Option {
	return func(options *options) { options.fill = fill }
}

// resolveOptions applies the option functions over the defaults; nil
// options are ignored.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{product: defaultProduct, application: defaultApplication}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	return resolved
}
