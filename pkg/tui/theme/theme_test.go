package theme_test

import (
	"image/color"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

func TestColor(t *testing.T) {
	t.Parallel()

	for _, scheme := range schemes() {
		resolved := theme.Default(scheme)

		cases := []struct {
			tone theme.Tone
			want color.Color
		}{
			{tone: theme.ToneText, want: resolved.Colors.Text},
			{tone: theme.ToneMuted, want: resolved.Colors.Muted},
			{tone: theme.ToneSubtle, want: resolved.Colors.Subtle},
			{tone: theme.TonePrimary, want: resolved.Colors.Primary},
			{tone: theme.ToneSecondary, want: resolved.Colors.Secondary},
			{tone: theme.ToneSuccess, want: resolved.Colors.Success},
			{tone: theme.ToneWarning, want: resolved.Colors.Warning},
			{tone: theme.ToneDanger, want: resolved.Colors.Danger},
			{tone: theme.ToneInfo, want: resolved.Colors.Info},
			{tone: theme.Tone(""), want: resolved.Colors.Text},
			{tone: theme.Tone("unknown"), want: resolved.Colors.Text},
		}

		for _, tc := range cases {
			t.Run(string(scheme)+"/"+string(tc.tone), func(t *testing.T) {
				t.Parallel()

				if got := resolved.Color(tc.tone); !sameColor(got, tc.want) {
					t.Errorf("Color(%q) = %v, want %v", tc.tone, got, tc.want)
				}

				if got := resolved.Style(tc.tone).GetForeground(); !sameColor(got, tc.want) {
					t.Errorf("Style(%q) foreground = %v, want %v", tc.tone, got, tc.want)
				}
			})
		}
	}
}

func TestSharedStyles(t *testing.T) {
	t.Parallel()

	resolved := theme.Default(theme.Dark)

	if style := resolved.Title(); !style.GetBold() || !sameColor(style.GetForeground(), resolved.Colors.Primary) {
		t.Errorf("Title is not bold primary")
	}

	if style := resolved.Heading(); !style.GetBold() || !sameColor(style.GetForeground(), resolved.Colors.Muted) {
		t.Errorf("Heading is not bold muted")
	}

	if style := resolved.Strong(); !style.GetBold() || !sameColor(style.GetForeground(), resolved.Colors.Text) {
		t.Errorf("Strong is not bold text")
	}
}

func TestSeriesColor(t *testing.T) {
	t.Parallel()

	resolved := theme.Default(theme.Dark)
	series := resolved.Colors.Series
	count := len(series)

	cases := []struct {
		name  string
		index int
		want  color.Color
	}{
		{name: "first", index: 0, want: series[0]},
		{name: "second", index: 1, want: series[1]},
		{name: "last", index: count - 1, want: series[count-1]},
		{name: "wraps", index: count, want: series[0]},
		{name: "wraps twice", index: 2*count + 3, want: series[3]},
		{name: "negative mirrors", index: -2, want: series[2]},
		{name: "negative wraps", index: -(count + 1), want: series[1]},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := resolved.SeriesColor(tc.index); !sameColor(got, tc.want) {
				t.Errorf("SeriesColor(%d) = %v, want %v", tc.index, got, tc.want)
			}
		})
	}

	t.Run("empty series falls back to primary", func(t *testing.T) {
		t.Parallel()

		bare := theme.Default(theme.Dark)
		bare.Colors.Series = nil

		for _, index := range []int{0, 5, -3} {
			if got := bare.SeriesColor(index); !sameColor(got, bare.Colors.Primary) {
				t.Errorf("SeriesColor(%d) = %v, want primary", index, got)
			}
		}
	})
}
