package topology

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/topology"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/footer"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/header"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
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

// horizontalStep is the number of cells left and right scroll.
const horizontalStep = 8

// clockLayout is how the header shows the time of the last refresh.
const clockLayout = "15:04:05"

// Data is what the interactive topology draws: the raw devices and clients,
// so the tree can be rebuilt when clients are toggled.
type Data struct {
	// Devices lists the site's devices.
	Devices []api.Device

	// Clients lists the connected clients.
	Clients []api.Client

	// WANs lists the gateway's internet connections.
	WANs []api.WAN

	// FetchedAt is when the data was fetched.
	FetchedAt time.Time
}

// LoadedMsg reports the outcome of a load. The injected loader's command
// returns it.
type LoadedMsg struct {
	// Data is the loaded data. It is ignored when Err is set.
	Data Data

	// Err is why loading failed, nil when it worked.
	Err humane.Error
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

// Model is the interactive topology of `unifi topology --watch`: the
// diagram in a scrollable viewport, refreshed automatically.
type Model struct {
	options modelOptions

	width  int
	height int

	data    Data
	loaded  bool
	loading bool
	failure string

	clients   bool
	layout    Layout
	alternate bool

	viewport viewport.Model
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

	model := Model{
		options:  options,
		width:    initialWidth,
		height:   initialHeight,
		clients:  options.clients,
		layout:   options.layout,
		viewport: viewport.New(),
	}

	model.viewport.SetHorizontalStep(horizontalStep)

	return model.synced().centered()
}

// Init starts the first load and the refresh timer.
func (model Model) Init() tea.Cmd {
	return tea.Batch(model.load(), model.tick())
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

// ShowsClients reports whether clients are drawn.
func (model Model) ShowsClients() bool {
	return model.clients
}

// Layout returns the layout being drawn.
func (model Model) Layout() Layout {
	return model.layout
}

// Loading reports whether a load is in flight.
func (model Model) Loading() bool {
	return model.loading
}

// Offset returns the line the viewport is scrolled to.
func (model Model) Offset() int {
	return model.viewport.YOffset()
}

// Update handles one message.
func (model Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch typed := msg.(type) {
	case tea.WindowSizeMsg:
		model.width, model.height = typed.Width, typed.Height

		return model.synced().centered(), nil
	case tickMsg:
		if model.loading || model.options.load == nil {
			return model, model.tick()
		}

		model.loading = true

		return model, tea.Batch(model.load(), model.tick())
	case LoadedMsg:
		model.loading = false

		if typed.Err != nil {
			model.failure = typed.Err.Error()

			return model.synced(), nil
		}

		first := !model.loaded
		model.data, model.loaded, model.failure = typed.Data, true, ""

		if first {
			return model.synced().centered(), nil
		}

		return model.synced(), nil
	case tea.KeyPressMsg:
		return model.key(typed.String())
	}

	return model, nil
}

// key handles a key press.
func (model Model) key(pressed string) (tea.Model, tea.Cmd) {
	switch pressed {
	case "q", "esc", "ctrl+c":
		return model, tea.Quit
	case "r":
		if model.loading || model.options.load == nil {
			return model, nil
		}

		model.loading = true

		return model, model.load()
	case "v":
		model.clients = !model.clients
		model.viewport.GotoTop()

		return model.synced().centered(), nil
	case "l":
		model.layout = nextLayout(model.layout)
		model.viewport.GotoTop()

		return model.synced().centered(), nil
	case "c":
		if model.options.alternate != nil {
			model.alternate = !model.alternate
		}

		return model.synced(), nil
	}

	return model.scrolled(pressed), nil
}

// scrolled handles the keys that move the viewport.
func (model Model) scrolled(pressed string) Model {
	switch pressed {
	case "up", "k":
		model.viewport.ScrollUp(1)
	case "down", "j":
		model.viewport.ScrollDown(1)
	case "left", "h":
		model.viewport.ScrollLeft(horizontalStep)
	case "right":
		model.viewport.ScrollRight(horizontalStep)
	case "pgup":
		model.viewport.PageUp()
	case "pgdown", "space":
		model.viewport.PageDown()
	case "home", "g":
		model.viewport.GotoTop()
	case "end", "G":
		model.viewport.GotoBottom()
	}

	return model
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

// HorizontalOffset returns the column the viewport is scrolled to.
func (model Model) HorizontalOffset() int {
	return model.viewport.XOffset()
}

// centered returns the model scrolled horizontally so that the root of the
// drawing, the internet above the gateway, sits in the middle of the
// screen. A drawing that fits the screen is not scrolled.
func (model Model) centered() Model {
	content := model.viewport.GetContent()
	width := model.viewport.Width()

	if layout.Width(content) <= width {
		model.viewport.SetXOffset(0)

		return model
	}

	first, _, _ := strings.Cut(ansi.Strip(content), "\n")
	trimmed := strings.TrimLeft(first, " ")
	root := format.Width(first) - format.Width(trimmed) + format.Width(strings.TrimRight(trimmed, " "))/2

	model.viewport.SetXOffset(max(0, min(root-width/2, layout.Width(content)-width)))

	return model
}

// scrollHint names the directions in which the drawing continues beyond
// the screen, as in "more: ← → ↓", or "" when all of it is visible.
func (model Model) scrollHint() string {
	glyphs := model.theme().Glyphs
	left, right := "←", "→"

	if glyphs.Set == theme.GlyphsASCII {
		left, right = "<", ">"
	}

	directions := []string{}

	if model.viewport.XOffset() > 0 {
		directions = append(directions, left)
	}

	if model.viewport.XOffset()+model.viewport.Width() < layout.Width(model.viewport.GetContent()) {
		directions = append(directions, right)
	}

	if !model.viewport.AtTop() {
		directions = append(directions, glyphs.ArrowUp)
	}

	if !model.viewport.AtBottom() {
		directions = append(directions, glyphs.ArrowDown)
	}

	if len(directions) == 0 {
		return ""
	}

	return "more: " + strings.Join(directions, " ")
}

// synced returns the model with its viewport sized to the screen and
// holding the current drawing, so scrolling knows its bounds.
func (model Model) synced() Model {
	width := max(1, model.width)
	chrome := layout.Height(model.head(width)) + 1

	model.viewport.SetWidth(width)
	model.viewport.SetHeight(max(1, model.height-chrome))
	model.viewport.SetContent(model.drawing(width))

	return model
}

// drawing renders the topology, or the loading note before the first data.
func (model Model) drawing(width int) string {
	if !model.loaded {
		if model.failure != "" {
			return notice.Info(model.theme(), "Waiting for the controller. The topology retries every "+model.options.refresh.String()+".",
				"Press r to retry now, or q to quit.").Render(width)
		}

		return notice.Info(model.theme(), "Loading the topology…").Render(width)
	}

	site := Site{
		Tree: topology.Build(model.data.Devices, model.data.Clients, topology.Options{Clients: model.clients}),
		WANs: model.data.WANs,
	}

	// The drawing may be wider than the screen: the viewport scrolls it.
	natural := Render(model.theme(), site, 0, Options{Layout: model.layout})
	if model.layout == LayoutAuto || layout.Width(natural) <= width {
		return Render(model.theme(), site, width, Options{Layout: model.layout})
	}

	return natural
}

// head draws the header and, when the last refresh failed, the banner.
func (model Model) head(width int) string {
	items := []header.Item{}
	if model.loaded {
		items = append(items, header.Item{Text: "updated " + model.data.FetchedAt.Format(clockLayout)})
	}

	lines := []string{header.New(model.theme(),
		header.WithApplication("Topology"),
		header.WithContext(model.options.contextName),
		header.WithSite(model.options.siteName),
		header.WithItems(items...),
		header.WithFill(true),
	).Render(width)}

	if model.failure != "" {
		lines = append(lines, notice.Warning(model.theme(), "The last refresh failed; showing the last good data.", model.failure).Render(width))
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
	if model.loading {
		state = "refreshing…"
	}

	if hint := model.scrollHint(); hint != "" {
		state = hint + " · " + state
	}

	foot := footer.New(model.theme(),
		footer.WithBindings(
			footer.Binding{Key: "q", Label: "quit"},
			footer.Binding{Key: "v", Label: clientsLabel},
			footer.Binding{Key: "l", Label: "layout: " + string(model.layout)},
			footer.Binding{Key: "↑/↓/←/→", Label: "scroll"},
			footer.Binding{Key: "pgup/pgdn", Label: "page"},
			footer.Binding{Key: "r", Label: "refresh"},
			footer.Binding{Key: "c", Label: "dark/light"},
		),
		footer.WithStatus(state),
	).Render(width)

	body := layout.Box(model.viewport.View(), width, model.viewport.Height())

	view := tea.NewView(strings.Join([]string{model.head(width), body, foot}, "\n"))
	view.AltScreen = true
	view.WindowTitle = "UniFi Topology"

	return view
}
