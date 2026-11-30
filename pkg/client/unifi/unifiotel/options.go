package unifiotel

import (
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// Option configures the decorator.
type Option func(*options)

// options holds the decorator's dependencies.
type options struct {
	tracerProvider trace.TracerProvider
}

// WithTracerProvider sets the provider the spans are created with. Without
// it the decorator traces into a no-op provider.
func WithTracerProvider(tracerProvider trace.TracerProvider) Option {
	return func(resolved *options) {
		resolved.tracerProvider = tracerProvider
	}
}

// resolve applies the options and fills the defaults.
func resolve(setters []Option) options {
	resolved := options{}
	for _, setter := range setters {
		setter(&resolved)
	}

	if resolved.tracerProvider == nil {
		resolved.tracerProvider = noop.NewTracerProvider()
	}

	return resolved
}
