// Package widgets holds the dashboard's widgets, one per file. Every widget
// is a stateless widget.Widget that draws its body from a snapshot with the
// component library; the dashboard view frames and arranges them.
//
//	widgets.go  the catalog
//	helpers.go  what the widgets share: series math, failure states, marks
//	<type>.go   one widget each
package widgets

import (
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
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
// built from do at sizes too small for them.
type bounded struct {
	widget.Widget
}

// Render draws the wrapped widget and cuts the result to the given size.
func (bounded bounded) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, options widget.Options) string {
	if width <= 0 || height <= 0 {
		return ""
	}

	body := bounded.Widget.Render(widgetTheme, snapshot, width, height, options)
	lines := strings.Split(body, "\n")

	return format.Clamp(strings.Join(lines[:min(len(lines), height)], "\n"), width, widgetTheme.Glyphs.Ellipsis)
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
