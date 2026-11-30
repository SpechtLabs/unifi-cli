package status

import "github.com/spechtlabs/unifi-cli/pkg/tui/theme"

// options holds a status's content and presentation switches.
type options struct {
	text  string
	tone  theme.Tone
	glyph string
	badge bool
}

// Option configures a Status.
type Option func(*options)

// WithText supplies the text shown next to the mark.
func WithText(text string) Option {
	return func(options *options) { options.text = text }
}

// WithTone sets the state's tone, which selects the mark and its color.
func WithTone(tone theme.Tone) Option {
	return func(options *options) { options.tone = tone }
}

// WithGlyph overrides the mark the tone selects, such as an arrow for an
// uplink.
func WithGlyph(glyph string) Option {
	return func(options *options) { options.glyph = glyph }
}

// WithBadge renders the text as a compact pill without a mark.
func WithBadge(badge bool) Option {
	return func(options *options) { options.badge = badge }
}

// resolveOptions applies the option functions; nil options are ignored.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{tone: theme.ToneText}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	return resolved
}
