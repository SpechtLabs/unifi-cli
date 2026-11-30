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
	tuiapp "github.com/spechtlabs/unifi-cli/pkg/tui/app"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/footer"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/tabbar"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/components"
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

// The heights of the fixed parts of the screen: the header, the tab bar
// with its rule, and the key hints.
const (
	headerLines = 1
	tabBarLines = 2
	footerLines = 1
)

// The sizes the model assumes until the terminal reports its own.
const (
	initialWidth  = 120
	initialHeight = 40
)

// canvasState is everything the drawing of the Topology tab depends on.
type canvasState struct {
	version uint64
	theme   string
	width   int
	height  int
	clients bool
	layout  topologyview.Layout
	loading bool
}

// arrangementState is everything the Overview tab's arrangement depends on.
type arrangementState struct {
	version uint64
	width   int
}

// LoadedMsg reports the outcome of loading a snapshot. A LoadFunc's command
// returns it.
type LoadedMsg struct {
	// Site is the site the snapshot was requested for.
	Site api.Site

	// Snapshot is the loaded snapshot. It is ignored when Err is set.
	Snapshot dashboard.Snapshot

	// Err is why loading failed, nil when it worked.
	Err humane.Error

	// Next waits for the following message of the same load. It is set
	// while parts are still in flight: Snapshot is then partial, its
	// Pending naming what is missing. Nil marks the load's last message.
	Next tea.Cmd
}

// ConnectedMsg reports the outcome of connecting: resolving the context,
// reading the credentials and picking the site. A connector's command
// returns it.
type ConnectedMsg struct {
	// ContextName is the name of the connected context.
	ContextName string

	// Site is the site to show.
	Site api.Site

	// Sites lists the controller's sites, for the site switcher.
	Sites []api.Site

	// Load loads snapshots through the connection.
	Load LoadFunc

	// Lookup reads cached snapshots of the connection's sites. It may be
	// nil.
	Lookup LookupFunc

	// Err is why connecting failed, nil when it worked. The model shows it
	// with its advice and offers to retry.
	Err humane.Error
}

// CachedMsg carries the cached snapshot of a site. A LookupFunc's command
// returns it.
type CachedMsg struct {
	// Site is the site the snapshot was looked up for.
	Site api.Site

	// Snapshot is the cached snapshot. It is ignored unless Found is set.
	Snapshot dashboard.Snapshot

	// Found reports whether there was a cached snapshot.
	Found bool
}

// CacheLookup turns a read of the snapshot cache into a LookupFunc.
func CacheLookup(read func(site api.Site) (dashboard.Snapshot, bool)) LookupFunc {
	return func(site api.Site) tea.Cmd {
		return func() tea.Msg {
			snapshot, found := read(site)

			return CachedMsg{Site: site, Snapshot: snapshot, Found: found}
		}
	}
}

// StreamLoader turns a progressive load, such as dashboard.Loader.Stream
// bound to a context, into a LoadFunc whose messages arrive part by part.
func StreamLoader(load func(site api.Site, deliver func(dashboard.Snapshot)) (dashboard.Snapshot, humane.Error)) LoadFunc {
	return func(site api.Site) tea.Cmd {
		return tuiapp.Stream(
			func(deliver func(dashboard.Snapshot)) (dashboard.Snapshot, humane.Error) { return load(site, deliver) },
			func(step tuiapp.Step, next tea.Cmd) tea.Msg {
				return LoadedMsg{Site: site, Snapshot: step.Snapshot, Err: step.Err, Next: next}
			},
		)
	}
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

	// connecting is set while the connector runs; fatal holds why it
	// failed, which replaces the tabs by an error screen until a retry
	// works.
	connecting bool
	fatal      humane.Error

	// cachedAt is when the cached snapshot on screen was taken; zero once
	// fresh data replaced it.
	cachedAt time.Time

	// backoff and resumeAt pause the refresh loop while the controller
	// rate limits; blurred pauses it while the terminal is not focused.
	backoff  dashboard.Backoff
	resumeAt time.Time
	blurred  bool
	lastLoad time.Time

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

	// eventsOffset is the first event the Events tab shows, eventsAbsolute
	// whether it shows points in time instead of ages.
	eventsOffset   int
	eventsAbsolute bool

	// canvas holds the drawing of the Topology tab; canvasFor says what it
	// was drawn from, so it is drawn again only when that changed.
	canvas    topologyview.Canvas
	canvasFor canvasState

	// arrangement is the Overview tab's layout, planned once per change of
	// data or width; page is the rows of it that are on screen. Both are
	// settled at the end of every Update and only read by View.
	arrangement    Arrangement
	arrangementFor arrangementState
	arrangements   int
	page           Page

	// version counts the changes of the snapshot; memo remembers the
	// panels rendered for it, so unchanged widgets are not drawn again.
	version uint64
	memo    *Memo

	// firstRow is the first row of panels the Overview tab shows when the
	// layout is taller than the screen.
	firstRow int
}

var _ tea.Model = Model{}

// NewModel returns the interactive dashboard.
func NewModel(optionFunctions ...ModelOption) Model {
	options := resolveModelOptions(optionFunctions)

	model := Model{
		options:        options,
		width:          initialWidth,
		height:         initialHeight,
		site:           options.site,
		snapshot:       dashboard.Skeleton(options.contextName, options.site),
		history:        dashboard.NewHistory(dashboard.DefaultHistorySize),
		memo:           NewMemo(),
		loading:        options.load != nil || options.connect != nil,
		connecting:     options.connect != nil,
		themeIndex:     options.themeIndex,
		scheme:         options.scheme,
		topologyLayout: topologyview.LayoutAuto,
		canvas:         topologyview.NewCanvas(),
	}

	if options.cached != nil && !options.cached.Empty() {
		model.snapshot = *options.cached
		model.snapshot.Pending, model.snapshot.Live = nil, nil
		model.snapshot = model.snapshot.Indexed()
		model.cachedAt = options.cached.FetchedAt
	}

	return model.settled()
}

// Init starts the first load and the refresh timer, and asks the terminal
// for its background color when the scheme is to be detected.
func (model Model) Init() tea.Cmd {
	cmds := []tea.Cmd{model.tick()}

	if model.options.connect != nil {
		cmds = append(cmds, model.options.connect())
	} else {
		cmds = append(cmds, model.load(), model.lookup())
	}

	if model.options.detect {
		cmds = append(cmds, tea.RequestBackgroundColor)
	}

	return tea.Batch(cmds...)
}

// load returns the command that loads the current site, or nil without a
// loader.
func (model Model) load() tea.Cmd {
	if model.options.load == nil {
		return nil
	}

	return model.options.load(model.site)
}

// lookup returns the command that reads the cached snapshot of the current
// site, or nil without a cache or when cached data is already shown.
func (model Model) lookup() tea.Cmd {
	if model.options.lookup == nil || model.Cached() {
		return nil
	}

	return model.options.lookup(model.site)
}

// tick returns the command that fires the next automatic refresh.
func (model Model) tick() tea.Cmd {
	return tea.Tick(model.options.refresh, func(time.Time) tea.Msg { return tickMsg{} })
}

// Update handles one message and then settles what View reads: the
// Overview tab's arrangement and page, and the Topology tab's drawing.
func (model Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := model.update(msg)

	return next.settled(), cmd
}

// update handles one message.
func (model Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch typed := msg.(type) {
	case tea.WindowSizeMsg:
		model.width, model.height = typed.Width, typed.Height

		return model.following(), nil
	case tickMsg:
		if !model.due() {
			return model, model.tick()
		}

		model.loading = true

		return model, tea.Batch(model.load(), model.tick())
	case LoadedMsg:
		return model.loaded(typed), typed.Next
	case ConnectedMsg:
		return model.connected(typed)
	case CachedMsg:
		return model.cached(typed), nil
	case tea.BlurMsg:
		model.blurred = true

		return model, nil
	case tea.FocusMsg:
		model.blurred = false

		if model.due() && model.options.clock().Sub(model.lastLoad) >= model.options.refresh {
			model.loading = true

			return model, model.load()
		}

		return model, nil
	case tea.BackgroundColorMsg:
		if model.options.detect {
			model.scheme = theme.Light
			if typed.IsDark() {
				model.scheme = theme.Dark
			}
		}

		return model, nil
	case tea.KeyPressMsg:
		return model.key(typed.String())
	}

	return model, nil
}

// connected takes in the outcome of connecting. A connection brings the
// site, the loader and the cache lookup, and starts the first load; a
// failure raises the error screen.
func (model Model) connected(msg ConnectedMsg) (Model, tea.Cmd) {
	model.connecting = false

	if msg.Err != nil {
		model.fatal, model.loading = msg.Err, false

		return model, nil
	}

	model.fatal = nil
	model.options.load, model.options.lookup, model.options.sites = msg.Load, msg.Lookup, msg.Sites
	model.options.contextName = msg.ContextName
	model.site = msg.Site
	model.loading = msg.Load != nil

	if model.snapshot.Empty() {
		model.snapshot = dashboard.Skeleton(msg.ContextName, msg.Site)
		model.version++
	}

	return model.following(), tea.Batch(model.lookup(), model.load())
}

// cached takes in the cached snapshot of a site. It is shown only while
// nothing fresh of that site has arrived: fresh parts are never replaced
// by cached ones.
func (model Model) cached(msg CachedMsg) Model {
	if !msg.Found || !sameSite(msg.Site, model.site) || !model.snapshot.Empty() || msg.Snapshot.Empty() {
		return model
	}

	model.snapshot = msg.Snapshot.Indexed()
	model.snapshot.Pending, model.snapshot.Live = nil, nil
	model.cachedAt = msg.Snapshot.FetchedAt
	model.version++

	return model.following()
}

// Err returns why the model could not connect, when it was quit in that
// state, so the command can end with the same error. It is nil once a
// connection worked.
func (model Model) Err() humane.Error {
	return model.fatal
}

// due reports whether an automatic refresh may start now: none is in
// flight, the terminal is focused, and no throttling pause is running.
func (model Model) due() bool {
	return model.options.load != nil && !model.loading && !model.blurred && !model.options.clock().Before(model.resumeAt)
}

// loaded takes in a message of a load. A partial snapshot fills in the
// parts it has and leaves the others as they are shown; the last message
// ends the load. A failure only raises the banner and keeps the data on
// screen; a rate-limited load pauses the refresh loop instead.
func (model Model) loaded(msg LoadedMsg) Model {
	if msg.Site.ID != model.site.ID || msg.Site.Name != model.site.Name {
		return model
	}

	final := msg.Next == nil
	if final {
		model.loading = false
		model.lastLoad = model.options.clock()
	}

	if msg.Snapshot.Throttled {
		model.resumeAt = model.options.clock().Add(model.backoff.Throttled(model.options.refresh))
	} else if final {
		model.backoff.Reset()
		model.resumeAt = time.Time{}
	}

	if msg.Err != nil {
		model.failure = msg.Err.Error()
		if msg.Snapshot.Throttled {
			model.failure = ""
		}

		return model
	}

	model.failure = ""
	model.snapshot = model.snapshot.Merge(msg.Snapshot)
	model.version++

	if final {
		model.cachedAt = time.Time{}
		model.history.Record(model.snapshot.Sample())
		model.snapshot.Live = model.history.Samples()
	}

	return model.following()
}

// Cached reports whether the data on screen still comes from the cache.
func (model Model) Cached() bool {
	return !model.cachedAt.IsZero()
}

// Throttled reports whether the refresh loop is paused because the
// controller rate limits.
func (model Model) Throttled() bool {
	return model.options.clock().Before(model.resumeAt)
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
	view.ReportFocus = true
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
		HeaderNoted(current, shown, width, model.headerNote(current)),
		tabbar.New(current, tabbar.WithLabels(tabLabels...), tabbar.WithActive(int(model.tab))).Render(width),
	}

	if model.failure != "" {
		top = append(top, model.banner(current, width))
	}

	head := strings.Join(top, "\n")
	foot := model.footer(current, width)
	bodyHeight := max(1, model.height-layout.Height(head)-layout.Height(foot))

	if model.fatal != nil {
		return strings.Join([]string{head, layout.Box(model.failed(current, width, bodyHeight), width, bodyHeight), foot}, "\n")
	}

	model.memo.Expect(model.version, current)

	key := frameKey{
		tab: model.tab, zoom: model.zoom, focus: model.focus, first: model.firstRow,
		width: width, height: bodyHeight, clients: model.topologyClients, layout: string(model.topologyLayout),
	}

	switch model.tab {
	case TabTopology:
		key.column, key.line = model.canvas.Offset()
	case TabEvents:
		key.line, key.stamped = model.eventsOffset, model.eventsAbsolute
	case TabOverview:
	}

	body := model.memo.frame(key, func() string { return layout.Box(model.body(current, width, bodyHeight), width, bodyHeight) })
	body = model.overlay(current, body, width, bodyHeight)

	return strings.Join([]string{head, body, foot}, "\n")
}

// banner draws the notice of a failed refresh.
func (model Model) banner(current theme.Theme, width int) string {
	if model.snapshot.Empty() {
		return notice.Warning(current, "No data yet; retrying in "+model.options.refresh.String()+".", model.failure).Render(width)
	}

	return notice.Warning(current, "The last refresh failed; showing the data from "+model.snapshot.FetchedAt.Format(clockLayout)+".", model.failure).Render(width)
}

// failed draws the screen shown when connecting failed: the error with its
// advice, in the middle of the screen.
func (model Model) failed(current theme.Theme, width, height int) string {
	room := max(1, min(width-2*overlayMargin, errorWidth))
	message := notice.Error(current, model.fatal.Error(), model.fatal.Advice(), nil).Render(room)
	hint := current.Style(theme.ToneMuted).Render("Press r to retry, or q to quit.")

	block := layout.Center(layout.Box(layout.Rows(1, message, hint), room, 0), width)
	padding := max(0, (height-layout.Height(block))/3)

	return strings.Repeat("\n", padding) + block
}

// errorWidth is the widest the error of a failed connection is laid out.
const errorWidth = 100

// headerNote returns what the header shows in place of the refresh time:
// the state of the connection or of the cache, or that a refresh is under
// way, so that pressing r has a visible effect.
func (model Model) headerNote(current theme.Theme) HeaderNote {
	if note := model.cacheNote(); note != "" {
		return HeaderNote{Text: note, Tone: theme.ToneWarning}
	}

	if model.loading && !model.snapshot.Empty() {
		return HeaderNote{Text: "refreshing" + current.Glyphs.Dots(), Tone: theme.TonePrimary}
	}

	return HeaderNote{}
}

// cacheNote returns the header note that replaces the refresh time: "not
// connected" on the error screen, "cached 2m ago · refreshing" while cached
// data is on screen, else "".
func (model Model) cacheNote() string {
	if model.fatal != nil {
		return "not connected"
	}

	if model.cachedAt.IsZero() {
		return ""
	}

	note := "cached " + format.Since(model.options.clock(), model.cachedAt)
	if model.loading {
		note += model.Theme().Glyphs.Between() + "refreshing"
	}

	return note
}

// body draws the active tab.
func (model Model) body(current theme.Theme, width, height int) string {
	switch model.tab {
	case TabTopology:
		return model.canvas.View()
	case TabEvents:
		return model.eventsTab(current, width, height)
	case TabOverview:
	}

	if model.zoom {
		if widgetConfig, found := model.focused(); found {
			return Panel(current, model.snapshot, widgetConfig, width, height, true)
		}
	}

	grid, _ := model.arrangement.Screen(model.memo, current, model.snapshot, height, model.focus, model.firstRow)

	return grid
}

// eventsTab draws the Events tab: every recent event in one panel, from
// the event the tab is scrolled to, with the position in the footer.
func (model Model) eventsTab(current theme.Theme, width, height int) string {
	options := map[string]any{"offset": model.eventsOffset, "limit": len(model.snapshot.Events)}
	if model.eventsAbsolute {
		options["time"] = "absolute"
	}

	return Panel(current, model.snapshot, config.Widget{Type: "events", Title: "Events", Options: options}, width, height, false)
}

// bodySize returns the size of the area below the header and above the key
// hints, which the active tab draws into.
func (model Model) bodySize() (width, height int) {
	width = max(1, model.width)
	chrome := headerLines + tabBarLines + footerLines

	if model.failure != "" {
		chrome += layout.Height(model.banner(model.Theme(), width))
	}

	return width, max(1, model.height-chrome)
}

// arranged returns the model with the Overview tab's arrangement planned
// for the current data and width. It plans only when one of them changed.
func (model Model) arranged() Model {
	width, _ := model.bodySize()

	state := arrangementState{version: model.version, width: width}
	if model.arrangements > 0 && state == model.arrangementFor {
		return model
	}

	model.arrangement = Arrange(model.snapshot, model.options.layout, width)
	model.arrangementFor = state
	model.arrangements++

	return model
}

// settled returns the model with everything View reads brought up to date
// after a message: the arrangement, the page of it that is on screen, and,
// on the Topology tab, the drawing.
func (model Model) settled() Model {
	model = model.arranged()

	_, height := model.bodySize()
	model.page = model.arrangement.PageAt(height, model.firstRow)

	if model.tab == TabTopology {
		model = model.drawn()
	}

	// The Events tab never scrolls past its last page.
	model.eventsOffset = max(0, min(model.eventsOffset, len(model.snapshot.Events)-max(1, height-frameLines)))

	return model
}

// drawn returns the model with the Topology tab's canvas holding the
// drawing for the current data, size, theme and settings. The drawing is
// built only when one of them changed, never while scrolling; a change of
// what is drawn, other than fresh data, starts again from its root.
func (model Model) drawn() Model {
	current := model.Theme()
	width, height := model.bodySize()

	state := canvasState{
		version: model.version, width: width, height: height,
		theme:   current.Name + "/" + string(current.Scheme) + "/" + string(current.Glyphs.Set),
		clients: model.topologyClients, layout: model.topologyLayout,
		loading: model.snapshot.Loading(dashboard.PartDevices),
	}

	previous := model.canvasFor
	if state == previous {
		return model
	}

	drawing := components.Placeholder(current, width, height)
	if !state.loading {
		drawing = model.topology(current, width)
	}

	model.canvas = model.canvas.Sized(width, height).Holding(drawing)
	model.canvasFor = state

	previous.version, previous.theme = state.version, state.theme
	if state != previous {
		model.canvas = model.canvas.Top().Centered()
	}

	return model
}

// paged reports whether the Overview tab shows only a part of its rows.
func (model Model) paged() bool {
	if model.tab != TabOverview || model.zoom {
		return false
	}

	return model.page.Above() || model.page.Below()
}

// following returns the model with the Overview tab scrolled so that the
// row of the focused widget is on the screen.
func (model Model) following() Model {
	model = model.arranged()

	_, height := model.bodySize()
	row := model.arrangement.RowOf(model.focus)
	page := model.arrangement.PageAt(height, model.firstRow)

	if row < page.First {
		page = model.arrangement.PageAt(height, row)
	}

	for row > page.Last && page.Below() {
		page = model.arrangement.PageAt(height, page.First+1)
	}

	model.firstRow = page.First

	return model
}

// scrolled returns the model with the Overview tab moved by rows of panels,
// down for a positive count. The focus moves along when its row leaves the
// screen.
func (model Model) scrolled(rows int) Model {
	model = model.arranged()

	_, height := model.bodySize()
	page := model.arrangement.PageAt(height, model.firstRow)

	switch {
	case rows > 0 && page.Below():
		page = model.arrangement.PageAt(height, page.First+1)
	case rows < 0 && page.Above():
		page = model.arrangement.PageAt(height, page.First-1)
	}

	model.firstRow = page.First

	if row := model.arrangement.RowOf(model.focus); row < page.First || row > page.Last {
		model.focus = model.arrangement.FirstIn(page.First)
		if rows > 0 {
			model.focus = model.arrangement.FirstIn(page.Last)
		}
	}

	return model
}

// topology builds the drawing of the Topology tab for its canvas.
func (model Model) topology(current theme.Theme, width int) string {
	site := topologyview.Site{
		Tree: topology.Build(model.snapshot.Devices, model.snapshot.Clients, topology.Options{Clients: model.topologyClients}),
		WANs: model.snapshot.Stats.WANs,
	}

	return topologyview.Drawing(current, site, width, topologyview.Options{Layout: model.topologyLayout})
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

	switch {
	case model.fatal != nil:
		state = "not connected"
	case model.connecting:
		state = "connecting" + current.Glyphs.Dots()
	case model.loading:
		state = "refreshing" + current.Glyphs.Dots()
	case model.Throttled():
		wait := model.resumeAt.Sub(model.options.clock()).Round(time.Second)
		state = "throttled, next refresh in " + wait.String()
	case model.blurred:
		state = "paused"
	}

	hint := model.moreHint(current)
	if model.tab == TabTopology {
		hint = model.canvas.Hint(current.Glyphs)
	}

	if hint != "" {
		state = hint + current.Glyphs.Between() + state
	}

	return footer.New(current,
		footer.WithBindings(model.bindings()...),
		footer.WithStatus(state+current.Glyphs.Between()+model.options.themes[model.themeIndex].Name+" "+string(model.scheme)),
	).Render(width)
}

// moreHint says in which directions the Overview tab has rows of panels
// that are not on the screen, as in "↓ more", or "" when it shows them all.
func (model Model) moreHint(current theme.Theme) string {
	if !model.paged() {
		return ""
	}

	page := model.page
	arrows := ""

	if page.Above() {
		arrows += current.Glyphs.ArrowUp
	}

	if page.Below() {
		arrows += current.Glyphs.ArrowDown
	}

	return arrows + " more"
}

// OverviewPage returns the rows of panels the Overview tab shows.
func (model Model) OverviewPage() Page {
	return model.page
}
