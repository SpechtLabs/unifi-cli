package gauge_test

import (
	"math"
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/gauge"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

func TestCells(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		percent float64
		width   int
		want    int
	}{
		{name: "zero is empty", percent: 0, width: 5, want: 0},
		{name: "a trace fills one cell", percent: 0.1, width: 5, want: 1},
		{name: "9.6 percent of five cells is not nothing", percent: 9.6, width: 5, want: 1},
		{name: "just below a cell rounds down to one, not zero", percent: 9.9, width: 10, want: 1},
		{name: "rounds to the nearest cell", percent: 34, width: 10, want: 3},
		{name: "rounds up", percent: 36, width: 10, want: 4},
		{name: "full", percent: 100, width: 10, want: 10},
		{name: "more than full", percent: 140, width: 10, want: 10},
		{name: "negative", percent: -5, width: 10, want: 0},
		{name: "not a number", percent: math.NaN(), width: 10, want: 0},
		{name: "infinite", percent: math.Inf(1), width: 10, want: 0},
		{name: "no room", percent: 50, width: 0, want: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := gauge.Cells(tc.percent, tc.width); got != tc.want {
				t.Errorf("Cells(%v, %d) = %d, want %d", tc.percent, tc.width, got, tc.want)
			}
		})
	}
}

func TestBar(t *testing.T) {
	t.Parallel()

	ascii := tuitest.ASCIITheme().Glyphs

	cases := []struct {
		name    string
		percent float64
		cells   int
		want    string
	}{
		{name: "empty", percent: 0, cells: 5, want: "....."},
		{name: "small but not zero", percent: 9.6, cells: 5, want: "#...."},
		{name: "half", percent: 50, cells: 4, want: "##.."},
		{name: "full", percent: 100, cells: 3, want: "###"},
		{name: "not a number", percent: math.NaN(), cells: 3, want: "..."},
		{name: "no cells", percent: 50, cells: 0, want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := gauge.Bar(ascii, tc.percent, tc.cells); got != tc.want {
				t.Errorf("Bar(%v, %d) = %q, want %q", tc.percent, tc.cells, got, tc.want)
			}
		})
	}
}

func TestASmallValueFillsOneCellOfAGauge(t *testing.T) {
	t.Parallel()

	for _, compact := range []bool{false, true} {
		rendered := tuitest.Strip(gauge.New(tuitest.ASCIITheme(),
			gauge.WithLabel("CPU"), gauge.WithPercent(9.6), gauge.WithCompact(compact)).Render(24))

		if strings.Count(rendered, "#") < 1 {
			t.Errorf("a 9.6%% gauge (compact: %t) fills %d cells, want at least 1: %q", compact, strings.Count(rendered, "#"), rendered)
		}
	}
}

func TestAnUnknownValueIsMutedAndEmpty(t *testing.T) {
	t.Parallel()

	for _, lowIsBad := range []bool{false, true} {
		unknown := gauge.New(tuitest.ASCIITheme(), gauge.WithLabel("CPU"), gauge.WithPercent(math.NaN()), gauge.WithLowIsBad(lowIsBad))

		if tone := unknown.Tone(); tone != theme.ToneMuted {
			t.Errorf("a NaN gauge (low is bad: %t) has the tone %q, want muted", lowIsBad, tone)
		}

		rendered := tuitest.Strip(unknown.Render(24))
		if strings.Contains(rendered, "#") || !strings.HasSuffix(rendered, "-") || strings.Contains(rendered, "NaN") {
			t.Errorf("a NaN gauge renders %q, want an empty bar and the placeholder", rendered)
		}
	}

	// A fixed tone is the caller's decision and stays.
	if tone := gauge.New(tuitest.Theme(), gauge.WithPercent(math.NaN()), gauge.WithTone(theme.ToneInfo)).Tone(); tone != theme.ToneInfo {
		t.Errorf("a NaN gauge with a fixed tone has the tone %q", tone)
	}
}
