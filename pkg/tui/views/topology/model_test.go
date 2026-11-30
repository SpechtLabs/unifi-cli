package topology_test

import (
	"image/color"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard/dashboardtest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	topologyview "github.com/spechtlabs/unifi-cli/pkg/tui/views/topology"
)

// update delivers a message and returns the updated model and command.
func update(t *testing.T, model topologyview.Model, msg tea.Msg) (topologyview.Model, tea.Cmd) {
	t.Helper()

	next, cmd := model.Update(msg)

	typed, isModel := next.(topologyview.Model)
	if !isModel {
		t.Fatalf("Update returned %T, want topology.Model", next)
	}

	return typed, cmd
}

// key builds the message of a key press.
func key(name string) tea.KeyPressMsg {
	switch name {
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	}

	return tea.KeyPressMsg{Code: rune(name[0]), Text: name}
}

// content returns the stripped screen.
func content(model topologyview.Model) string {
	return tuitest.Strip(model.View().Content)
}

// loadedModel returns a 120x30 model holding the demo data and the number
// of loads it asked for.
func loadedModel(t *testing.T) (topologyview.Model, *int) {
	t.Helper()

	snapshot := dashboardtest.Local(t)
	loads := 0

	model := topologyview.NewModel(
		topologyview.WithTheme(tuitest.Theme()),
		topologyview.WithContextName("home"),
		topologyview.WithSiteName("Default"),
		topologyview.WithLoader(func() tea.Cmd {
			loads++

			return func() tea.Msg { return nil }
		}),
	)

	model, _ = update(t, model, tea.WindowSizeMsg{Width: 120, Height: 30})
	model, _ = update(t, model, topologyview.LoadedMsg{Snapshot: snapshot})

	return model, &loads
}

func TestModelLoadsAndDraws(t *testing.T) {
	t.Parallel()

	fresh := topologyview.NewModel(topologyview.WithTheme(tuitest.Theme()))
	if !strings.Contains(content(fresh), "UniFi Topology") || !strings.Contains(content(fresh), "connecting…") || !strings.Contains(content(fresh), "░░░░") || !fresh.View().AltScreen {
		t.Errorf("a fresh model does not show the loading state full-screen:\n%s", content(fresh))
	}

	model, _ := loadedModel(t)
	screen := content(model)

	for _, want := range []string{"UniFi Topology", "home · Default", "updated 20:30:00", "Nordlicht Fiber", "Dream Machine Pro Max", "v show clients", "l layout: auto"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen lacks %q:\n%s", want, screen)
		}
	}

	componenttest.AssertFits(t, screen, 120)
	componenttest.AssertHeight(t, model.View().Content, 30)
	tuitest.Golden(t, "screen-watch", model.View().Content)
}

func TestModelKeys(t *testing.T) {
	t.Parallel()

	model, loads := loadedModel(t)

	model, _ = update(t, model, key("down"))
	model, _ = update(t, model, key("down"))

	if model.Offset() != 2 {
		t.Errorf("offset = %d after two downs, want 2", model.Offset())
	}

	model, _ = update(t, model, key("up"))
	model, _ = update(t, model, key("pgdown"))

	if model.Offset() <= 1 {
		t.Errorf("offset = %d after page down", model.Offset())
	}

	model, _ = update(t, model, key("v"))
	if !model.ShowsClients() || model.Offset() != 0 || !strings.Contains(content(model), "v hide clients") {
		t.Errorf("v did not show the clients from the top: clients=%v offset=%d", model.ShowsClients(), model.Offset())
	}

	model, _ = update(t, model, key("l"))
	model, _ = update(t, model, key("l"))

	if model.Layout() != topologyview.LayoutTree || !strings.Contains(content(model), "└─") {
		t.Errorf("two l did not reach the tree layout: %q", model.Layout())
	}

	model, cmd := update(t, model, key("r"))
	if cmd == nil || !model.Loading() || *loads != 1 {
		t.Errorf("r did not start a load: loading=%v loads=%d", model.Loading(), *loads)
	}

	for _, quit := range []string{"q", "esc"} {
		_, quitCmd := update(t, model, key(quit))
		if quitCmd == nil {
			t.Fatalf("%s returns no command", quit)
		}

		if _, quits := quitCmd().(tea.QuitMsg); !quits {
			t.Errorf("%s does not quit", quit)
		}
	}
}

func TestModelFailedRefresh(t *testing.T) {
	t.Parallel()

	model, _ := loadedModel(t)
	model, _ = update(t, model, topologyview.LoadedMsg{Err: humane.New("The controller did not answer.", "Check the connection.")})

	screen := content(model)
	for _, want := range []string{"The last refresh failed", "The controller did not answer.", "Dream Machine Pro Max"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen lacks %q after a failed refresh", want)
		}
	}

	componenttest.AssertHeight(t, model.View().Content, 30)
}

func TestModelCentersAWideDiagramOnItsRoot(t *testing.T) {
	t.Parallel()

	model, _ := loadedModel(t)
	if model.HorizontalOffset() != 0 || strings.Contains(content(model), "more: ←") {
		t.Fatalf("a diagram that fits is scrolled to column %d", model.HorizontalOffset())
	}

	model, _ = update(t, model, key("l"))
	model, _ = update(t, model, key("v"))

	if model.Layout() != topologyview.LayoutDiagram || model.HorizontalOffset() == 0 {
		t.Fatalf("the wide diagram with clients opens at the left edge (layout %q)", model.Layout())
	}

	screen := content(model)
	top := strings.Split(screen, "\n")[1]

	indent, _, found := strings.Cut(top, "╭")
	if !found {
		t.Fatalf("the root is not on the first line of the screen:\n%s", screen)
	}

	middle := len([]rune(indent)) + len([]rune(strings.TrimSpace(top)))/2
	if middle < 50 || middle > 70 {
		t.Errorf("the root is centered at column %d of 120", middle)
	}

	for _, want := range []string{"Nordlicht Fiber", "more: ← → ↓"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen lacks %q:\n%s", want, screen)
		}
	}

	componenttest.AssertFits(t, screen, 120)
	tuitest.Golden(t, "screen-watch-clients", model.View().Content)

	before := model.HorizontalOffset()

	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyLeft})
	if model.HorizontalOffset() >= before {
		t.Errorf("left did not scroll: %d -> %d", before, model.HorizontalOffset())
	}

	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyRight})
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyRight})

	if model.HorizontalOffset() <= before {
		t.Errorf("right did not scroll: %d -> %d", before, model.HorizontalOffset())
	}

	scrolled := model.HorizontalOffset()

	snapshot := dashboardtest.Local(t)
	model, _ = update(t, model, topologyview.LoadedMsg{Snapshot: snapshot})

	if model.HorizontalOffset() != scrolled {
		t.Errorf("a refresh moved the view from column %d to %d", scrolled, model.HorizontalOffset())
	}
}

func TestModelTogglesTheColorScheme(t *testing.T) {
	t.Parallel()

	light := theme.Default(theme.Light)
	model := topologyview.NewModel(topologyview.WithTheme(tuitest.Theme()), topologyview.WithAlternateTheme(light))

	if model.Theme().Scheme != theme.Dark || !strings.Contains(content(model), "c dark/light") {
		t.Fatalf("the model does not start dark with the hint: %q", model.Theme().Scheme)
	}

	model, _ = update(t, model, key("c"))
	if model.Theme().Scheme != theme.Light {
		t.Errorf("c did not switch to the light scheme")
	}

	model, _ = update(t, model, key("c"))
	if model.Theme().Scheme != theme.Dark {
		t.Errorf("a second c did not switch back")
	}

	plain := topologyview.NewModel(topologyview.WithTheme(tuitest.Theme()))
	plain, _ = update(t, plain, key("c"))

	if plain.Theme().Scheme != theme.Dark || plain.ShowsClients() {
		t.Error("without an alternate theme c must do nothing")
	}
}

func TestModelFirstFrameAndProgressiveLoad(t *testing.T) {
	t.Parallel()

	full := dashboardtest.Local(t)

	model := topologyview.NewModel(
		topologyview.WithTheme(tuitest.Theme()),
		topologyview.WithContextName("home"),
		topologyview.WithSiteName("Default"),
		topologyview.WithClients(true),
		topologyview.WithLoader(func() tea.Cmd { return func() tea.Msg { return nil } }),
	)
	model, _ = update(t, model, tea.WindowSizeMsg{Width: 120, Height: 30})

	first := content(model)
	for _, want := range []string{"UniFi Topology  home · Default", "connecting…", "░░░░░░", "q quit", "refreshing…"} {
		if !strings.Contains(first, want) {
			t.Errorf("the first frame lacks %q:\n%s", want, first)
		}
	}

	componenttest.AssertHeight(t, model.View().Content, 30)
	tuitest.Golden(t, "screen-watch-loading", model.View().Content)

	devicesOnly := full
	devicesOnly.Clients = nil
	devicesOnly.Stats.WANs = nil
	devicesOnly.Pending = map[dashboard.Part]bool{dashboard.PartClients: true, dashboard.PartStats: true}

	model, cmd := update(t, model, topologyview.LoadedMsg{Snapshot: devicesOnly, Next: func() tea.Msg { return nil }})
	if cmd == nil || !model.Loading() {
		t.Fatal("a partial message must keep the load going")
	}

	partial := content(model)
	if !strings.Contains(partial, "Dream Machine Pro Max") || strings.Contains(partial, "Gaming PC") || strings.Contains(partial, "░░░░░░") {
		t.Errorf("the devices must be drawn as soon as they arrive, before the clients:\n%s", partial)
	}

	model, cmd = update(t, model, topologyview.LoadedMsg{Snapshot: full})
	if cmd != nil || model.Loading() {
		t.Error("the last message did not end the load")
	}

	if top := content(model); !strings.Contains(top, "Nordlicht Fiber") {
		t.Errorf("the WANs did not fill in:\n%s", top)
	}

	model, _ = update(t, model, key("G"))

	if bottom := content(model); !strings.Contains(bottom, "46 clients") {
		t.Errorf("the clients did not fill in:\n%s", bottom)
	}
}

func TestModelCachedThenFresh(t *testing.T) {
	t.Parallel()

	fresh := dashboardtest.Local(t)
	now := fresh.FetchedAt

	cached := fresh
	cached.FetchedAt = fresh.FetchedAt.Add(-10 * time.Minute)

	model := topologyview.NewModel(
		topologyview.WithTheme(tuitest.Theme()),
		topologyview.WithCached(cached),
		topologyview.WithClock(func() time.Time { return now }),
		topologyview.WithLoader(func() tea.Cmd { return func() tea.Msg { return nil } }),
	)
	model, _ = update(t, model, tea.WindowSizeMsg{Width: 120, Height: 30})

	first := content(model)
	if !model.Cached() || !strings.Contains(first, "cached 10m ago · refreshing") || !strings.Contains(first, "Dream Machine Pro Max") {
		t.Errorf("the first frame does not draw the cached topology with its marker:\n%s", first)
	}

	model, _ = update(t, model, topologyview.LoadedMsg{Snapshot: fresh})
	if model.Cached() || strings.Contains(content(model), "cached") || !strings.Contains(content(model), "updated 20:30:00") {
		t.Errorf("fresh data did not replace the cache marker:\n%s", content(model))
	}
}

func TestModelTicksNeverOverlapAndBackOff(t *testing.T) {
	t.Parallel()

	full := dashboardtest.Local(t)
	now := full.FetchedAt
	loads := 0

	model := topologyview.NewModel(
		topologyview.WithTheme(tuitest.Theme()),
		topologyview.WithClock(func() time.Time { return now }),
		topologyview.WithRefresh(5*time.Second),
		topologyview.WithLoader(func() tea.Cmd {
			loads++

			return func() tea.Msg { return nil }
		}),
	)

	model, _ = update(t, model, topologyview.TickForTest())
	if loads != 0 {
		t.Fatalf("a tick during the first load started %d more loads", loads)
	}

	model, _ = update(t, model, topologyview.LoadedMsg{Snapshot: full})
	model, _ = update(t, model, topologyview.TickForTest())
	model, _ = update(t, model, topologyview.TickForTest())

	if loads != 1 {
		t.Fatalf("two ticks after the load started %d loads, want 1", loads)
	}

	model, _ = update(t, model, topologyview.LoadedMsg{
		Snapshot: dashboard.Snapshot{Throttled: true},
		Err:      humane.New("The controller is rate limiting requests.", "Wait a minute."),
	})

	shown := content(model)
	if !model.Throttled() || !strings.Contains(shown, "throttled, next refresh in 10s") || strings.Contains(shown, "The last refresh failed") || !strings.Contains(shown, "Dream Machine Pro Max") {
		t.Errorf("throttling must pause quietly and keep the drawing:\n%s", shown)
	}

	model, _ = update(t, model, topologyview.TickForTest())
	if loads != 1 {
		t.Error("a tick during the pause started a load")
	}

	now = now.Add(11 * time.Second)

	model, _ = update(t, model, topologyview.TickForTest())
	if loads != 2 || !model.Loading() {
		t.Errorf("the tick after the pause did not refresh: %d loads", loads)
	}
}

func TestModelConnectsInsideTheProgram(t *testing.T) {
	t.Parallel()

	full := dashboardtest.Local(t)
	connects, loads, lookups := 0, 0, 0

	model := topologyview.NewModel(
		topologyview.WithTheme(tuitest.Theme()),
		topologyview.WithContextName("home"),
		topologyview.WithSiteName("Default"),
		topologyview.WithConnector(func() tea.Cmd {
			connects++

			return func() tea.Msg { return nil }
		}),
	)
	model, _ = update(t, model, tea.WindowSizeMsg{Width: 120, Height: 30})

	if first := content(model); !strings.Contains(first, "home · Default") || !strings.Contains(first, "connecting…") || !strings.Contains(first, "░░░░") {
		t.Errorf("the frame before the connection is not the loading frame:\n%s", first)
	}

	failure := humane.New("The controller refused the connection.", "Check the address with `unifi ctx get`.")

	model, cmd := update(t, model, topologyview.ConnectedMsg{Err: failure})
	if cmd != nil || model.Err() == nil || model.Loading() {
		t.Fatal("a failed connection must stop and keep its error")
	}

	failed := content(model)
	for _, want := range []string{"The controller refused the connection.", "Check the address with `unifi ctx get`.", "Press r to retry, or q to quit.", "r retry", "not connected"} {
		if !strings.Contains(failed, want) {
			t.Errorf("the error screen lacks %q:\n%s", want, failed)
		}
	}

	componenttest.AssertHeight(t, model.View().Content, 30)
	tuitest.Golden(t, "screen-watch-connect-failed", model.View().Content)

	model, _ = update(t, model, topologyview.TickForTest())

	model, cmd = update(t, model, key("r"))
	if cmd == nil || connects != 1 || model.Err() != nil {
		t.Fatalf("r did not connect again: connects=%d", connects)
	}

	model, cmd = update(t, model, topologyview.ConnectedMsg{
		ContextName: "home",
		SiteName:    "Default",
		Load: func() tea.Cmd {
			loads++

			return func() tea.Msg { return nil }
		},
		Lookup: func() tea.Cmd {
			lookups++

			return func() tea.Msg { return nil }
		},
	})
	if cmd == nil || loads != 1 || lookups != 1 || !model.Loading() {
		t.Fatalf("connecting did not start the load and the cache lookup: loads=%d lookups=%d", loads, lookups)
	}

	cached := full
	cached.FetchedAt = full.FetchedAt.Add(-time.Hour)

	model, _ = update(t, model, topologyview.CachedMsg{Snapshot: cached, Found: true})
	if !model.Cached() || !strings.Contains(content(model), "Dream Machine Pro Max") || !strings.Contains(content(model), "cached") {
		t.Errorf("the cached topology was not drawn:\n%s", content(model))
	}

	model, _ = update(t, model, topologyview.LoadedMsg{Snapshot: full})
	model, _ = update(t, model, topologyview.CachedMsg{Snapshot: cached, Found: true})

	if model.Cached() || model.Loading() {
		t.Error("fresh data must replace the cache, and a late cache answer must not come back")
	}
}

func TestModelFollowsTheTerminalBackground(t *testing.T) {
	t.Parallel()

	light := theme.Default(theme.Light)
	white := tea.BackgroundColorMsg{Color: color.White}

	fixed := topologyview.NewModel(topologyview.WithTheme(tuitest.Theme()), topologyview.WithAlternateTheme(light))
	fixed, _ = update(t, fixed, white)

	if fixed.Theme().Scheme != theme.Dark {
		t.Error("without scheme detection the background color must not change the scheme")
	}

	detecting := topologyview.NewModel(topologyview.WithTheme(tuitest.Theme()), topologyview.WithAlternateTheme(light), topologyview.WithSchemeDetection(true))
	detecting, _ = update(t, detecting, white)

	if detecting.Theme().Scheme != theme.Light {
		t.Error("a light background did not select the light theme")
	}

	detecting, _ = update(t, detecting, tea.BackgroundColorMsg{Color: color.Black})
	if detecting.Theme().Scheme != theme.Dark {
		t.Error("a dark background did not select the dark theme")
	}
}
