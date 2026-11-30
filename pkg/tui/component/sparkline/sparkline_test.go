package sparkline_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/sparkline"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// traffic returns a series with a ramp, a plateau and a spike.
func traffic() []float64 {
	return []float64{0, 1, 2, 3, 5, 8, 13, 21, 34, 34, 30, 22, 14, 9, 6, 4, 3, 40, 3, 2, 2, 1, 1, 0}
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		options []sparkline.Option
	}{
		{name: "default", theme: tuitest.Theme(), width: 0, options: []sparkline.Option{sparkline.WithValues(traffic()...)}},
		{name: "squeezed", theme: tuitest.Theme(), width: 8, options: []sparkline.Option{sparkline.WithValues(traffic()...)}},
		{name: "stretched", theme: tuitest.Theme(), width: 48, options: []sparkline.Option{sparkline.WithValues(traffic()...)}},
		{name: "fixed-scale", theme: tuitest.Theme(), width: 0, options: []sparkline.Option{
			sparkline.WithValues(traffic()...), sparkline.WithMax(80), sparkline.WithTone(theme.ToneWarning),
		}},
		{name: "series", theme: tuitest.Theme(), width: 0, options: []sparkline.Option{sparkline.WithValues(traffic()...), sparkline.WithSeries(2)}},
		{name: "flat", theme: tuitest.Theme(), width: 12, options: []sparkline.Option{sparkline.WithValues(5, 5, 5, 5)}},
		{name: "zeros", theme: tuitest.Theme(), width: 12, options: []sparkline.Option{sparkline.WithValues(0, 0, 0, 0)}},
		{name: "empty", theme: tuitest.Theme(), width: 12, options: nil},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 0, options: []sparkline.Option{sparkline.WithValues(traffic()...)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := sparkline.New(tc.theme, tc.options...).Render(tc.width)

			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)

			if tc.width > 0 {
				componenttest.AssertRectangular(t, rendered, tc.width)
			}

			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	for _, width := range componenttest.Widths() {
		componenttest.AssertRectangular(t, sparkline.New(tuitest.Theme(), sparkline.WithValues(traffic()...)).Render(width), width)
		componenttest.AssertRectangular(t, sparkline.New(tuitest.Theme()).Render(width), width)
	}
}
