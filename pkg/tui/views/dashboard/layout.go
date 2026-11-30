package dashboard

import (
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/panel"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widgets"
)

// The widths at which the layout changes: from wideWidth up rows are laid
// out as configured, from mediumWidth up they wrap into two columns, and
// below a single column remains.
const (
	wideWidth   = 100
	mediumWidth = 60
)

// mediumColumns is the number of widgets per line between the breakpoints.
const mediumColumns = 2

// panelGap is the number of cells between two panels of a line.
const panelGap = 1

// frameLines is the number of lines a panel's border adds to its body.
const frameLines = 2

// slot is one widget placed on the screen.
type slot struct {
	index  int
	config config.Widget
	width  int
}

// band is one line of panels: the widgets of a configured row, or a part of
// it when the row wraps.
type band struct {
	slots  []slot
	height int
	grows  bool
}

// Grid draws the configured widgets at exactly width cells per line. The
// widget at the focus index, counted in reading order, is highlighted;
// NoFocus highlights none. A positive height hands spare lines to the rows
// with graphs; rows are never shrunk, so the grid may be taller than height.
func Grid(dashboardTheme theme.Theme, snapshot dashboard.Snapshot, layoutConfig config.Dashboard, width, height, focus int) string {
	if width <= 0 {
		return ""
	}

	bands := plan(snapshot, layoutConfig, width, height)
	lines := make([]string, 0, len(bands))

	for _, line := range bands {
		panels := make([]string, 0, len(line.slots))
		widths := make([]int, 0, len(line.slots))

		for _, placed := range line.slots {
			panels = append(panels, Panel(dashboardTheme, snapshot, placed.config, placed.width, line.height, placed.index == focus))
			widths = append(widths, placed.width)
		}

		lines = append(lines, layout.Columns(width, panelGap, widths, panels...))
	}

	return strings.Join(lines, "\n")
}

// Bounds returns the first line and the line after the last of the widget
// at index within the grid Grid draws, so a caller can scroll it into view.
// An index out of range yields 0, 0.
func Bounds(snapshot dashboard.Snapshot, layoutConfig config.Dashboard, width, height, index int) (top, bottom int) {
	offset := 0

	for _, line := range plan(snapshot, layoutConfig, width, height) {
		for _, placed := range line.slots {
			if placed.index == index {
				return offset, offset + line.height
			}
		}

		offset += line.height
	}

	return 0, 0
}

// columnsFor returns how many widgets share a line at a width.
func columnsFor(width, configured int) int {
	switch {
	case width >= wideWidth:
		return max(1, configured)
	case width >= mediumWidth:
		return min(mediumColumns, max(1, configured))
	}

	return 1
}

// plan turns the configuration into bands: it wraps rows to the width,
// divides each line by the widgets' spans, and settles the heights.
func plan(snapshot dashboard.Snapshot, layoutConfig config.Dashboard, width, height int) []band {
	bands := []band{}
	index := 0

	for _, row := range layoutConfig.Rows {
		columns := columnsFor(width, len(row.Widgets))

		for start := 0; start < len(row.Widgets); start += columns {
			chunk := row.Widgets[start:min(len(row.Widgets), start+columns)]
			bands = append(bands, planBand(snapshot, chunk, row.Height, width, index))
			index += len(chunk)
		}
	}

	distribute(bands, height)

	return bands
}

// planBand places the widgets of one line and computes the line's height:
// the configured one, else the tallest preference among its widgets.
func planBand(snapshot dashboard.Snapshot, chunk []config.Widget, configuredHeight, width, firstIndex int) band {
	spans := make([]int, 0, len(chunk))
	for _, widgetConfig := range chunk {
		spans = append(spans, widgetConfig.Span)
	}

	widths := layout.Split(width, panelGap, spans)
	line := band{slots: make([]slot, 0, len(chunk))}
	frame := panel.New(theme.Theme{})

	for position, widgetConfig := range chunk {
		line.slots = append(line.slots, slot{index: firstIndex + position, config: widgetConfig, width: widths[position]})

		implementation, known := widgets.Lookup(widgetConfig.Type)
		if !known {
			line.height = max(line.height, unknownHeight(widgetConfig.Type, widths[position]))
			continue
		}

		line.grows = line.grows || implementation.Grows()
		line.height = max(line.height, implementation.Height(snapshot, frame.InnerWidth(widths[position]), widget.Options(widgetConfig.Options))+frameLines)
	}

	if configuredHeight > frameLines {
		line.height = configuredHeight
	}

	return line
}

// distribute hands the lines a screen of the given height has to spare to
// the bands with widgets that grow, evenly, the remainder to the first.
func distribute(bands []band, height int) {
	total, growing := 0, 0

	for _, line := range bands {
		total += line.height

		if line.grows {
			growing++
		}
	}

	spare := height - total
	if height <= 0 || spare <= 0 || growing == 0 {
		return
	}

	share, remainder := spare/growing, spare%growing

	for index := range bands {
		if !bands[index].grows {
			continue
		}

		bands[index].height += share

		if remainder > 0 {
			bands[index].height++
			remainder--
		}
	}
}
