package dashboard

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/topology"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/footer"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/tabbar"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	topologyview "github.com/spechtlabs/unifi-cli/pkg/tui/views/topology"
)

// Tab is one screen of the interactive dashboard.
type Tab int

// The tabs, in the order of their number keys.
const (
	// TabOverview shows the configured widgets.
	TabOverview Tab = iota

	// TabTopology shows the site's topology.
	TabTopology

	// TabEvents shows the recent events at full height.
	TabEvents
)

// tabLabels names the tabs in the tab bar.
var tabLabels = []string{"1 Overview", "2 Topology", "3 Events"} //nolint:gochecknoglobals // immutable lookup table

// The sizes the model assumes until the terminal reports its own.
const (
	initialWidth  = 120
	initialHeight = 40
)

// scrollPage is the number of lines page up and page down scroll.
const scrollPage = 10

// LoadedMsg reports the outcome of loading a snapshot. A LoadFunc's command
// returns it.
type LoadedMsg struct {
	// Site is the site the snapshot was requested for.
	Site api.Site

	// Snapshot is the loaded snapshot. It is ignored when Err is set.
	Snapshot dashboard.Snapshot

	// Err is why loading failed, nil when it worked.
	Err humane.Error
}

// tickMsg asks for the next automatic refresh.
type tickMsg struct{}

// Model is the interactive dashboard: a full-screen program with tabs,
// focusable widgets, overlays and automatic refresh. It never blocks: data
// arrives as LoadedMsg from the injected loader.
type Model struct {
	options modelOptions

	width  int
	height int

	site     api.Site
	snapshot dashboard.Snapshot
	history  *dashboard.History
	loading  bool
	failure  string

	tab   Tab
	focus int
	zoom  bool

	help       bool
	siteMenu   bool
	siteCursor int

	themeIndex int
	scheme     theme.Scheme

	topologyClients bool
	topologyLayout  topologyview.Layout
	scroll          int
}

var _ tea.Model = Model{}

// NewModel returns the interactive dashboard.
func NewModel(optionFunctions ...ModelOption) Model {
	options := resolveModelOptions(optionFunctions)

	return Model{
		options:        options,
		width:          initialWidth,
		height:         initialHeight,
		site:           options.site,
		history:        dashboard.NewHistory(options.historySize),
		themeIndex:     options.themeIndex,
		scheme:         options.scheme,
		topologyLayout: topologyview.LayoutAuto,
	}
}

// Init starts the first load and the refresh timer.
func (model Model) Init() tea.Cmd {
	return tea.Batch(model.load(), model.tick())
}

// load returns the command that loads the current site, or nil without a
// loader.
func (model Model) load() tea.Cmd {
	if model.options.load == nil {
		return nil
	}

	return model.options.load(model.site)
}

// tick returns the command that fires the next automatic refresh.
func (model Model) tick() tea.Cmd {
	return tea.Tick(model.options.refresh, func(time.Time) tea.Msg { return tickMsg{} })
}

// Update handles one message.
func (model Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch typed := msg.(type) {
	case tea.WindowSizeMsg:
		model.width, model.height = typed.Width, typed.Height

		return model, nil
	case tickMsg:
		if model.loading || model.options.load == nil {
			return model, model.tick()
		}

		model.loading = true

		return model, tea.Batch(model.load(), model.tick())
	case LoadedMsg:
		return model.loaded(typed), nil
	case tea.KeyPressMsg:
		return model.key(typed.String())
	}

	return model, nil
}

// loaded takes in the outcome of a load: a snapshot replaces the shown one,
// a failure only raises the banner and keeps the last good data.
func (model Model) loaded(msg LoadedMsg) Model {
	if msg.Site.ID != model.site.ID || msg.Site.Name != model.site.Name {
		return model
	}

	model.loading = false

	if msg.Err != nil {
		model.failure = msg.Err.Error()

		return model
	}

	model.failure = ""
	model.history.Record(msg.Snapshot.Sample())
	model.snapshot = msg.Snapshot
	model.snapshot.Live = model.history.Samples()

	return model
}

// Theme returns the theme the model currently renders with.
func (model Model) Theme() theme.Theme {
	choice := model.options.themes[model.themeIndex]
	if model.scheme == theme.Light {
		return choice.Light
	}

	return choice.Dark
}

// Snapshot returns the snapshot the model currently shows.
func (model Model) Snapshot() dashboard.Snapshot {
	return model.snapshot
}

// Site returns the site the model currently shows.
func (model Model) Site() api.Site {
	return model.site
}

// ActiveTab returns the tab the model currently shows.
func (model Model) ActiveTab() Tab {
	return model.tab
}

// Focus returns the index of the focused widget of the Overview tab.
func (model Model) Focus() int {
	return model.focus
}

// Zoomed reports whether the focused widget fills the screen.
func (model Model) Zoomed() bool {
	return model.zoom
}

// Loading reports whether a load is in flight.
func (model Model) Loading() bool {
	return model.loading
}

// View draws the screen.
func (model Model) View() tea.View {
	view := tea.NewView(model.render())
	view.AltScreen = true
	view.WindowTitle = "UniFi Network"

	if model.site.Name != "" {
		view.WindowTitle += " · " + model.site.Name
	}

	return view
}

// render composes the screen: header, tab bar, an error banner when the
// last refresh failed, the active tab's body and the key hints.
func (model Model) render() string {
	current := model.Theme()
	width := max(1, model.width)

	shown := model.snapshot
	if shown.Context == "" {
		shown.Context = model.options.contextName
	}

	if shown.Site.Name == "" {
		shown.Site = model.site
	}

	top := []string{
		Header(current, shown, width),
		tabbar.New(current, tabbar.WithLabels(tabLabels...), tabbar.WithActive(int(model.tab))).Render(width),
	}

	if model.failure != "" {
		top = append(top, notice.Warning(current, "The last refresh failed; showing the data from "+model.age()+".", model.failure).Render(width))
	}

	head := strings.Join(top, "\n")
	foot := model.footer(current, width)
	bodyHeight := max(1, model.height-layout.Height(head)-layout.Height(foot))

	body := layout.Box(model.body(current, width, bodyHeight), width, bodyHeight)
	body = model.overlay(current, body, width, bodyHeight)

	return strings.Join([]string{head, body, foot}, "\n")
}

// age says when the shown data was fetched.
func (model Model) age() string {
	if model.snapshot.Empty() {
		return "before the failure (none yet)"
	}

	return model.snapshot.FetchedAt.Format(clockLayout)
}

// body draws the active tab.
func (model Model) body(current theme.Theme, width, height int) string {
	if model.snapshot.Empty() {
		return model.waiting(current, width, height)
	}

	switch model.tab {
	case TabTopology:
		return clip(model.topology(current, width), model.scroll, height)
	case TabEvents:
		return Panel(current, model.snapshot, config.Widget{Type: "events", Title: "Events"}, width, height, false)
	case TabOverview:
	}

	if model.zoom {
		if widgetConfig, found := model.focused(); found {
			return Panel(current, model.snapshot, widgetConfig, width, height, true)
		}
	}

	grid := Grid(current, model.snapshot, model.options.layout, width, height, model.focus)
	_, bottom := Bounds(model.snapshot, model.options.layout, width, height, model.focus)

	return clip(grid, max(0, bottom-height), height)
}

// waiting draws the state before the first snapshot: a loading note, or
// what to do when the first load failed.
func (model Model) waiting(current theme.Theme, width, height int) string {
	message := notice.Info(current, "Loading the dashboard of "+siteLabel(model.site)+"…").Render(width)
	if model.failure != "" {
		message = notice.Info(current, "Waiting for the controller. The dashboard retries every "+model.options.refresh.String()+".",
			"Press r to retry now, or q to quit.").Render(width)
	}

	block := layout.Center(message, width)
	padding := max(0, (height-layout.Height(block))/2)

	return strings.Repeat("\n", padding) + block
}

// siteLabel names a site in messages.
func siteLabel(site api.Site) string {
	if site.Name == "" {
		return "the site"
	}

	return site.Name
}

// topology draws the Topology tab's content at its natural height.
func (model Model) topology(current theme.Theme, width int) string {
	site := topologyview.Site{
		Tree: topology.Build(model.snapshot.Devices, model.snapshot.Clients, topology.Options{Clients: model.topologyClients}),
		WANs: model.snapshot.Stats.WANs,
	}

	return topologyview.Render(current, site, width, topologyview.Options{Layout: model.topologyLayout})
}

// focused returns the configuration of the focused widget.
func (model Model) focused() (config.Widget, bool) {
	index := 0

	for _, row := range model.options.layout.Rows {
		for _, widgetConfig := range row.Widgets {
			if index == model.focus {
				return widgetConfig, true
			}

			index++
		}
	}

	return config.Widget{}, false
}

// footer draws the key hints of the active tab and, at the right, the
// refresh state.
func (model Model) footer(current theme.Theme, width int) string {
	state := "every " + model.options.refresh.String()
	if model.loading {
		state = "refreshing…"
	}

	return footer.New(current,
		footer.WithBindings(model.bindings()...),
		footer.WithStatus(state+" · "+model.options.themes[model.themeIndex].Name+" "+string(model.scheme)),
	).Render(width)
}

// clip returns height lines of a block starting at an offset, which is
// clamped so the block's end is never scrolled past.
func clip(block string, offset, height int) string {
	lines := strings.Split(block, "\n")
	offset = max(0, min(offset, len(lines)-height))

	return strings.Join(lines[offset:min(len(lines), offset+height)], "\n")
}
