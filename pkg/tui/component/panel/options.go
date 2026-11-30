package panel

import "github.com/spechtlabs/unifi-cli/pkg/tui/theme"

// defaultPadding is the horizontal padding between the border and the body.
const defaultPadding = 1

// options holds a panel's content and presentation switches.
type options struct {
	title           string
	subtitle        string
	footer          string
	body            string
	padding         int
	verticalPadding int
	tone            theme.Tone
	focused         bool
	subtitleTone    theme.Tone
}

// Option configures a Panel.
type Option func(*options)

// WithTitle supplies the title shown at the left of the top border.
func WithTitle(title string) Option {
	return func(options *options) { options.title = title }
}

// WithSubtitle supplies the text shown at the right of the top border, such
// as a count or a state.
func WithSubtitle(subtitle string) Option {
	return func(options *options) { options.subtitle = subtitle }
}

// WithSubtitleTone sets the tone of the subtitle. The default is muted.
func WithSubtitleTone(tone theme.Tone) Option {
	return func(options *options) { options.subtitleTone = tone }
}

// WithFooter supplies the text shown at the right of the bottom border.
func WithFooter(footer string) Option {
	return func(options *options) { options.footer = footer }
}

// WithBody supplies the pre-rendered body. It may span lines and carry
// styling; lines wider than the panel are truncated.
func WithBody(body string) Option {
	return func(options *options) { options.body = body }
}

// WithPadding sets the number of blank cells between the side borders and
// the body. The default is one.
func WithPadding(cells int) Option {
	return func(options *options) { options.padding = max(0, cells) }
}

// WithVerticalPadding sets the number of blank lines between the top and
// bottom borders and the body. The default is none.
func WithVerticalPadding(lines int) Option {
	return func(options *options) { options.verticalPadding = max(0, lines) }
}

// WithFocus marks the panel as the one that has the keyboard focus: its
// border and title take the primary tone, and a mark is set before the
// title, so the focus stays visible without color.
func WithFocus(focused bool) Option {
	return func(options *options) { options.focused = focused }
}

// WithTone colors the border and the title in a tone, to mark a focused
// (primary) or a failing (danger) panel. Without it the border uses the
// theme's border color and the title its title style.
func WithTone(tone theme.Tone) Option {
	return func(options *options) { options.tone = tone }
}

// resolveOptions applies the option functions over the defaults; nil
// options are ignored.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{padding: defaultPadding, subtitleTone: theme.ToneMuted}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	return resolved
}
