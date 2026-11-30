package graph_test

import (
	"math"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/graph"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// wave returns count points of a deterministic, traffic-like series
// scaled to peak.
func wave(count int, peak, phase float64) []float64 {
	values := make([]float64, count)
	for index := range values {
		position := float64(index)/9 + phase
		shape := 0.5 + 0.32*math.Sin(position) + 0.18*math.Sin(position*2.7+1)
		values[index] = math.Round(math.Max(0, shape) * peak)
	}

	return values
}

// rate formats an axis label as a link rate.
func rate(value float64) string {
	return format.Rate(int64(value))
}

func TestRender(t *testing.T) {
	t.Parallel()

	download := graph.WithValues(wave(120, 900e6, 0)...)
	upload := graph.WithMirror(wave(120, 40e6, 2)...)

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		height  int
		options []graph.Option
	}{
		{name: "default", theme: tuitest.Theme(), width: 60, height: 6, options: []graph.Option{download}},
		{name: "axis", theme: tuitest.Theme(), width: 60, height: 6, options: []graph.Option{download, graph.WithAxis(true), graph.WithLabelFormatter(rate)}},
		{name: "mirror", theme: tuitest.Theme(), width: 60, height: 10, options: []graph.Option{download, upload, graph.WithAxis(true), graph.WithLabelFormatter(rate)}},
		{name: "mirror-odd", theme: tuitest.Theme(), width: 40, height: 5, options: []graph.Option{download, upload}},
		{name: "fixed-max", theme: tuitest.Theme(), width: 60, height: 6, options: []graph.Option{download, graph.WithMax(2e9), graph.WithAxis(true), graph.WithLabelFormatter(rate)}},
		{name: "short-series", theme: tuitest.Theme(), width: 40, height: 4, options: []graph.Option{graph.WithValues(1, 2, 3, 4, 5, 6, 7, 8, 7, 6, 5, 4), graph.WithAxis(true)}},
		{name: "single-row", theme: tuitest.Theme(), width: 40, height: 1, options: []graph.Option{download, upload}},
		{name: "idle", theme: tuitest.Theme(), width: 30, height: 3, options: []graph.Option{graph.WithValues(0, 0, 0, 0), graph.WithAxis(true)}},
		{name: "empty", theme: tuitest.Theme(), width: 30, height: 3, options: []graph.Option{graph.WithAxis(true)}},
		{name: "narrow-drops-axis", theme: tuitest.Theme(), width: 10, height: 3, options: []graph.Option{download, graph.WithAxis(true), graph.WithLabelFormatter(rate)}},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 60, height: 6, options: []graph.Option{download, graph.WithAxis(true), graph.WithLabelFormatter(rate)}},
		{name: "ascii-mirror", theme: tuitest.ASCIITheme(), width: 60, height: 8, options: []graph.Option{download, upload, graph.WithAxis(true), graph.WithLabelFormatter(rate)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := graph.New(tc.theme, tc.options...).Render(tc.width, tc.height)

			componenttest.AssertRectangular(t, rendered, tc.width)
			componenttest.AssertHeight(t, rendered, tc.height)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	options := []graph.Option{
		graph.WithValues(wave(50, 900e6, 0)...), graph.WithMirror(wave(50, 40e6, 2)...),
		graph.WithAxis(true), graph.WithLabelFormatter(rate),
	}

	for _, graphTheme := range []theme.Theme{tuitest.Theme(), tuitest.ASCIITheme()} {
		for _, width := range componenttest.Widths() {
			for _, height := range []int{1, 2, 3, 7} {
				rendered := graph.New(graphTheme, options...).Render(width, height)

				componenttest.AssertRectangular(t, rendered, width)
				componenttest.AssertHeight(t, rendered, height)
			}
		}
	}
}

func TestDegenerateSizes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		width  int
		height int
	}{
		{name: "zero width", width: 0, height: 4},
		{name: "zero height", width: 40, height: 0},
		{name: "negative", width: -1, height: -1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := graph.New(tuitest.Theme(), graph.WithValues(1, 2, 3)).Render(tc.width, tc.height); got != "" {
				t.Errorf("Render(%d, %d) = %q, want the empty string", tc.width, tc.height, got)
			}
		})
	}
}

func TestWidth(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		options []graph.Option
		width   int
		want    int
	}{
		{name: "no axis", options: nil, width: 40, want: 40},
		{name: "axis", options: []graph.Option{graph.WithValues(100), graph.WithAxis(true)}, width: 40, want: 36},
		{name: "axis dropped", options: []graph.Option{graph.WithValues(100), graph.WithAxis(true)}, width: 6, want: 6},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := graph.New(tuitest.Theme(), tc.options...).Width(tc.width, 4); got != tc.want {
				t.Errorf("Width(%d) = %d, want %d", tc.width, got, tc.want)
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
