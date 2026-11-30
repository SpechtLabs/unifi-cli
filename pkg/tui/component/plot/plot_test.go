package plot_test

import (
	"math"
	"slices"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/plot"
)

func TestResample(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		values []float64
		count  int
		want   []float64
	}{
		{name: "empty", values: nil, count: 4, want: nil},
		{name: "zero count", values: []float64{1, 2}, count: 0, want: nil},
		{name: "same length", values: []float64{1, 2, 3}, count: 3, want: []float64{1, 2, 3}},
		{name: "squeeze averages", values: []float64{1, 3, 5, 7}, count: 2, want: []float64{2, 6}},
		{name: "stretch repeats", values: []float64{1, 2}, count: 4, want: []float64{1, 1, 2, 2}},
		{name: "not a number is skipped", values: []float64{math.NaN(), 4}, count: 1, want: []float64{4}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := plot.Resample(tc.values, tc.count); !slices.Equal(got, tc.want) {
				t.Errorf("Resample(%v, %d) = %v, want %v", tc.values, tc.count, got, tc.want)
			}
		})
	}
}

func TestBounds(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		values      []float64
		wantLowest  float64
		wantHighest float64
	}{
		{name: "empty", values: nil},
		{name: "mixed", values: []float64{3, -1, 7}, wantLowest: -1, wantHighest: 7},
		{name: "skips infinities", values: []float64{math.Inf(1), 2, math.NaN(), 5}, wantLowest: 2, wantHighest: 5},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			lowest, highest := plot.Bounds(tc.values)
			if lowest != tc.wantLowest || highest != tc.wantHighest {
				t.Errorf("Bounds(%v) = %v, %v, want %v, %v", tc.values, lowest, highest, tc.wantLowest, tc.wantHighest)
			}
		})
	}
}

func TestScaling(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		got  float64
		want float64
	}{
		{name: "ratio middle", got: plot.Ratio(5, 0, 10), want: 0.5},
		{name: "ratio clamps high", got: plot.Ratio(15, 0, 10), want: 1},
		{name: "ratio clamps low", got: plot.Ratio(-5, 0, 10), want: 0},
		{name: "ratio degenerate range", got: plot.Ratio(5, 3, 3), want: 0},
		{name: "ratio not a number", got: plot.Ratio(math.NaN(), 0, 10), want: 0},
		{name: "level lowest", got: float64(plot.Level(0, 8)), want: 0},
		{name: "level highest", got: float64(plot.Level(1, 8)), want: 7},
		{name: "level single", got: float64(plot.Level(1, 1)), want: 0},
		{name: "cells half", got: float64(plot.Cells(0.5, 10)), want: 5},
		{name: "cells clamps", got: float64(plot.Cells(2, 10)), want: 10},
		{name: "cells no width", got: float64(plot.Cells(0.5, 0)), want: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if tc.got != tc.want {
				t.Errorf("got %v, want %v", tc.got, tc.want)
			}
		})
	}
}

func TestMean(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		values []float64
		want   float64
	}{
		{name: "empty", want: 0},
		{name: "one", values: []float64{4}, want: 4},
		{name: "several", values: []float64{1, 2, 6}, want: 3},
		{name: "values that are not finite are skipped", values: []float64{2, math.NaN(), 4, math.Inf(1)}, want: 3},
		{name: "nothing finite", values: []float64{math.NaN()}, want: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := plot.Mean(tc.values); got != tc.want {
				t.Errorf("Mean(%v) = %v, want %v", tc.values, got, tc.want)
			}
		})
	}
}
