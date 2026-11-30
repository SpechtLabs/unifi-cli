package components

import (
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/graph"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// traffic shows download above and upload below a shared baseline, in the
// manner of btop's network graph.
type traffic struct{}

// The values of the traffic widget's "range" option.
const (
	rangeDay  = "24h"
	rangeLive = "live"
)

// footerMargin is the number of cells of a panel's bottom border a footer
// cannot use.
const footerMargin = 2

// timeAxisMinHeight is the body height from which the graph gets a time
// axis under it.
const timeAxisMinHeight = 7

// trafficSeries is what the traffic graph draws.
type trafficSeries struct {
	download []float64
	upload   []float64
	live     bool
}

func (traffic) Type() string { return "traffic" }

func (traffic) Sources() []dashboard.Part { return []dashboard.Part{dashboard.PartStats} }

func (traffic) Title() string { return "Traffic" }
func (traffic) Grows() bool   { return true }
func (traffic) Listing() bool { return false }

func (traffic) Description() string {
	return "Mirrored area graph of the site's throughput: download above, upload below the baseline"
}

func (traffic) Settings() []widget.Setting {
	return []widget.Setting{
		{Name: "range", Description: "24h for the controller's history, live for the samples since the dashboard opened", Default: rangeDay},
	}
}

func (traffic) Height(_ dashboard.Snapshot, _ int, _ widget.Options) int { return 10 }

func (traffic) Frame(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width int, options widget.Options) widget.Frame {
	series := trafficData(snapshot, options)
	if len(series.download) == 0 {
		return widget.Frame{}
	}

	glyphs := widgetTheme.Glyphs
	peaks := "peak " + downUp(glyphs, peak(series.download), peak(series.upload))
	frame := widget.Frame{
		Subtitle: "last 24h",
		Footer:   peaks + " " + glyphs.Separator + " avg " + downUp(glyphs, mean(series.download), mean(series.upload)),
	}

	if format.Width(frame.Footer) > width-footerMargin {
		frame.Footer = peaks
	}

	if series.live {
		frame.Subtitle = "live"
	}

	return frame
}

func (traffic) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, options widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartStats); failed != "" {
		return failed
	}

	series := trafficData(snapshot, options)
	if len(series.download) == 0 {
		return hint(widgetTheme, width, "The controller reports no traffic history yet.")
	}

	glyphs := widgetTheme.Glyphs
	down, up := float64(0), float64(0)

	for _, wan := range snapshot.Stats.WANs {
		down += float64(wan.RxRateBps)
		up += float64(wan.TxRateBps)
	}

	legend := seriesStyle(widgetTheme, 0).Render(glyphs.ArrowDown+" Download ") + widgetTheme.Strong().Render(rate(down)) +
		"   " + seriesStyle(widgetTheme, 1).Render(glyphs.ArrowUp+" Upload ") + widgetTheme.Strong().Render(rate(up))
	legend = format.Truncate(legend, width, glyphs.Ellipsis)

	if height < 3 {
		return legend
	}

	plotHeight := height - 1
	withTimeAxis := height >= timeAxisMinHeight && !series.live

	if withTimeAxis {
		plotHeight--
	}

	chart := graph.New(widgetTheme,
		graph.WithValues(series.download...),
		graph.WithMirror(series.upload...),
		graph.WithAxis(true),
		graph.WithLabelFormatter(rate),
	)

	lines := []string{legend, chart.Render(width, plotHeight)}

	if withTimeAxis {
		lines = append(lines, timeAxis(widgetTheme, width, chart.Width(width, plotHeight), "24h ago", "12h ago", "now"))
	}

	return strings.Join(lines, "\n")
}

// trafficData selects the series: the live samples when asked for and
// recorded, else the controller's history.
func trafficData(snapshot dashboard.Snapshot, options widget.Options) trafficSeries {
	if options.String("range", rangeDay) == rangeLive && len(snapshot.Live) > 1 {
		series := trafficSeries{live: true}

		for _, sample := range snapshot.Live {
			series.download = append(series.download, sample.DownloadBps)
			series.upload = append(series.upload, sample.UploadBps)
		}

		return series
	}

	return trafficSeries{download: values(snapshot.Stats.Download), upload: values(snapshot.Stats.Upload)}
}

// timeAxis renders the line under a graph that names the left edge, the
// middle and the right edge of its plot, which is plotWidth cells wide and
// set flush right in width.
func timeAxis(widgetTheme theme.Theme, width, plotWidth int, left, middle, right string) string {
	if plotWidth < format.Width(left)+format.Width(middle)+format.Width(right)+4 {
		middle = ""
	}

	if plotWidth < format.Width(left)+format.Width(right)+2 {
		return ""
	}

	half := plotWidth / 2
	leftHalf := format.PadRight(left, half-format.Width(middle)/2) + middle
	line := format.PadRight(leftHalf, plotWidth-format.Width(right)) + right

	return strings.Repeat(" ", max(0, width-plotWidth)) + widgetTheme.Style(theme.ToneSubtle).Render(line)
}
