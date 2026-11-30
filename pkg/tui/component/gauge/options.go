package gauge

import "github.com/spechtlabs/unifi-cli/pkg/tui/theme"

// The default thresholds, in percent.
const (
	defaultWarningAt = 70
	defaultDangerAt  = 90
)

// options holds a gauge's data and presentation switches.
type options struct {
	label      string
	labelWidth int
	percent    float64
	text       string
	warningAt  float64
	dangerAt   float64
	lowIsBad   bool
	tone       theme.Tone
	compact    bool
}

// Option configures a Gauge.
type Option func(*options)

// WithLabel supplies the label shown before the bar.
func WithLabel(label string) Option {
	return func(options *options) { options.label = label }
}

// WithLabelWidth fixes the width of the label column, to align stacked
// gauges. Zero or less sizes it to the label.
func WithLabelWidth(width int) Option {
	return func(options *options) { options.labelWidth = width }
}

// WithPercent supplies the gauge's value as a percentage, 0..100.
func WithPercent(percent float64) Option {
	return func(options *options) { options.percent = percent }
}

// WithText replaces the percentage shown after the bar with other text,
// such as "12.4 / 16 GB".
func WithText(text string) Option {
	return func(options *options) { options.text = text }
}

// WithWarningAt sets the percentage from which the gauge turns to the
// warning tone. The default is 70.
func WithWarningAt(percent float64) Option {
	return func(options *options) { options.warningAt = percent }
}

// WithDangerAt sets the percentage from which the gauge turns to the danger
// tone. The default is 90.
func WithDangerAt(percent float64) Option {
	return func(options *options) { options.dangerAt = percent }
}

// WithLowIsBad inverts the thresholds for values where more is better, such
// as signal quality: the gauge turns to warning at or below the warning
// threshold and to danger at or below the danger threshold.
func WithLowIsBad(lowIsBad bool) Option {
	return func(options *options) { options.lowIsBad = lowIsBad }
}

// WithTone fixes the gauge's tone, disabling the thresholds.
func WithTone(tone theme.Tone) Option {
	return func(options *options) { options.tone = tone }
}

// WithCompact renders the meter variant: the bar and its value without a
// label.
func WithCompact(compact bool) Option {
	return func(options *options) { options.compact = compact }
}

// resolveOptions applies the option functions over the defaults; nil
// options are ignored.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{warningAt: defaultWarningAt, dangerAt: defaultDangerAt}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	return resolved
}
