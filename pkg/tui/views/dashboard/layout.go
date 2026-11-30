package dashboard

import (
	"slices"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/panel"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/components"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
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

// minPanelHeight is the least height a row shrinks to on a short screen:
// the frame and four body lines.
const minPanelHeight = 6

// slot is one widget placed on the screen.
type slot struct {
	index  int
	config config.Widget
	width  int
}

// band is one line of panels: the widgets of a configured row, or a part of
// it when the row wraps.
type band struct {
	slots     []slot
	height    int
	preferred int
	grows     bool
	fixed     bool
}

// Page tells which rows of panels a screen shows when the layout is taller
// than the screen.
type Page struct {
	// First is the index of the first row shown.
	First int

	// Last is the index of the last row shown.
	Last int

	// Rows is the number of rows the layout has at this width.
	Rows int
}

// Above reports whether rows are hidden above the page.
func (page Page) Above() bool {
	return page.First > 0
}

// Below reports whether rows are hidden below the page.
func (page Page) Below() bool {
	return page.Last < page.Rows-1
}

// Arrangement is a layout planned for one snapshot at one width: the rows
// of panels with the heights their widgets prefer. Planning asks every
// widget for its height, so the interactive model plans once per change of
// data or width and then derives everything else (pages, rows, the drawing)
// from the arrangement. The zero value is an empty arrangement.
type Arrangement struct {
	bands []band
	width int
}

// Arrange plans a layout for a snapshot at a width.
func Arrange(snapshot dashboard.Snapshot, layoutConfig config.Dashboard, width int) Arrangement {
	if width <= 0 {
		return Arrangement{}
	}

	return Arrangement{bands: plan(snapshot, layoutConfig, width), width: width}
}

// copied returns the bands for a computation that changes their heights.
func (arrangement Arrangement) copied() []band {
	return slices.Clone(arrangement.bands)
}

// PageAt returns the rows a screen of the given height shows when it
// starts at the row first. See Screen for how the rows are chosen.
func (arrangement Arrangement) PageAt(height, first int) Page {
	if height <= 0 {
		return Page{}
	}

	_, page := window(arrangement.copied(), height, first)

	return page
}

// RowOf returns the index of the row that holds the widget at index, or 0
// when the index is out of range.
func (arrangement Arrangement) RowOf(index int) int {
	for row, line := range arrangement.bands {
		for _, placed := range line.slots {
			if placed.index == index {
				return row
			}
		}
	}

	return 0
}

// FirstIn returns the index of the first widget of a row, or 0 when the
// row is out of range.
func (arrangement Arrangement) FirstIn(row int) int {
	if row < 0 || row >= len(arrangement.bands) || len(arrangement.bands[row].slots) == 0 {
		return 0
	}

	return arrangement.bands[row].slots[0].index
}

// Screen draws the rows that fit a screen of the given height, starting at
// the row with index first, and tells which rows those are. Rows shrink
// before any is left out, a row is never drawn in part, and the rows shown
// share the lines the screen has to spare. A first row out of range is
// clamped, and the page is extended upward when the rows after first leave
// room. Panels are taken from the memo where it remembers them; a nil memo
// draws everything anew.
func (arrangement Arrangement) Screen(memo *Memo, dashboardTheme theme.Theme, snapshot dashboard.Snapshot, height, focus, first int) (string, Page) {
	if arrangement.width <= 0 || height <= 0 {
		return "", Page{}
	}

	bands, page := window(arrangement.copied(), height, first)

	return draw(memo, dashboardTheme, snapshot, bands, arrangement.width, focus), page
}

// Grid draws the configured widgets at exactly width cells per line. The
// widget at the focus index, counted in reading order, is highlighted;
// NoFocus highlights none. A positive height hands spare lines to the rows
// with graphs, or shrinks the rows without a configured height when the
// layout is taller; the grid may still be taller than height. Use Screen to
// draw only the rows that fit.
func Grid(dashboardTheme theme.Theme, snapshot dashboard.Snapshot, layoutConfig config.Dashboard, width, height, focus int) string {
	if width <= 0 {
		return ""
	}

	return draw(nil, dashboardTheme, snapshot, fit(plan(snapshot, layoutConfig, width), height), width, focus)
}

// Screen draws one screen of a layout. It is Arrangement.Screen for callers
// that draw a layout once.
func Screen(dashboardTheme theme.Theme, snapshot dashboard.Snapshot, layoutConfig config.Dashboard, width, height, focus, first int) (string, Page) {
	return Arrange(snapshot, layoutConfig, width).Screen(nil, dashboardTheme, snapshot, height, focus, first)
}

// Bounds returns the first line and the line after the last of the widget
// at index within the grid Grid draws. An index out of range yields 0, 0.
func Bounds(snapshot dashboard.Snapshot, layoutConfig config.Dashboard, width, height, index int) (top, bottom int) {
	offset := 0

	for _, line := range fit(plan(snapshot, layoutConfig, width), height) {
		for _, placed := range line.slots {
			if placed.index == index {
				return offset, offset + line.height
			}
		}

		offset += line.height
	}

	return 0, 0
}

// draw renders bands beneath each other.
func draw(memo *Memo, dashboardTheme theme.Theme, snapshot dashboard.Snapshot, bands []band, width, focus int) string {
	lines := make([]string, 0, len(bands))

	for _, line := range bands {
		panels := make([]string, 0, len(line.slots))
		widths := make([]int, 0, len(line.slots))

		for _, placed := range line.slots {
			panels = append(panels, memo.panel(dashboardTheme, snapshot, placed, line.height, placed.index == focus))
			widths = append(widths, placed.width)
		}

		lines = append(lines, layout.Columns(width, panelGap, widths, panels...))
	}

	return strings.Join(lines, "\n")
}

// fit settles the heights of all bands for a screen: shrunk when they are
// taller than it, grown when it has lines to spare. A height of zero or
// less keeps the preferred heights.
func fit(bands []band, height int) []band {
	if height <= 0 {
		return bands
	}

	shrink(bands, height)
	distribute(bands, height)

	return bands
}

// shrink takes lines from the tallest bands without a configured height,
// one at a time, until the bands fit the height or none can give more.
func shrink(bands []band, height int) {
	total := 0
	for _, line := range bands {
		total += line.height
	}

	for total > height {
		tallest := -1

		for index, line := range bands {
			if !line.fixed && line.height > minPanelHeight && (tallest < 0 || line.height > bands[tallest].height) {
				tallest = index
			}
		}

		if tallest < 0 {
			return
		}

		bands[tallest].height--
		total--
	}
}

// restore hands spare lines back to the bands that were shrunk, the one
// furthest below its preferred height first, until every band has its
// preferred height or the lines run out.
func restore(bands []band, height int) {
	spare := height
	for _, line := range bands {
		spare -= line.height
	}

	for ; spare > 0; spare-- {
		neediest := -1

		for index, line := range bands {
			if line.height < line.preferred && (neediest < 0 || line.preferred-line.height > bands[neediest].preferred-bands[neediest].height) {
				neediest = index
			}
		}

		if neediest < 0 {
			return
		}

		bands[neediest].height++
	}
}

// fill gives the lines that are still spare to the last band, so the last
// row of panels closes at the bottom of the screen.
func fill(bands []band, height int) {
	spare := height
	for _, line := range bands {
		spare -= line.height
	}

	if spare > 0 && len(bands) > 0 {
		bands[len(bands)-1].height += spare
	}
}

// window selects the bands a screen of the given height shows: it shrinks
// them, takes as many as fit from first on, extends the selection upward
// while there is room, and hands the spare lines to the selection.
func window(bands []band, height, first int) ([]band, Page) {
	if len(bands) == 0 {
		return nil, Page{}
	}

	shrink(bands, height)

	first = max(0, min(first, len(bands)-1))
	bands[first].height = min(bands[first].height, height)
	last, used := first, bands[first].height

	for last+1 < len(bands) && used+bands[last+1].height <= height {
		last++
		used += bands[last].height
	}

	for first > 0 && used+bands[first-1].height <= height {
		first--
		used += bands[first].height
	}

	shown := bands[first : last+1]
	restore(shown, height)
	distribute(shown, height)
	fill(shown, height)

	return shown, Page{First: first, Last: last, Rows: len(bands)}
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

// plan turns the configuration into bands at their preferred heights: it
// wraps rows to the width and divides each line by the widgets' spans.
func plan(snapshot dashboard.Snapshot, layoutConfig config.Dashboard, width int) []band {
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

		implementation, known := components.Lookup(widgetConfig.Type)
		if !known {
			line.height = max(line.height, unknownHeight(widgetConfig.Type, widths[position]))
			continue
		}

		line.grows = line.grows || implementation.Grows()
		line.height = max(line.height, implementation.Height(snapshot, frame.InnerWidth(widths[position]), widget.Options(widgetConfig.Options))+frameLines)
	}

	if configuredHeight > frameLines {
		line.height, line.fixed = configuredHeight, true
	}

	line.preferred = line.height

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
