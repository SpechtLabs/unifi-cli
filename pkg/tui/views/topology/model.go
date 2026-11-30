package topology

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/topology"
	tuiapp "github.com/spechtlabs/unifi-cli/pkg/tui/app"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/footer"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/header"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/skeleton"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// DefaultRefresh is the interval between refreshes unless WithRefresh says
// otherwise.
const DefaultRefresh = 5 * time.Second

// The sizes the model assumes until the terminal reports its own.
const (
	initialWidth  = 120
	initialHeight = 40
)

// errorWidth is the widest the error of a failed connection is laid out.
const errorWidth = 100

// clockLayout is how the header shows the time of the last refresh.
const clockLayout = "15:04:05"

// LoadedMsg reports the outcome of a load, or of a part of it. The
// injected loader's command returns it.
type LoadedMsg struct {
	// Snapshot is the loaded snapshot, of which the topology draws the
	// devices, the clients and the WANs. It is ignored when Err is set.
	Snapshot dashboard.Snapshot

	// Err is why loading failed, nil when it worked.
	Err humane.Error

	// Next waits for the following message of the same load. It is set
	// while parts are still in flight: Snapshot is then partial. Nil marks
	// the load's last message.
	Next tea.Cmd
}

// ConnectedMsg reports the outcome of connecting: resolving the context,
// reading the credentials and picking the site. A connector's command
// returns it.
type ConnectedMsg struct {
	// ContextName is the name of the connected context.
	ContextName string

	// SiteName is the name of the site that is drawn.
	SiteName string

	// Load loads snapshots through the connection.
	Load func() tea.Cmd

	// Lookup reads the cached snapshot of the site; its command returns a
	// CachedMsg. It may be nil.
	Lookup func() tea.Cmd

	// Err is why connecting failed, nil when it worked. The model shows it
	// with its advice and offers to retry.
	Err humane.Error
}

// CachedMsg carries the cached snapshot of the site.
type CachedMsg struct {
	// Snapshot is the cached snapshot. It is ignored unless Found is set.
	Snapshot dashboard.Snapshot

	// Found reports whether there was a cached snapshot.
	Found bool
}

// CacheLookup turns a read of the snapshot cache into the lookup a
// ConnectedMsg or WithCacheLookup takes.
func CacheLookup(read func() (dashboard.Snapshot, bool)) func() tea.Cmd {
	return func() tea.Cmd {
		return func() tea.Msg {
			snapshot, found := read()

			return CachedMsg{Snapshot: snapshot, Found: found}
		}
	}
}

// StreamLoader turns a progressive load, such as dashboard.Loader.Stream
// bound to a context and a site, into the loader WithLoader takes, whose
// messages arrive part by part.
func StreamLoader(load tuiapp.LoadFunc) func() tea.Cmd {
	return func() tea.Cmd {
		return tuiapp.Stream(load, func(step tuiapp.Step, next tea.Cmd) tea.Msg {
			return LoadedMsg{Snapshot: step.Snapshot, Err: step.Err, Next: next}
		})
	}
}

// tickMsg asks for the next automatic refresh.
type tickMsg struct{}

// modelOptions holds the model's collaborators and settings.
type modelOptions struct {
	theme       theme.Theme
	alternate   *theme.Theme
	load        func() tea.Cmd
	refresh     time.Duration
	clients     bool
	layout      Layout
	contextName string
	siteName    string
	cached      *dashboard.Snapshot
	clock       func() time.Time
	connect     func() tea.Cmd
	lookup      func() tea.Cmd
	detect      bool
}

// ModelOption configures a Model.
type ModelOption func(*modelOptions)

// WithTheme sets the theme the model renders with.
func WithTheme(modelTheme theme.Theme) ModelOption {
	return func(options *modelOptions) { options.theme = modelTheme }
}

// WithAlternateTheme supplies the same theme in the other color scheme,
// which `c` switches to and back from. Without it `c` does nothing.
func WithAlternateTheme(alternate theme.Theme) ModelOption {
	return func(options *modelOptions) { options.alternate = &alternate }
}

// WithLoader injects how the data is loaded: a function returning the
// command whose message is a LoadedMsg. It must not block.
func WithLoader(load func() tea.Cmd) ModelOption {
	return func(options *modelOptions) { options.load = load }
}

// WithRefresh sets the interval between refreshes.
func WithRefresh(interval time.Duration) ModelOption {
	return func(options *modelOptions) { options.refresh = interval }
}

// WithClients sets whether clients are drawn at the start.
func WithClients(clients bool) ModelOption {
	return func(options *modelOptions) { options.clients = clients }
}

// WithLayout sets the layout drawn at the start.
func WithLayout(layoutChoice Layout) ModelOption {
	return func(options *modelOptions) { options.layout = layoutChoice }
}

// WithContextName sets the context name shown in the header.
func WithContextName(name string) ModelOption {
	return func(options *modelOptions) { options.contextName = name }
}

// WithSiteName sets the site name shown in the header.
func WithSiteName(name string) ModelOption {
	return func(options *modelOptions) { options.siteName = name }
}

// WithCached supplies the snapshot of an earlier run. The model draws it at
// once, marked as cached in the header, and replaces it as fresh data
// arrives.
func WithCached(snapshot dashboard.Snapshot) ModelOption {
	return func(options *modelOptions) { options.cached = &snapshot }
}

// WithConnector makes the model connect by itself: the command resolves
// the session and answers with a ConnectedMsg, which brings the loader and
// the cache lookup. The first frame is then drawn before any network or
// keychain access.
func WithConnector(connect func() tea.Cmd) ModelOption {
	return func(options *modelOptions) { options.connect = connect }
}

// WithCacheLookup injects how the cached snapshot of the site is read at
// start.
func WithCacheLookup(lookup func() tea.Cmd) ModelOption {
	return func(options *modelOptions) { options.lookup = lookup }
}

// WithSchemeDetection makes the model ask the terminal for its background
// color when it starts and follow the answer, switching to the alternate
// theme when that is the one for the reported background.
func WithSchemeDetection(detect bool) ModelOption {
	return func(options *modelOptions) { options.detect = detect }
}

// WithClock injects the clock the model reads the age of cached data and
// the end of a throttling pause from.
func WithClock(clock func() time.Time) ModelOption {
	return func(options *modelOptions) { options.clock = clock }
}

// Model is the interactive topology of `unifi topology --watch`: the
// diagram in a scrollable viewport, refreshed automatically.
type Model struct {
	options modelOptions

	width  int
	height int

	snapshot dashboard.Snapshot
	loading  bool
	failure  string

	// connecting is set while the connector runs; fatal holds why it
	// failed, which replaces the drawing by an error screen until a retry
	// works.
	connecting bool
	fatal      humane.Error

	// cachedAt is when the cached snapshot on screen was taken; zero once
	// fresh data replaced it.
	cachedAt time.Time

	// backoff and resumeAt pause the refresh loop while the controller
	// rate limits.
	backoff  dashboard.Backoff
	resumeAt time.Time

	clients   bool
	layout    Layout
	alternate bool

	canvas Canvas
}

var _ tea.Model = Model{}

// NewModel returns the interactive topology.
func NewModel(optionFunctions ...ModelOption) Model {
	options := modelOptions{theme: theme.Default(theme.Dark), layout: LayoutAuto}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&options)
		}
	}

	if options.refresh <= 0 {
		options.refresh = DefaultRefresh
	}

	if options.layout == "" {
		options.layout = LayoutAuto
	}

	if options.clock == nil {
		options.clock = time.Now
	}

	model := Model{
		options:    options,
		width:      initialWidth,
		height:     initialHeight,
		snapshot:   dashboard.Skeleton(options.contextName, api.Site{Name: options.siteName}),
		loading:    options.load != nil || options.connect != nil,
		connecting: options.connect != nil,
		clients:    options.clients,
		layout:     options.layout,
		canvas:     NewCanvas(),
	}

	if options.cached != nil && !options.cached.Empty() {
		model.snapshot = *options.cached
		model.snapshot.Pending = nil
		model.cachedAt = options.cached.FetchedAt
	}

	return model.synced().centered()
}

// Init starts the first load and the refresh timer, or connects first when
// the model has a connector, and asks the terminal for its background color
// when the scheme is to be detected.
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

// lookup returns the command that reads the cached snapshot, or nil without
// a cache or when cached data is already drawn.
func (model Model) lookup() tea.Cmd {
	if model.options.lookup == nil || model.Cached() {
		return nil
	}

	return model.options.lookup()
}

// load returns the command that loads the data, or nil without a loader.
func (model Model) load() tea.Cmd {
	if model.options.load == nil {
		return nil
	}

	return model.options.load()
}

// tick returns the command that fires the next automatic refresh.
func (model Model) tick() tea.Cmd {
	return tea.Tick(model.options.refresh, func(time.Time) tea.Msg { return tickMsg{} })
}

// Layout returns the layout being drawn.
func (model Model) Layout() Layout {
	return model.layout
}

// Loading reports whether a load is in flight.
func (model Model) Loading() bool {
	return model.loading
}

// Update handles one message.
func (model Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch typed := msg.(type) {
	case tea.WindowSizeMsg:
		model.width, model.height = typed.Width, typed.Height

		return model.synced().centered(), nil
	case tickMsg:
		if model.loading || model.options.load == nil || model.Throttled() {
			return model, model.tick()
		}

		model.loading = true

		return model, tea.Batch(model.load(), model.tick())
	case LoadedMsg:
		return model.loaded(typed), typed.Next
	case ConnectedMsg:
		return model.connected(typed)
	case CachedMsg:
		if typed.Found && model.snapshot.Empty() && !typed.Snapshot.Empty() {
			model.snapshot = typed.Snapshot
			model.snapshot.Pending = nil
			model.cachedAt = typed.Snapshot.FetchedAt

			return model.synced().centered(), nil
		}

		return model, nil
	case tea.BackgroundColorMsg:
		if model.options.detect && model.options.alternate != nil {
			wanted := theme.Light
			if typed.IsDark() {
				wanted = theme.Dark
			}

			model.alternate = model.options.theme.Scheme != wanted && model.options.alternate.Scheme == wanted
		}

		return model.synced(), nil
	case tea.KeyPressMsg:
		return model.key(typed.String())
	}

	return model, nil
}

// connected takes in the outcome of connecting. A connection brings the
// loader and the cache lookup and starts the first load; a failure raises
// the error screen.
func (model Model) connected(msg ConnectedMsg) (tea.Model, tea.Cmd) {
	model.connecting = false

	if msg.Err != nil {
		model.fatal, model.loading = msg.Err, false

		return model.synced(), nil
	}

	model.fatal = nil
	model.options.load, model.options.lookup = msg.Load, msg.Lookup
	model.options.contextName, model.options.siteName = msg.ContextName, msg.SiteName
	model.loading = msg.Load != nil

	return model.synced(), tea.Batch(model.lookup(), model.load())
}

// Err returns why the model could not connect, when it was quit in that
// state, so the command can end with the same error. It is nil once a
// connection worked.
func (model Model) Err() humane.Error {
	return model.fatal
}

// loaded takes in a message of a load. A partial snapshot fills in the
// parts it has and leaves the others as they are drawn; the last message
// ends the load. A failure raises the banner and keeps the drawing; a
// rate-limited load pauses the refresh loop instead.
func (model Model) loaded(msg LoadedMsg) Model {
	final := msg.Next == nil
	if final {
		model.loading = false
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

		return model.synced()
	}

	first := model.snapshot.Loading(dashboard.PartDevices)
	model.failure = ""
	model.snapshot = model.snapshot.Merge(msg.Snapshot)

	if final {
		model.cachedAt = time.Time{}
	}

	if first && !model.snapshot.Loading(dashboard.PartDevices) {
		return model.synced().centered()
	}

	return model.synced()
}

// Cached reports whether the drawing still comes from the cache.
func (model Model) Cached() bool {
	return !model.cachedAt.IsZero()
}

// Throttled reports whether the refresh loop is paused because the
// controller rate limits.
func (model Model) Throttled() bool {
	return model.options.clock().Before(model.resumeAt)
}

// key handles a key press.
func (model Model) key(pressed string) (tea.Model, tea.Cmd) {
	switch pressed {
	case "q", "esc", "ctrl+c":
		return model, tea.Quit
	case "r":
		if model.fatal != nil && model.options.connect != nil {
			model.fatal, model.connecting, model.loading = nil, true, true

			return model.synced(), model.options.connect()
		}

		if model.loading || model.options.load == nil {
			return model, nil
		}

		model.loading = true

		return model, model.load()
	case "v":
		model.clients = !model.clients
		model.canvas = model.canvas.Top()

		return model.synced().centered(), nil
	case "l":
		model.layout = nextLayout(model.layout)
		model.canvas = model.canvas.Top()

		return model.synced().centered(), nil
	case "c":
		if model.options.alternate != nil {
			model.alternate = !model.alternate
		}

		return model.synced(), nil
	}

	model.canvas, _ = model.canvas.Scrolled(pressed)

	return model, nil
}

// nextLayout returns the layout after the given one in the cycle.
func nextLayout(current Layout) Layout {
	layouts := Layouts()

	for index, candidate := range layouts {
		if candidate == current {
			return layouts[(index+1)%len(layouts)]
		}
	}

	return layouts[0]
}

// theme returns the theme currently drawn with.
func (model Model) theme() theme.Theme {
	if model.alternate && model.options.alternate != nil {
		return *model.options.alternate
	}

	return model.options.theme
}

// Theme returns the theme the model currently renders with.
func (model Model) Theme() theme.Theme {
	return model.theme()
}

// centered returns the model with its drawing centered on its root.
func (model Model) centered() Model {
	model.canvas = model.canvas.Centered()

	return model
}

// synced returns the model with its canvas sized to the screen and
// holding the current drawing, so scrolling knows its bounds. The drawing
// is built here, when something that it shows changed, and never while
// scrolling.
func (model Model) synced() Model {
	width := max(1, model.width)
	chrome := layout.Height(model.head(width)) + 1

	model.canvas = model.canvas.Sized(width, model.height-chrome)
	model.canvas = model.canvas.Holding(model.drawing(width))

	return model
}

// drawing renders the topology, or the loading note before the first data.
func (model Model) drawing(width int) string {
	if model.fatal != nil {
		message := notice.Error(model.theme(), model.fatal.Error(), model.fatal.Advice(), nil).Render(max(1, min(width, errorWidth)))
		hint := model.theme().Style(theme.ToneMuted).Render("Press r to retry, or q to quit.")

		return layout.Rows(1, "", message, hint)
	}

	if model.snapshot.Loading(dashboard.PartDevices) {
		return skeleton.Render(model.theme(), width, model.canvas.Height())
	}

	site := Site{
		Tree: topology.Build(model.snapshot.Devices, model.snapshot.Clients, topology.Options{Clients: model.clients}),
		WANs: model.snapshot.Stats.WANs,
	}

	return Drawing(model.theme(), site, width, Options{Layout: model.layout})
}

// head draws the header and, when the last refresh failed, the banner.
func (model Model) head(width int) string {
	items := []header.Item{}

	switch {
	case model.fatal != nil:
		items = append(items, header.Item{Text: "not connected", Tone: theme.ToneDanger})
	case model.Cached():
		note := "cached " + format.Since(model.options.clock(), model.cachedAt)
		if model.loading {
			note += model.theme().Glyphs.Between() + "refreshing"
		}

		items = append(items, header.Item{Text: note, Tone: theme.ToneWarning})
	case model.snapshot.Empty():
		items = append(items, header.Item{Text: "connecting" + model.theme().Glyphs.Dots()})
	default:
		items = append(items, header.Item{Text: "updated " + model.snapshot.FetchedAt.Format(clockLayout)})
	}

	lines := []string{header.New(model.theme(),
		header.WithApplication("Topology"),
		header.WithContext(model.options.contextName),
		header.WithSite(model.options.siteName),
		header.WithItems(items...),
		header.WithFill(true),
	).Render(width)}

	if model.failure != "" {
		message := "The last refresh failed; showing the last good data."
		if model.snapshot.Empty() {
			message = "No data yet; retrying in " + model.options.refresh.String() + "."
		}

		lines = append(lines, notice.Warning(model.theme(), message, model.failure).Render(width))
	}

	return strings.Join(lines, "\n")
}

// View draws the screen.
func (model Model) View() tea.View {
	width := max(1, model.width)

	clientsLabel := "show clients"
	if model.clients {
		clientsLabel = "hide clients"
	}

	state := "every " + model.options.refresh.String()

	switch {
	case model.fatal != nil:
		state = "not connected"
	case model.connecting:
		state = "connecting" + model.theme().Glyphs.Dots()
	case model.loading:
		state = "refreshing" + model.theme().Glyphs.Dots()
	case model.Throttled():
		state = "throttled, next refresh in " + model.resumeAt.Sub(model.options.clock()).Round(time.Second).String()
	}

	if hint := model.canvas.Hint(model.theme().Glyphs); hint != "" {
		state = hint + model.theme().Glyphs.Between() + state
	}

	bindings := []footer.Binding{
		{Key: "q", Label: "quit"},
		{Key: "v", Label: clientsLabel},
		{Key: "l", Label: "layout: " + string(model.layout)},
		{Key: scrollKeys(model.theme().Glyphs), Label: "scroll"},
		{Key: "pgup/pgdn", Label: "page"},
		{Key: "r", Label: "refresh"},
		{Key: "c", Label: "dark/light"},
	}

	if model.fatal != nil {
		bindings = []footer.Binding{{Key: "r", Label: "retry"}, {Key: "q", Label: "quit"}}
	}

	foot := footer.New(model.theme(), footer.WithBindings(bindings...), footer.WithStatus(state)).Render(width)

	view := tea.NewView(strings.Join([]string{model.head(width), model.canvas.View(), foot}, "\n"))
	view.AltScreen = true
	view.WindowTitle = "UniFi Topology"

	return view
}
