// Package components holds the dashboard view's private pieces: its
// widgets, one per file. Every widget is a stateless widget.Widget (the
// contract lives in the sibling package widget) that draws its body from a
// snapshot with the component library; the dashboard view frames and
// arranges them.
//
//	components.go  the catalog and what every widget gets for free
//	helpers.go     what the widgets share: series math, failure states, marks
//	<type>.go      one widget each
package components

import (
	"slices"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/skeleton"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// All returns every widget in catalog order: the order of the default
// dashboard first, then the optional ones.
func All() []widget.Widget {
	all := []widget.Widget{
		health{},
		internet{},
		isp{},
		traffic{},
		clients{},
		topClients{},
		topAPs{},
		airView{},
		devices{},
		events{},
		wans{},
		poe{},
		networks{},
		wifiExperience{},
		topApps{},
		ports{},
		text{},
	}

	for index, implementation := range all {
		all[index] = bounded{Widget: implementation}
	}

	return all
}

// bounded enforces the contract every widget promises: a body never wider
// than its width nor taller than its height, whatever the components it is
// built from do at sizes too small for them. It also gives every widget its
// loading state: while a part the widget draws from is still being
// fetched, placeholder rows stand in for the body.
type bounded struct {
	widget.Widget
}

// loadingHeight is the number of body lines a widget takes while it loads.
const loadingHeight = 6

// loading reports whether a part the wrapped widget draws from is pending.
func (bounded bounded) loading(snapshot dashboard.Snapshot) bool {
	return slices.ContainsFunc(bounded.Sources(), snapshot.Loading)
}

// Height returns the wrapped widget's preference, or the height of the
// loading state.
func (bounded bounded) Height(snapshot dashboard.Snapshot, width int, options widget.Options) int {
	preferred := bounded.Widget.Height(snapshot, width, options)
	if bounded.loading(snapshot) {
		return max(preferred, loadingHeight)
	}

	return preferred
}

// Frame returns the wrapped widget's frame, or the loading mark.
func (bounded bounded) Frame(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width int, options widget.Options) widget.Frame {
	if bounded.loading(snapshot) {
		return widget.Frame{Subtitle: "loading" + widgetTheme.Glyphs.Dots()}
	}

	return bounded.Widget.Frame(widgetTheme, snapshot, width, options)
}

// Render draws the wrapped widget and cuts the result to the given size.
func (bounded bounded) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, options widget.Options) string {
	if width <= 0 || height <= 0 {
		return ""
	}

	if bounded.loading(snapshot) {
		return Placeholder(widgetTheme, width, height)
	}

	body := bounded.Widget.Render(widgetTheme, snapshot, width, height, options)
	lines := strings.Split(body, "\n")

	return format.Clamp(strings.Join(lines[:min(len(lines), height)], "\n"), width, widgetTheme.Glyphs.Ellipsis)
}

// Placeholder draws the rows that stand in for content that is still
// loading, at most width cells wide and height lines tall.
func Placeholder(widgetTheme theme.Theme, width, height int) string {
	return skeleton.Render(widgetTheme, width, height)
}

// Lookup returns the widget of a type.
func Lookup(widgetType string) (widget.Widget, bool) {
	for _, candidate := range All() {
		if candidate.Type() == widgetType {
			return candidate, true
		}
	}

	return nil, false
}

// Types lists the widget types in catalog order.
func Types() []string {
	all := All()
	types := make([]string, 0, len(all))

	for _, candidate := range all {
		types = append(types, candidate.Type())
	}

	return types
}
