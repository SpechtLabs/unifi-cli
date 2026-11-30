package themes

import (
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/barchart"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/gauge"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/graph"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/header"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/panel"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/sparkline"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	devicesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/devices"
)

// The geometry of the preview.
const (
	// fallbackWidth is the width the preview renders at when the output is
	// not a terminal.
	fallbackWidth = 100

	// maxShowcaseWidth caps one showcase, so a very wide terminal does not
	// stretch it into mostly blank space.
	maxShowcaseWidth = 96

	// sideBySideWidth is the terminal width from which the dark and the
	// light showcase fit next to each other.
	sideBySideWidth = 132

	// minShowcaseWidth is the narrowest a showcase is drawn.
	minShowcaseWidth = 30

	// twoColumnWidth is the inner width from which panels sit in two
	// columns.
	twoColumnWidth = 60

	// wideTableWidth is the inner width from which the device table shows
	// its model column.
	wideTableWidth = 56

	// cardWidth is the minimum width of one theme in the gallery.
	cardWidth = 44

	// marginX and marginY are the blank cells around a showcase.
	marginX = 2
	marginY = 1

	// columnGap separates blocks placed next to each other.
	columnGap = 2

	// graphHeight is the height of the traffic graph.
	graphHeight = 6

	// gaugeLabelWidth aligns the stacked gauges.
	gaugeLabelWidth = 6
)

// Variants is one theme resolved for both color schemes.
type Variants struct {
	// Name is the theme's name.
	Name string

	// Description is the theme's one-line description.
	Description string

	// Dark is the theme for dark terminals.
	Dark theme.Theme

	// Light is the theme for light terminals.
	Light theme.Theme
}

// Preview renders the showcase of a theme in both schemes, each on its own
// background: side by side when the terminal is wide enough, stacked
// otherwise. A width of zero or less renders at a fixed fallback width.
func Preview(variants Variants, width int) string {
	if width <= 0 {
		width = fallbackWidth
	}

	if width >= sideBySideWidth {
		column := min(maxShowcaseWidth, (width-columnGap)/2)

		return layout.Columns(2*column+columnGap, columnGap, nil,
			Showcase(variants.Dark, variants.Description, column),
			Showcase(variants.Light, variants.Description, column),
		)
	}

	column := min(maxShowcaseWidth, width)

	return layout.Rows(1,
		Showcase(variants.Dark, variants.Description, column),
		Showcase(variants.Light, variants.Description, column),
	)
}

// Showcase renders real components in one theme on the theme's background,
// exactly width cells wide.
func Showcase(showTheme theme.Theme, description string, width int) string {
	width = max(minShowcaseWidth, width)
	inner := width - 2*marginX

	blocks := []string{
		header.New(showTheme,
			header.WithContext("home"),
			header.WithSite("Default"),
			header.WithItems(
				header.Item{Text: "9.4.19"},
				header.Item{Text: "Online", Tone: theme.ToneSuccess},
			),
		).Render(inner),
		heading(showTheme, description, inner),
		devices(showTheme, inner),
		states(showTheme, inner),
		panels(showTheme, inner),
		swatches(showTheme, inner),
		notice.Success(showTheme, "Port 4 of Core Switch now delivers PoE.", "Undo with `unifi ports set \"Core Switch\" 4 --poe off`.").Render(inner),
	}

	return paint(pad(layout.Rows(1, blocks...), width, marginX, marginY), width, showTheme.Colors.Background)
}

// devices lists the sample devices. The model column is dropped when the
// showcase is too narrow for it.
func devices(showTheme theme.Theme, width int) string {
	wide := width >= wideTableWidth

	columns := []table.Column{{Header: "Device", Flex: true}}
	if wide {
		columns = append(columns, table.Column{Header: "Model", Flex: true})
	}

	columns = append(columns,
		table.Column{Header: "State"},
		table.Column{Header: "Clients", Align: table.Right},
		table.Column{Header: "Uptime", Align: table.Right},
	)

	return table.New(showTheme,
		table.WithColumns(columns...),
		table.WithRows(sampleRows(wide)...),
	).Render(width)
}

// heading names the theme and its scheme.
func heading(showTheme theme.Theme, description string, width int) string {
	title := layout.Flow(width, columnGap,
		showTheme.Title().Render(showTheme.Name),
		status.Badge(showTheme, string(showTheme.Scheme), theme.TonePrimary),
	)

	if description == "" {
		return title
	}

	lines := format.Wrap(description, width)
	for index, line := range lines {
		lines[index] = showTheme.Style(theme.ToneMuted).Render(line)
	}

	return layout.Rows(0, title, strings.Join(lines, "\n"))
}

// states shows the status marks and badges of every state tone.
func states(showTheme theme.Theme, width int) string {
	return layout.Flow(width, columnGap,
		deviceState(showTheme, api.DeviceOnline),
		deviceState(showTheme, api.DeviceUpdating),
		deviceState(showTheme, api.DeviceOffline),
		deviceState(showTheme, api.DevicePendingAdoption),
		status.Text(showTheme, "Disabled", theme.ToneMuted),
		status.Badge(showTheme, "PoE", theme.ToneSecondary),
		status.Badge(showTheme, "Guest", theme.ToneWarning),
	)
}

// deviceState shows a device state the way the device table does: the same
// word, the same tone and with it the same mark.
func deviceState(showTheme theme.Theme, state api.DeviceState) string {
	return status.Text(showTheme, devicesview.StateWord(state), devicesview.StateTone(state))
}

// panels shows the charts: traffic and gauges, top clients and latency.
func panels(showTheme theme.Theme, width int) string {
	if width < twoColumnWidth {
		return layout.Rows(1,
			trafficPanel(showTheme, width),
			systemPanel(showTheme, width),
			usagePanel(showTheme, width),
		)
	}

	columns := layout.Split(width, columnGap, []int{3, 2})
	left := layout.Rows(1, trafficPanel(showTheme, columns[0]), usagePanel(showTheme, columns[0]))
	right := systemPanel(showTheme, columns[1])

	return layout.Columns(width, columnGap, []int{3, 2}, left, right)
}

// trafficPanel plots the sample throughput.
func trafficPanel(showTheme theme.Theme, width int) string {
	frame := panel.New(showTheme, panel.WithTitle("Traffic"), panel.WithSubtitle("3d"))

	body := graph.New(showTheme,
		graph.WithValues(sampleTraffic()...),
		graph.WithMirror(sampleUpload()...),
		graph.WithMirrorSeries(1),
	).Render(frame.InnerWidth(width), graphHeight)

	return panel.New(showTheme, panel.WithTitle("Traffic"), panel.WithSubtitle("3d"), panel.WithBody(body)).Render(width, 0)
}

// usagePanel charts the sample top clients in the series colors.
func usagePanel(showTheme theme.Theme, width int) string {
	frame := panel.New(showTheme, panel.WithTitle("Top clients"))

	body := barchart.New(showTheme,
		barchart.WithBars(sampleUsage()...),
		barchart.WithSeriesColors(true),
	).Render(frame.InnerWidth(width))

	return panel.New(showTheme, panel.WithTitle("Top clients"), panel.WithBody(body)).Render(width, 0)
}

// systemPanel stacks gauges at every threshold and a latency sparkline.
func systemPanel(showTheme theme.Theme, width int) string {
	frame := panel.New(showTheme, panel.WithTitle("System"))
	inner := frame.InnerWidth(width)

	meter := func(label string, percent float64) string {
		return gauge.New(showTheme,
			gauge.WithLabel(label),
			gauge.WithLabelWidth(gaugeLabelWidth),
			gauge.WithPercent(percent),
		).Render(inner)
	}

	latencyLabel := showTheme.Style(theme.ToneMuted).Render(format.PadRight("Ping", gaugeLabelWidth+columnGap))
	latency := latencyLabel + sparkline.New(showTheme,
		sparkline.WithValues(sampleLatency()...),
		sparkline.WithTone(theme.ToneSecondary),
	).Render(max(1, inner-gaugeLabelWidth-columnGap))

	body := layout.Rows(1,
		layout.Rows(0, meter("CPU", 34), meter("Memory", 76), meter("Disk", 93)),
		latency,
		layout.Rows(0,
			status.Text(showTheme, "WAN healthy", theme.ToneSuccess),
			status.Text(showTheme, "1 update available", theme.ToneInfo),
		),
	)

	return panel.New(showTheme, panel.WithTitle("System"), panel.WithBody(body)).Render(width, 0)
}

// swatches names every tone in its color and shows the series palette.
func swatches(showTheme theme.Theme, width int) string {
	tones := []theme.Tone{
		theme.ToneText, theme.ToneMuted, theme.ToneSubtle, theme.TonePrimary, theme.ToneSecondary,
		theme.ToneSuccess, theme.ToneWarning, theme.ToneDanger, theme.ToneInfo,
	}

	names := make([]string, 0, len(tones))
	for _, tone := range tones {
		names = append(names, showTheme.Style(tone).Render(string(tone)))
	}

	return layout.Rows(0, layout.Flow(width, columnGap, names...), series(showTheme))
}

// series draws one block per series color.
func series(showTheme theme.Theme) string {
	var blocks strings.Builder

	for index := range len(showTheme.Colors.Series) {
		blocks.WriteString(showTheme.Style(theme.ToneText).Foreground(showTheme.SeriesColor(index)).
			Render(strings.Repeat(showTheme.Glyphs.BarFull, 3)))
	}

	return blocks.String()
}

// Gallery previews several themes compactly, as a grid of cards. Each card
// shows the theme in the given scheme on its own background.
func Gallery(variants []Variants, scheme theme.Scheme, width int) string {
	if width <= 0 {
		width = fallbackWidth
	}

	columns := layout.GridColumns(width, columnGap, cardWidth, len(variants))
	cell := layout.CellWidth(width, columnGap, columns)
	cards := make([]string, 0, len(variants))

	for _, variant := range variants {
		cardTheme := variant.Dark
		if scheme == theme.Light {
			cardTheme = variant.Light
		}

		cards = append(cards, card(cardTheme, cell))
	}

	return layout.Grid(width, columnGap, columns, cards...)
}

// card is the compact preview of one theme.
func card(cardTheme theme.Theme, width int) string {
	inner := max(1, width-2*marginX)

	title := layout.Flow(inner, columnGap,
		cardTheme.Title().Render(cardTheme.Name),
		status.Text(cardTheme, "Online", theme.ToneSuccess),
		status.Text(cardTheme, "Offline", theme.ToneDanger),
	)

	tones := layout.Flow(inner, 1,
		cardTheme.Style(theme.TonePrimary).Render("primary"),
		cardTheme.Style(theme.ToneSecondary).Render("secondary"),
		cardTheme.Style(theme.ToneWarning).Render("warning"),
		cardTheme.Style(theme.ToneInfo).Render("info"),
		cardTheme.Style(theme.ToneMuted).Render("muted"),
	)

	body := layout.Rows(0,
		title,
		tones,
		gauge.New(cardTheme, gauge.WithLabel("Memory"), gauge.WithPercent(76)).Render(inner),
		sparkline.New(cardTheme, sparkline.WithValues(sampleTraffic()...)).Render(inner),
		series(cardTheme),
	)

	return paint(pad(body, width, marginX, marginY), width, cardTheme.Colors.Background)
}
