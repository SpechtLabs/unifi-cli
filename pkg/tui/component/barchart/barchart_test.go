package barchart_test

import (
	"math"
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/barchart"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// clients returns the top clients by traffic.
func clients() []barchart.Bar {
	return []barchart.Bar{
		{Label: "Cedi's MacBook Pro", Value: 847.3, Text: "847 GB"},
		{Label: "nas", Value: 412, Text: "412 GB"},
		{Label: "Living Room Apple TV", Value: 96.5, Text: "96.5 GB"},
		{Label: "リビングのテレビ", Value: 12, Text: "12 GB"},
		{Label: "doorbell", Value: 0.2, Text: "204 MB", Tone: theme.ToneWarning},
		{Label: "printer", Value: 0, Text: "0 B"},
	}
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		options []barchart.Option
	}{
		{name: "default", theme: tuitest.Theme(), width: 0, options: []barchart.Option{barchart.WithBars(clients()...)}},
		{name: "wide", theme: tuitest.Theme(), width: 72, options: []barchart.Option{barchart.WithBars(clients()...), barchart.WithSeriesColors(true)}},
		{name: "narrow", theme: tuitest.Theme(), width: 36, options: []barchart.Option{barchart.WithBars(clients()...)}},
		{name: "no-bar", theme: tuitest.Theme(), width: 18, options: []barchart.Option{barchart.WithBars(clients()...)}},
		{name: "limit", theme: tuitest.Theme(), width: 48, options: []barchart.Option{barchart.WithBars(clients()...), barchart.WithLimit(3)}},
		{name: "fixed-max", theme: tuitest.Theme(), width: 48, options: []barchart.Option{barchart.WithBars(clients()...), barchart.WithMax(2000)}},
		{name: "empty", theme: tuitest.Theme(), width: 48, options: []barchart.Option{barchart.WithEmptyMessage("No traffic yet.")}},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 56, options: []barchart.Option{barchart.WithBars(clients()...)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := barchart.New(tc.theme, tc.options...).Render(tc.width)

			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	for _, width := range componenttest.Widths() {
		componenttest.AssertFits(t, barchart.New(tuitest.Theme(), barchart.WithBars(clients()...)).Render(width), width)
		componenttest.AssertFits(t, barchart.New(tuitest.Theme(), barchart.WithEmptyMessage("No traffic yet.")).Render(width), width)
	}
}

func TestASmallValueFillsOneCell(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		value float64
		want  int
	}{
		{name: "a trace next to a giant", value: 0.2, want: 1},
		{name: "zero", value: 0, want: 0},
		{name: "negative", value: -3, want: 0},
		{name: "not a number", value: math.NaN(), want: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := tuitest.Strip(barchart.New(tuitest.ASCIITheme(), barchart.WithBars(
				barchart.Bar{Label: "giant", Value: 1000, Text: "1 TB"},
				barchart.Bar{Label: "small", Value: tc.value, Text: "x"},
			)).Render(40))

			lines := strings.Split(rendered, "\n")
			if got := strings.Count(lines[len(lines)-1], "#"); got != tc.want {
				t.Errorf("the small bar fills %d cells, want %d:\n%s", got, tc.want, rendered)
			}
		})
	}
}
