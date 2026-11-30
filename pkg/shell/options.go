package shell

import "time"

// options holds the collaborators and settings of a Shell.
type options struct {
	renderer Renderer
	history  *History
	now      func() time.Time
	version  string
	cacheTTL time.Duration
	width    int
}

// Option configures a Shell.
type Option func(*options)

// WithRenderer sets the renderer of command output. A shell needs one:
// pass the themed renderer of pkg/tui/views/shell, or plain.Renderer from
// pkg/shell/plain. Without it every line fails with an error that says so.
func WithRenderer(renderer Renderer) Option {
	return func(options *options) { options.renderer = renderer }
}

// WithHistory sets the command history. The default keeps the history in
// memory only.
func WithHistory(history *History) Option {
	return func(options *options) { options.history = history }
}

// WithClock sets the clock relative times are computed from.
func WithClock(now func() time.Time) Option {
	return func(options *options) { options.now = now }
}

// WithVersion sets the CLI version `show version` reports.
func WithVersion(version string) Option {
	return func(options *options) { options.version = version }
}

// WithCacheTTL sets how long the names behind completion stay fresh.
func WithCacheTTL(ttl time.Duration) Option {
	return func(options *options) { options.cacheTTL = ttl }
}

// WithWidth sets the width output is rendered at. Zero means unlimited.
func WithWidth(width int) Option {
	return func(options *options) { options.width = width }
}

// resolveOptions applies the options over the defaults.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, option := range optionFunctions {
		if option != nil {
			option(&resolved)
		}
	}

	if resolved.history == nil {
		resolved.history = NewHistory()
	}

	if resolved.now == nil {
		resolved.now = time.Now
	}

	if resolved.version == "" {
		resolved.version = "dev"
	}

	if resolved.cacheTTL <= 0 {
		resolved.cacheTTL = defaultCacheTTL
	}

	return resolved
}
