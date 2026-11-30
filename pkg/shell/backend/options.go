package backend

import "github.com/spechtlabs/unifi-cli/pkg/resource"

// defaultContextName leads the prompt when no context name is given.
const defaultContextName = "unifi"

// options holds the settings of a Backend.
type options struct {
	contextName string
	registry    resource.Registry
	hasRegistry bool
}

// Option configures a Backend.
type Option func(*options)

// WithContextName sets the name of the context, which leads the prompt.
func WithContextName(name string) Option {
	return func(options *options) { options.contextName = name }
}

// WithRegistry sets the catalog of configuration kinds. The default is the
// built-in catalog.
func WithRegistry(registry resource.Registry) Option {
	return func(options *options) {
		options.registry = registry
		options.hasRegistry = true
	}
}

// resolveOptions applies the options over the defaults.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, option := range optionFunctions {
		if option != nil {
			option(&resolved)
		}
	}

	if resolved.contextName == "" {
		resolved.contextName = defaultContextName
	}

	if !resolved.hasRegistry {
		resolved.registry = resource.Builtin()
	}

	return resolved
}
