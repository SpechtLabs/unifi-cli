package dashboard

import (
	tea "charm.land/bubbletea/v2"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/footer"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	topologyview "github.com/spechtlabs/unifi-cli/pkg/tui/views/topology"
)

// The names of the keys and the hint labels used in several places.
const (
	keyEnter     = "enter"
	keyEscape    = "esc"
	keyTab       = "tab"
	keyDown      = "down"
	keyTabs      = "1-3"
	labelTabs    = "tabs"
	labelRefresh = "refresh"
	labelTheme   = "theme"
	labelScroll  = "scroll"
	labelQuit    = "quit"
	labelHelp    = "help"
)

// keyHelp documents one key for the help overlay.
type keyHelp struct {
	keys   string
	action string
}

// helpKeys lists every key of the dashboard, in the order the help overlay
// shows them.
var helpKeys = []keyHelp{ //nolint:gochecknoglobals // immutable lookup table
	{keys: "1 2 3", action: "switch to Overview, Topology, Events"},
	{keys: "tab / shift+tab", action: "focus the next / previous widget"},
	{keys: "arrows", action: "move the focus; scroll the topology or the events"},
	{keys: "pgup / pgdn", action: "scroll a page"},
	{keys: "enter", action: "zoom the focused widget, and back"},
	{keys: "r", action: "refresh now"},
	{keys: "s", action: "switch site"},
	{keys: "t", action: "next theme"},
	{keys: "c", action: "toggle dark / light"},
	{keys: "a", action: "events: relative or absolute times"},
	{keys: "v", action: "topology: show or hide clients"},
	{keys: "l", action: "topology: cycle the layout"},
	{keys: "?", action: "this help"},
	{keys: "esc", action: "close an overlay or the zoom; quit"},
	{keys: "q / ctrl+c", action: labelQuit},
}

// bindings returns the key hints of the footer for the current state, most
// important first.
func (model Model) bindings() []footer.Binding {
	switch {
	case model.fatal != nil:
		return []footer.Binding{{Key: "r", Label: "retry"}, {Key: "q", Label: labelQuit}}
	case model.help || model.siteMenu:
		return []footer.Binding{{Key: keyEscape, Label: "close"}, {Key: "q", Label: labelQuit}}
	case model.tab == TabTopology:
		return []footer.Binding{
			{Key: "q", Label: labelQuit}, {Key: "?", Label: labelHelp}, {Key: keyTabs, Label: labelTabs},
			{Key: "v", Label: "clients"}, {Key: "l", Label: "layout"}, {Key: scrollKeys(model.Theme().Glyphs), Label: labelScroll},
			{Key: "r", Label: labelRefresh}, {Key: "t", Label: labelTheme},
		}
	case model.tab == TabEvents:
		return []footer.Binding{
			{Key: "q", Label: labelQuit}, {Key: "?", Label: labelHelp}, {Key: keyTabs, Label: labelTabs},
			{Key: scrollKeys(model.Theme().Glyphs), Label: labelScroll}, {Key: "a", Label: model.timeLabel()},
			{Key: "r", Label: labelRefresh}, {Key: "s", Label: "site"}, {Key: "t", Label: labelTheme}, {Key: "c", Label: "dark/light"},
		}
	case model.zoom:
		return []footer.Binding{{Key: keyEnter, Label: "back"}, {Key: "?", Label: labelHelp}, {Key: keyTab, Label: "next widget"}, {Key: "q", Label: labelQuit}}
	}

	// Help comes second: a narrow footer drops hints from the end, and the
	// one that explains all the others must be the last to go.
	bindings := []footer.Binding{{Key: "q", Label: labelQuit}, {Key: "?", Label: labelHelp}, {Key: keyTabs, Label: labelTabs}}
	if model.paged() {
		bindings = append(bindings, footer.Binding{Key: "pgup/pgdn", Label: labelScroll})
	}

	return append(bindings,
		footer.Binding{Key: keyTab, Label: "focus"}, footer.Binding{Key: keyEnter, Label: "zoom"},
		footer.Binding{Key: "r", Label: labelRefresh}, footer.Binding{Key: "s", Label: "site"},
		footer.Binding{Key: "t", Label: labelTheme}, footer.Binding{Key: "c", Label: "dark/light"},
	)
}

// timeLabel names what `a` switches the times of the Events tab to.
func (model Model) timeLabel() string {
	if model.eventsAbsolute {
		return "relative time"
	}

	return "absolute time"
}

// key handles a key press: overlays first, then the keys every tab shares,
// then the active tab's own.
func (model Model) key(pressed string) (Model, tea.Cmd) {
	if pressed == "ctrl+c" || pressed == "q" {
		return model, tea.Quit
	}

	if model.fatal != nil {
		return model.failedKey(pressed)
	}

	if model.siteMenu {
		return model.siteMenuKey(pressed)
	}

	if model.help {
		model.help = false

		return model, nil
	}

	if handled, next, cmd := model.globalKey(pressed); handled {
		return next, cmd
	}

	if model.tab == TabTopology {
		return model.topologyKey(pressed), nil
	}

	if model.tab == TabOverview {
		return model.overviewKey(pressed), nil
	}

	if model.tab == TabEvents {
		return model.eventsKey(pressed), nil
	}

	return model, nil
}

// failedKey handles a key on the error screen of a failed connection: r
// connects again, esc quits.
func (model Model) failedKey(pressed string) (Model, tea.Cmd) {
	switch pressed {
	case keyEscape:
		return model, tea.Quit
	case "r":
		if model.options.connect == nil {
			return model, nil
		}

		model.fatal, model.connecting, model.loading = nil, true, true

		return model, model.options.connect()
	}

	return model, nil
}

// globalKey handles the keys that work on every tab.
func (model Model) globalKey(pressed string) (bool, Model, tea.Cmd) {
	switch pressed {
	case keyEscape:
		if model.zoom {
			model.zoom = false

			return true, model, nil
		}

		return true, model, tea.Quit
	case "?":
		model.help = true
	case "r":
		if model.options.load == nil || model.loading {
			return true, model, nil
		}

		model.loading = true

		return true, model, model.load()
	case "t":
		model.themeIndex = (model.themeIndex + 1) % len(model.options.themes)
	case "c":
		model.scheme = otherScheme(model.scheme)
	case "s":
		model = model.openSiteMenu()
	case "1", "2", "3":
		model.tab, model.zoom = Tab(pressed[0]-'1'), false
	default:
		return false, model, nil
	}

	return true, model, nil
}

// scrollKeys names the keys that scroll vertically, in the glyph set.
func scrollKeys(glyphs theme.Glyphs) string {
	if glyphs.Set == theme.GlyphsASCII {
		return "up/down"
	}

	return glyphs.ArrowUp + "/" + glyphs.ArrowDown
}

// otherScheme returns the opposite color scheme.
func otherScheme(scheme theme.Scheme) theme.Scheme {
	if scheme == theme.Light {
		return theme.Dark
	}

	return theme.Light
}

// overviewKey handles the keys of the Overview tab: moving the focus and
// zooming.
func (model Model) overviewKey(pressed string) Model {
	count := Count(model.options.layout)
	if count == 0 {
		return model
	}

	switch pressed {
	case keyTab, "right", keyDown, "l", "j":
		model.focus = (model.focus + 1) % count
	case "shift+tab", "left", "up", "h", "k":
		model.focus = (model.focus - 1 + count) % count
	case keyEnter:
		model.zoom = !model.zoom
	case "pgdown", "space":
		return model.scrolled(1)
	case "pgup":
		return model.scrolled(-1)
	}

	return model.following()
}

// topologyKey handles the keys of the Topology tab: what is drawn, and
// scrolling, which the canvas bounds to the drawing.
func (model Model) topologyKey(pressed string) Model {
	switch pressed {
	case "v":
		model.topologyClients = !model.topologyClients
	case "l":
		model.topologyLayout = nextLayout(model.topologyLayout)
	default:
		model.canvas, _ = model.canvas.Scrolled(pressed)
	}

	return model
}

// eventsKey handles the keys of the Events tab: scrolling through the
// events and switching between relative and absolute times.
func (model Model) eventsKey(pressed string) Model {
	_, height := model.bodySize()
	page := max(1, height-frameLines)

	switch pressed {
	case "a":
		model.eventsAbsolute = !model.eventsAbsolute
	case keyDown, "j":
		model.eventsOffset++
	case "up", "k":
		model.eventsOffset--
	case "pgdown", "space":
		model.eventsOffset += page
	case "pgup":
		model.eventsOffset -= page
	case "home", "g":
		model.eventsOffset = 0
	case "end", "G":
		model.eventsOffset = len(model.snapshot.Events)
	}

	return model
}

// nextLayout returns the layout after the given one in the cycle.
func nextLayout(current topologyview.Layout) topologyview.Layout {
	layouts := topologyview.Layouts()

	for index, candidate := range layouts {
		if candidate == current {
			return layouts[(index+1)%len(layouts)]
		}
	}

	return layouts[0]
}
