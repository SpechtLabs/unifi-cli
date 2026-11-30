package heatmap_test

import (
	"math"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/heatmap"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// airView returns the channel utilization of three access points.
func airView() []heatmap.Option {
	return []heatmap.Option{
		heatmap.WithColumns("1", "6", "11", "36", "44", "149", "157"),
		heatmap.WithRows(
			heatmap.Row{Label: "Living Room", Values: []float64{12, 64, 88, 5, 31, 0, 100}},
			heatmap.Row{Label: "Office", Values: []float64{45, 20, 97, 0, 55, 76, math.NaN()}},
			heatmap.Row{Label: "ガレージ", Values: []float64{3, 28, 51}},
		),
	}
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		options []heatmap.Option
	}{
		{name: "default", theme: tuitest.Theme(), width: 0, options: airView()},
		{name: "legend", theme: tuitest.Theme(), width: 0, options: append(airView(), heatmap.WithLegend(true))},
		{name: "wide-cells", theme: tuitest.Theme(), width: 0, options: append(airView(), heatmap.WithCellWidth(5))},
		{name: "narrow", theme: tuitest.Theme(), width: 24, options: append(airView(), heatmap.WithLegend(true))},
		{name: "no-columns", theme: tuitest.Theme(), width: 0, options: []heatmap.Option{
			heatmap.WithRows(heatmap.Row{Label: "2.4 GHz", Values: []float64{10, 40, 70, 95}}, heatmap.Row{Label: "5 GHz", Values: []float64{0, 15, 30, 60}}),
		}},
		{name: "texts", theme: tuitest.Theme(), width: 0, options: []heatmap.Option{
			heatmap.WithColumns("2.4 GHz", "5 GHz", "6 GHz"),
			heatmap.WithRows(
				heatmap.Row{Label: "Living Room", Values: []float64{34, 58, 12}, Texts: []string{"6", "44", "37"}},
				heatmap.Row{Label: "Office", Values: []float64{22, 0, 81}, Texts: []string{"1", "149", "69"}},
				heatmap.Row{Label: "Garage", Values: []float64{41, math.NaN()}, Texts: []string{"11", "100"}},
			),
		}},
		{name: "empty", theme: tuitest.Theme(), width: 40, options: []heatmap.Option{heatmap.WithEmptyMessage("No access points.")}},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 0, options: append(airView(), heatmap.WithLegend(true))},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := heatmap.New(tc.theme, tc.options...).Render(tc.width)

			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	for _, width := range componenttest.Widths() {
		componenttest.AssertFits(t, heatmap.New(tuitest.Theme(), append(airView(), heatmap.WithLegend(true))...).Render(width), width)
		componenttest.AssertFits(t, heatmap.New(tuitest.Theme(), heatmap.WithEmptyMessage("No access points.")).Render(width), width)
	}
}
