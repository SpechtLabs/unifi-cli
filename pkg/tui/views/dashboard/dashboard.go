// Package dashboard renders the dashboard: a header, and rows of widgets
// laid out from the user's configuration, in the spirit of the UniFi Network
// console's overview. It also holds the interactive full-screen program.
//
//	dashboard.go  the one-shot rendering and the widget catalog
//	layout.go     the layout engine: rows, spans, heights, breakpoints
//	panel.go      framing one widget, and the unknown-widget panel
//	header.go     the header line with its alert items
//	catalog.go    the widget catalog table
//	model.go      the interactive bubbletea model
//	keys.go       the key bindings, the footer and the help overlay
//	overlay.go    the help and site-switcher overlays
//	widget/       the Widget contract
//	components/   the widgets, one per file
package dashboard

import (
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/components"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// NoFocus is the focus index that highlights no widget.
const NoFocus = -1

// Widgets lists every widget type in catalog order.
func Widgets() []widget.Widget {
	return components.All()
}

// Render draws the dashboard once: the header and the configured widgets.
// A height of zero or less lets every row take the height it prefers; a
// positive height additionally hands spare lines to the rows with graphs.
// The result is never wider than width.
func Render(dashboardTheme theme.Theme, snapshot dashboard.Snapshot, layoutConfig config.Dashboard, width, height int) string {
	head := Header(dashboardTheme, snapshot, width)

	gridHeight := 0
	if height > 0 {
		gridHeight = max(1, height-layout.Height(head))
	}

	return layout.Rows(0, head, Grid(dashboardTheme, snapshot, layoutConfig, width, gridHeight, NoFocus))
}

// Count returns the number of widgets a layout configures.
func Count(layoutConfig config.Dashboard) int {
	count := 0
	for _, row := range layoutConfig.Rows {
		count += len(row.Widgets)
	}

	return count
}

// adHocPanelWidth is the least width a panel of an ad-hoc widget list
// gets before the list wraps into another row.
const adHocPanelWidth = 36

// Only returns the layout that shows just the given widget types, for
// `unifi dashboard --widget`: as many side by side as fit the width at a
// readable panel width, wrapped into rows of balanced length. A type the
// configured layout already uses keeps its configured title and options.
func Only(layoutConfig config.Dashboard, types []string, width int) config.Dashboard {
	only := config.Dashboard{Refresh: layoutConfig.Refresh}
	if len(types) == 0 {
		return only
	}

	fitting := max(1, (width+panelGap)/(adHocPanelWidth+panelGap))
	perRow := columnsFor(width, min(fitting, len(types)))
	rows := (len(types) + perRow - 1) / perRow
	perRow = (len(types) + rows - 1) / rows

	for start := 0; start < len(types); start += perRow {
		row := config.DashboardRow{}

		for _, widgetType := range types[start:min(len(types), start+perRow)] {
			row.Widgets = append(row.Widgets, configured(layoutConfig, widgetType))
		}

		only.Rows = append(only.Rows, row)
	}

	return only
}

// Sources returns the parts of a snapshot the widgets of a layout draw
// from, in the order of dashboard.Parts with the ISP metrics last.
func Sources(layoutConfig config.Dashboard) []dashboard.Part {
	used := map[dashboard.Part]bool{}

	for _, row := range layoutConfig.Rows {
		for _, widgetConfig := range row.Widgets {
			implementation, known := components.Lookup(widgetConfig.Type)
			if !known {
				continue
			}

			for _, part := range implementation.Sources() {
				used[part] = true
			}
		}
	}

	sources := []dashboard.Part{}

	for _, part := range append(dashboard.Parts(), dashboard.PartISP) {
		if used[part] {
			sources = append(sources, part)
		}
	}

	return sources
}

// configured returns the first widget of a type in a layout, or a bare
// widget of that type.
func configured(layoutConfig config.Dashboard, widgetType string) config.Widget {
	for _, row := range layoutConfig.Rows {
		for _, candidate := range row.Widgets {
			if candidate.Type == widgetType {
				candidate.Span = 1

				return candidate
			}
		}
	}

	return config.Widget{Type: widgetType}
}
