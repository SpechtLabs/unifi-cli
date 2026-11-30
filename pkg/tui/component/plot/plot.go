// Package plot holds the sampling and scaling helpers the chart components
// (sparkline, graph, barchart, gauge, heatmap) share.
package plot

import "math"

// Resample returns values stretched or squeezed to exactly count points.
// Squeezing averages the values that fall into one point, so short spikes
// stay visible as a raised mean; stretching repeats the nearest value. Empty
// input or a count of zero or less yields nil.
func Resample(values []float64, count int) []float64 {
	if len(values) == 0 || count <= 0 {
		return nil
	}

	resampled := make([]float64, count)

	for index := range resampled {
		start := index * len(values) / count
		end := max((index+1)*len(values)/count, start+1)
		end = min(end, len(values))

		resampled[index] = Mean(values[start:end])
	}

	return resampled
}

// Mean returns the average of the finite values, or zero when there are
// none.
func Mean(values []float64) float64 {
	sum, count := 0.0, 0

	for _, value := range values {
		if finite(value) {
			sum += value
			count++
		}
	}

	if count == 0 {
		return 0
	}

	return sum / float64(count)
}

// Bounds returns the smallest and the largest finite value. Without finite
// values both are zero.
func Bounds(values []float64) (lowest, highest float64) {
	first := true

	for _, value := range values {
		if !finite(value) {
			continue
		}

		if first {
			lowest, highest, first = value, value, false

			continue
		}

		lowest, highest = math.Min(lowest, value), math.Max(highest, value)
	}

	return lowest, highest
}

// Ratio maps value from the range lowest..highest onto 0..1, clamped. A
// degenerate range or a value that is not finite maps to zero.
func Ratio(value, lowest, highest float64) float64 {
	if !finite(value) || highest <= lowest {
		return 0
	}

	return math.Min(1, math.Max(0, (value-lowest)/(highest-lowest)))
}

// Level maps a 0..1 ratio onto one of levels steps, 0..levels-1.
func Level(ratio float64, levels int) int {
	if levels <= 1 {
		return 0
	}

	return min(levels-1, max(0, int(math.Round(ratio*float64(levels-1)))))
}

// Cells returns how many of width cells a 0..1 ratio fills, rounded to the
// nearest cell.
func Cells(ratio float64, width int) int {
	if width <= 0 {
		return 0
	}

	return min(width, max(0, int(math.Round(ratio*float64(width)))))
}

// finite reports whether value is neither NaN nor infinite.
func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
