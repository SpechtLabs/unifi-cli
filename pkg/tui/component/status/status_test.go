package status_test

import (
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// states lists one status per tone.
func states() [][]status.Option {
	return [][]status.Option{
		{status.WithText("Online"), status.WithTone(theme.ToneSuccess)},
		{status.WithText("Updating"), status.WithTone(theme.ToneWarning)},
		{status.WithText("Offline"), status.WithTone(theme.ToneDanger)},
		{status.WithText("Adopting"), status.WithTone(theme.ToneInfo)},
		{status.WithText("Disabled"), status.WithTone(theme.ToneMuted)},
		{status.WithText("Uplink"), status.WithTone(theme.TonePrimary)},
		{status.WithTone(theme.ToneSuccess)},
		{status.WithText("PoE"), status.WithTone(theme.ToneWarning), status.WithBadge(true)},
		{status.WithText("10 GbE"), status.WithTone(theme.ToneSecondary), status.WithBadge(true)},
	}
}

// render draws every state at a width, one per line.
func render(t *testing.T, statusTheme theme.Theme, width int) string {
	t.Helper()

	lines := make([]string, 0, len(states()))
	for _, options := range states() {
		line := status.New(statusTheme, options...).Render(width)

		componenttest.AssertFits(t, line, width)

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
		{name: "narrow", theme: tuitest.Theme(), width: 6},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 0},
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
		render(t, tuitest.ASCIITheme(), width)
	}
}

func TestHelpers(t *testing.T) {
	t.Parallel()

	glyphs := tuitest.Theme().Glyphs

	cases := []struct {
		name string
		got  string
		want string
	}{
		{name: "success glyph", got: status.Glyph(glyphs, theme.ToneSuccess), want: glyphs.Dot},
		{name: "warning glyph", got: status.Glyph(glyphs, theme.ToneWarning), want: glyphs.Warning},
		{name: "danger glyph", got: status.Glyph(glyphs, theme.ToneDanger), want: glyphs.Cross},
		{name: "muted glyph", got: status.Glyph(glyphs, theme.ToneMuted), want: glyphs.DotEmpty},
		{name: "unknown glyph", got: status.Glyph(glyphs, theme.Tone("")), want: glyphs.Dot},
		{name: "mark", got: tuitest.Strip(status.Mark(tuitest.Theme(), theme.ToneDanger)), want: glyphs.Cross},
		{name: "text", got: tuitest.Strip(status.Text(tuitest.Theme(), "Online", theme.ToneSuccess)), want: glyphs.Dot + " Online"},
		{name: "badge", got: status.Badge(tuitest.ASCIITheme(), "PoE", theme.ToneWarning), want: status.New(tuitest.ASCIITheme(), status.WithText("PoE"), status.WithTone(theme.ToneWarning), status.WithBadge(true)).Render(0)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if tc.got != tc.want {
				t.Errorf("got %q, want %q", tc.got, tc.want)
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
