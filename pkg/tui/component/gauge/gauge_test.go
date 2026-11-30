package gauge_test

import (
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/gauge"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// gauges lists the gauges of a system panel.
func gauges() [][]gauge.Option {
	return [][]gauge.Option{
		{gauge.WithLabel("CPU"), gauge.WithLabelWidth(6), gauge.WithPercent(12)},
		{gauge.WithLabel("Memory"), gauge.WithLabelWidth(6), gauge.WithPercent(74)},
		{gauge.WithLabel("Disk"), gauge.WithLabelWidth(6), gauge.WithPercent(96)},
		{gauge.WithLabel("Idle"), gauge.WithLabelWidth(6), gauge.WithPercent(0)},
		{gauge.WithLabel("Trace"), gauge.WithLabelWidth(6), gauge.WithPercent(0.4)},
		{gauge.WithLabel("Full"), gauge.WithLabelWidth(6), gauge.WithPercent(140)},
		{gauge.WithLabel("Signal"), gauge.WithLabelWidth(6), gauge.WithPercent(35), gauge.WithLowIsBad(true), gauge.WithWarningAt(50), gauge.WithDangerAt(20)},
		{gauge.WithLabel("Swap"), gauge.WithLabelWidth(6), gauge.WithPercent(78), gauge.WithText("12.4 / 16 GB"), gauge.WithTone(theme.TonePrimary)},
		{gauge.WithPercent(42), gauge.WithCompact(true)},
		{gauge.WithPercent(55)},
	}
}

// render draws every gauge at a width, one per line.
func render(t *testing.T, gaugeTheme theme.Theme, width int) string {
	t.Helper()

	lines := make([]string, 0, len(gauges()))
	for _, options := range gauges() {
		line := gauge.New(gaugeTheme, options...).Render(width)

		componenttest.AssertFits(t, line, width)

		if width > 0 {
			componenttest.AssertRectangular(t, line, width)
		}

		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		theme theme.Theme
		width int
	}{
		{name: "default", theme: tuitest.Theme(), width: 0},
		{name: "wide", theme: tuitest.Theme(), width: 60},
		{name: "narrow", theme: tuitest.Theme(), width: 22},
		{name: "no-bar", theme: tuitest.Theme(), width: 12},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 40},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tuitest.Golden(t, tc.name, render(t, tc.theme, tc.width))
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	for _, width := range componenttest.Widths() {
		render(t, tuitest.Theme(), width)
	}
}

func TestTone(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		options []gauge.Option
		want    theme.Tone
	}{
		{name: "healthy", options: []gauge.Option{gauge.WithPercent(10)}, want: theme.ToneSuccess},
		{name: "warning at threshold", options: []gauge.Option{gauge.WithPercent(70)}, want: theme.ToneWarning},
		{name: "danger at threshold", options: []gauge.Option{gauge.WithPercent(90)}, want: theme.ToneDanger},
		{name: "custom thresholds", options: []gauge.Option{gauge.WithPercent(50), gauge.WithWarningAt(40), gauge.WithDangerAt(60)}, want: theme.ToneWarning},
		{name: "low is bad, healthy", options: []gauge.Option{gauge.WithPercent(80), gauge.WithLowIsBad(true), gauge.WithWarningAt(50), gauge.WithDangerAt(20)}, want: theme.ToneSuccess},
		{name: "low is bad, warning", options: []gauge.Option{gauge.WithPercent(50), gauge.WithLowIsBad(true), gauge.WithWarningAt(50), gauge.WithDangerAt(20)}, want: theme.ToneWarning},
		{name: "low is bad, danger", options: []gauge.Option{gauge.WithPercent(5), gauge.WithLowIsBad(true), gauge.WithWarningAt(50), gauge.WithDangerAt(20)}, want: theme.ToneDanger},
		{name: "fixed", options: []gauge.Option{gauge.WithPercent(99), gauge.WithTone(theme.ToneInfo)}, want: theme.ToneInfo},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := gauge.New(tuitest.Theme(), tc.options...).Tone(); got != tc.want {
				t.Errorf("Tone() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestASCIIThemeDrawsOnlyASCII guards the ASCII glyph set: the goldens
// rendered with it must not hold a single non-ASCII rune.
func TestASCIIThemeDrawsOnlyASCII(t *testing.T) {
	t.Parallel()

	componenttest.AssertASCIIGoldens(t)
}
