package dashboard_test

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard/dashboardtest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	dashboardview "github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard"
)

// loads counts the loads a model asked for, per site.
type loads struct {
	sites []string
}

// loader returns a LoadFunc that records the request and answers nothing:
// tests deliver LoadedMsg themselves.
func (loads *loads) loader() dashboardview.LoadFunc {
	return func(site api.Site) tea.Cmd {
		loads.sites = append(loads.sites, site.Name)

		return func() tea.Msg { return nil }
	}
}

// press sends a key to a model and returns the updated model and command.
func press(t *testing.T, model dashboardview.Model, key string) (dashboardview.Model, tea.Cmd) {
	t.Helper()

	msg := tea.KeyPressMsg{}

	switch key {
	case "tab":
		msg = tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		msg = tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	case "down":
		msg = tea.KeyPressMsg{Code: tea.KeyDown}
	case "up":
		msg = tea.KeyPressMsg{Code: tea.KeyUp}
	case "ctrl+c":
		msg = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	default:
		msg = tea.KeyPressMsg{Code: rune(key[0]), Text: key}
	}

	if msg.String() != key {
		t.Fatalf("the test key %q is spelled %q by bubbletea", key, msg.String())
	}

	return send(t, model, msg)
}

// send delivers a message and returns the updated model and command.
func send(t *testing.T, model dashboardview.Model, msg tea.Msg) (dashboardview.Model, tea.Cmd) {
	t.Helper()

	next, cmd := model.Update(msg)

	typed, isModel := next.(dashboardview.Model)
	if !isModel {
		t.Fatalf("Update returned %T, want dashboard.Model", next)
	}

	return typed, cmd
}

// screen returns the stripped screen of a model.
func screen(model dashboardview.Model) string {
	return tuitest.Strip(model.View().Content)
}

// isQuit reports whether a command quits the program.
func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}

	_, quits := cmd().(tea.QuitMsg)

	return quits
}

// ready returns a model sized to 140x48 that has received the demo
// snapshot, and the record of its loads.
func ready(t *testing.T) (dashboardview.Model, *loads, dashboard.Snapshot) {
	t.Helper()

	snapshot := dashboardtest.Cloud(t)
	record := &loads{}
	sites := []api.Site{snapshot.Site, {ID: "lake", Name: "Lake House", InternalReference: "lake"}}

	model := dashboardview.NewModel(
		dashboardview.WithLoader(record.loader()),
		dashboardview.WithSites(sites),
		dashboardview.WithSite(snapshot.Site),
		dashboardview.WithContextName("home"),
		dashboardview.WithRefresh(5*time.Second),
		dashboardview.WithThemes([]dashboardview.ThemeChoice{
			{Name: "unifi", Dark: theme.Default(theme.Dark), Light: theme.Default(theme.Light)},
			{Name: "plain", Dark: tuitest.ASCIITheme(), Light: tuitest.ASCIITheme()},
		}),
	)

	model, _ = send(t, model, tea.WindowSizeMsg{Width: 140, Height: 48})
	model, _ = send(t, model, dashboardview.LoadedMsg{Site: snapshot.Site, Snapshot: snapshot})

	return model, record, snapshot
}

func TestModelLoadingAndFirstSnapshot(t *testing.T) {
	t.Parallel()

	snapshot := dashboardtest.Cloud(t)
	record := &loads{}
	model := dashboardview.NewModel(dashboardview.WithLoader(record.loader()), dashboardview.WithSite(snapshot.Site), dashboardview.WithContextName("home"))

	if cmd := model.Init(); cmd == nil {
		t.Fatal("Init returns no command: nothing would load")
	}

	model, _ = send(t, model, tea.WindowSizeMsg{Width: 120, Height: 40})

	view := model.View()
	if !view.AltScreen {
		t.Error("the dashboard does not use the alternate screen")
	}

	loading := screen(model)
	for _, want := range []string{"Loading the dashboard of Default", "home · Default", "1 Overview", "q quit"} {
		if !strings.Contains(loading, want) {
			t.Errorf("the loading screen lacks %q:\n%s", want, loading)
		}
	}

	componenttest.AssertFits(t, loading, 120)
	componenttest.AssertHeight(t, model.View().Content, 40)

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: snapshot.Site, Snapshot: snapshot})

	loaded := screen(model)
	for _, want := range []string{"Traffic", "Health", "Devices", "Nordlicht Fiber", "updated 20:30:00"} {
		if !strings.Contains(loaded, want) {
			t.Errorf("the dashboard lacks %q after the first snapshot", want)
		}
	}

	componenttest.AssertFits(t, loaded, 120)
	componenttest.AssertHeight(t, model.View().Content, 40)

	if len(model.Snapshot().Live) != 1 {
		t.Errorf("the model recorded %d live samples, want 1", len(model.Snapshot().Live))
	}
}

func TestModelRefresh(t *testing.T) {
	t.Parallel()

	model, record, snapshot := ready(t)

	model, cmd := press(t, model, "r")
	if cmd == nil || !model.Loading() || len(record.sites) != 1 {
		t.Fatalf("r did not start a load: loading=%v loads=%v", model.Loading(), record.sites)
	}

	if !strings.Contains(screen(model), "refreshing…") {
		t.Error("the footer does not show the refresh in flight")
	}

	model, _ = press(t, model, "r")
	if len(record.sites) != 1 {
		t.Error("a second r started a second load while the first is in flight")
	}

	later := snapshot
	later.FetchedAt = snapshot.FetchedAt.Add(5 * time.Second)

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: snapshot.Site, Snapshot: later})
	if model.Loading() || len(model.Snapshot().Live) != 2 {
		t.Errorf("after the refresh: loading=%v live=%d, want false and 2", model.Loading(), len(model.Snapshot().Live))
	}

	if !strings.Contains(screen(model), "updated 20:30:05") {
		t.Error("the header does not show the new refresh time")
	}
}

func TestModelFailedRefreshKeepsData(t *testing.T) {
	t.Parallel()

	model, _, snapshot := ready(t)

	model, _ = send(t, model, dashboardview.LoadedMsg{
		Site: snapshot.Site,
		Err:  humane.New("The controller did not answer in time.", "Check the network connection."),
	})

	failed := screen(model)
	for _, want := range []string{"The last refresh failed", "The controller did not answer in time.", "Traffic", "Nordlicht Fiber"} {
		if !strings.Contains(failed, want) {
			t.Errorf("after a failed refresh the screen lacks %q", want)
		}
	}

	componenttest.AssertHeight(t, model.View().Content, 48)

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: snapshot.Site, Snapshot: snapshot})
	if strings.Contains(screen(model), "The last refresh failed") {
		t.Error("the banner stays after a successful refresh")
	}
}

func TestModelFirstLoadFails(t *testing.T) {
	t.Parallel()

	model := dashboardview.NewModel(dashboardview.WithSite(api.Site{Name: "Default"}))
	model, _ = send(t, model, dashboardview.LoadedMsg{Site: api.Site{Name: "Default"}, Err: humane.New("The controller is unreachable.", "Check the address.")})

	failed := screen(model)
	for _, want := range []string{"The controller is unreachable.", "Waiting for the controller", "Press r to retry"} {
		if !strings.Contains(failed, want) {
			t.Errorf("the screen lacks %q:\n%s", want, failed)
		}
	}
}

func TestModelTick(t *testing.T) {
	t.Parallel()

	model, record, _ := ready(t)

	for _, msg := range dashboardview.TickForTest() {
		var cmd tea.Cmd

		model, cmd = send(t, model, msg)
		if cmd == nil {
			t.Fatal("a tick does not re-arm the timer")
		}
	}

	if !model.Loading() || len(record.sites) != 1 {
		t.Errorf("two ticks: loading=%v loads=%d, want one load in flight", model.Loading(), len(record.sites))
	}
}

func TestModelQuitKeys(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"q", "ctrl+c", "esc"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			model, _, _ := ready(t)

			if _, cmd := press(t, model, key); !isQuit(cmd) {
				t.Errorf("%s does not quit", key)
			}
		})
	}
}

func TestModelFocusAndZoom(t *testing.T) {
	t.Parallel()

	model, _, _ := ready(t)
	plain := model.View().Content

	model, _ = press(t, model, "tab")
	model, _ = press(t, model, "tab")
	model, _ = press(t, model, "tab")

	if model.Focus() != 3 {
		t.Fatalf("focus = %d after three tabs, want 3", model.Focus())
	}

	if model.View().Content == plain || tuitest.Strip(model.View().Content) != tuitest.Strip(plain) {
		t.Error("moving the focus must restyle a panel without moving anything")
	}

	model, _ = press(t, model, "shift+tab")
	if model.Focus() != 2 {
		t.Errorf("focus = %d after shift+tab, want 2", model.Focus())
	}

	model, _ = press(t, model, "tab")
	model, _ = press(t, model, "enter")

	zoomed := screen(model)
	if !model.Zoomed() || !strings.Contains(zoomed, "Traffic") || strings.Contains(zoomed, "Health") {
		t.Errorf("enter did not zoom the traffic widget to the full screen:\n%s", zoomed)
	}

	componenttest.AssertHeight(t, model.View().Content, 48)

	model, cmd := press(t, model, "esc")
	if model.Zoomed() || isQuit(cmd) {
		t.Error("esc must leave the zoom, not quit")
	}

	model, _ = press(t, model, "up")
	if model.Focus() != 2 {
		t.Errorf("focus = %d after up, want 2", model.Focus())
	}

	for range 20 {
		model, _ = press(t, model, "down")
	}

	if model.Focus() < 0 || model.Focus() >= 10 {
		t.Errorf("focus %d left the widgets", model.Focus())
	}
}

func TestModelScrollsToFocus(t *testing.T) {
	t.Parallel()

	model, _, _ := ready(t)
	model, _ = send(t, model, tea.WindowSizeMsg{Width: 100, Height: 24})

	if !strings.Contains(screen(model), "Health") {
		t.Error("the first rows are not visible on a short screen")
	}

	for range 9 {
		model, _ = press(t, model, "tab")
	}

	scrolled := screen(model)
	if !strings.Contains(scrolled, "Events") || strings.Contains(scrolled, "Health") {
		t.Errorf("focusing the last widget did not scroll it into view:\n%s", scrolled)
	}

	componenttest.AssertHeight(t, model.View().Content, 24)
	componenttest.AssertFits(t, scrolled, 100)
}

func TestModelTabs(t *testing.T) {
	t.Parallel()

	model, _, _ := ready(t)

	model, _ = press(t, model, "2")
	if model.ActiveTab() != dashboardview.TabTopology {
		t.Fatalf("2 selected tab %d", model.ActiveTab())
	}

	topology := screen(model)
	for _, want := range []string{"Dream Machine Pro Max", "Core Switch", "10 GbE · port 11", "v clients"} {
		if !strings.Contains(topology, want) {
			t.Errorf("the topology tab lacks %q", want)
		}
	}

	if strings.Contains(topology, "Gaming PC") {
		t.Error("the topology shows clients before v was pressed")
	}

	model, _ = press(t, model, "v")
	model, _ = press(t, model, "l")
	model, _ = press(t, model, "l")

	if !strings.Contains(screen(model), "Gaming PC") || !strings.Contains(screen(model), "└─") {
		t.Errorf("v and l did not switch to the tree with clients:\n%s", screen(model))
	}

	for range 200 {
		model, _ = press(t, model, "down")
	}

	componenttest.AssertHeight(t, model.View().Content, 48)

	model, _ = press(t, model, "3")

	events := screen(model)
	if model.ActiveTab() != dashboardview.TabEvents || !strings.Contains(events, "AP Garden was disconnected.") {
		t.Errorf("the events tab does not list the events:\n%s", events)
	}

	model, _ = press(t, model, "1")
	if model.ActiveTab() != dashboardview.TabOverview || !strings.Contains(screen(model), "Top Clients") {
		t.Error("1 does not return to the overview")
	}
}

func TestModelHelpOverlay(t *testing.T) {
	t.Parallel()

	model, _, _ := ready(t)
	model, _ = press(t, model, "?")

	help := screen(model)
	for _, want := range []string{"Keys", "zoom the focused widget", "switch site", "toggle dark / light"} {
		if !strings.Contains(help, want) {
			t.Errorf("the help overlay lacks %q:\n%s", want, help)
		}
	}

	componenttest.AssertHeight(t, model.View().Content, 48)
	componenttest.AssertFits(t, help, 140)

	model, cmd := press(t, model, "esc")
	if isQuit(cmd) || strings.Contains(screen(model), "zoom the focused widget") {
		t.Error("a key must close the help, not quit")
	}
}

func TestModelThemes(t *testing.T) {
	t.Parallel()

	model, _, _ := ready(t)

	if model.Theme().Scheme != theme.Dark {
		t.Fatalf("the model starts in scheme %q", model.Theme().Scheme)
	}

	model, _ = press(t, model, "c")
	if model.Theme().Scheme != theme.Light || !strings.Contains(screen(model), "unifi light") {
		t.Errorf("c did not switch to the light scheme: %q", model.Theme().Scheme)
	}

	model, _ = press(t, model, "t")
	if model.Theme().Glyphs.Set != theme.GlyphsASCII || !strings.Contains(screen(model), "plain light") {
		t.Error("t did not switch to the next theme")
	}

	model, _ = press(t, model, "t")
	if model.Theme().Glyphs.Set != theme.GlyphsUnicode {
		t.Error("t does not cycle back to the first theme")
	}
}

func TestModelSiteSwitcher(t *testing.T) {
	t.Parallel()

	model, record, snapshot := ready(t)
	model, _ = press(t, model, "s")

	menu := screen(model)
	for _, want := range []string{"Switch site", "Default  current", "Lake House"} {
		if !strings.Contains(menu, want) {
			t.Errorf("the site switcher lacks %q:\n%s", want, menu)
		}
	}

	model, _ = press(t, model, "down")
	model, cmd := press(t, model, "enter")

	if cmd == nil || model.Site().Name != "Lake House" || len(record.sites) != 1 || record.sites[0] != "Lake House" {
		t.Fatalf("selecting a site: site=%q loads=%v", model.Site().Name, record.sites)
	}

	if !strings.Contains(screen(model), "Loading the dashboard of Lake House") {
		t.Error("switching the site does not show the loading state")
	}

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: snapshot.Site, Snapshot: snapshot})
	if !model.Snapshot().Empty() {
		t.Error("a snapshot of the previous site replaced the loading state")
	}

	lake := snapshot
	lake.Site = model.Site()

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: model.Site(), Snapshot: lake})
	if !strings.Contains(screen(model), "home · Lake House") {
		t.Error("the header does not show the new site")
	}
}

func TestModelSiteSwitcherNeedsSeveralSites(t *testing.T) {
	t.Parallel()

	snapshot := dashboardtest.Cloud(t)
	model := dashboardview.NewModel(dashboardview.WithSite(snapshot.Site), dashboardview.WithSites([]api.Site{snapshot.Site}))
	model, _ = send(t, model, dashboardview.LoadedMsg{Site: snapshot.Site, Snapshot: snapshot})
	model, _ = press(t, model, "s")

	if strings.Contains(screen(model), "Switch site") {
		t.Error("the site switcher opens on a single-site controller")
	}
}

func TestModelSurvivesTinyWindows(t *testing.T) {
	t.Parallel()

	model, _, _ := ready(t)

	for _, size := range []tea.WindowSizeMsg{{Width: 1, Height: 1}, {Width: 20, Height: 5}, {Width: 59, Height: 12}, {Width: 300, Height: 100}} {
		for _, key := range []string{"1", "?", "?", "2", "v", "3", "s", "esc", "1", "enter", "enter"} {
			model, _ = send(t, model, size)
			model, _ = press(t, model, key)

			componenttest.AssertFits(t, screen(model), size.Width)
		}
	}
}

func TestModelScreens(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		keys []string
	}{
		{name: "screen-overview"},
		{name: "screen-zoom", keys: []string{"tab", "tab", "tab", "enter"}},
		{name: "screen-topology", keys: []string{"2"}},
		{name: "screen-events", keys: []string{"3"}},
		{name: "screen-help", keys: []string{"?"}},
		{name: "screen-sites", keys: []string{"s"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			model, _, _ := ready(t)
			for _, key := range tc.keys {
				model, _ = press(t, model, key)
			}

			rendered := model.View().Content

			componenttest.AssertFits(t, rendered, 140)
			componenttest.AssertHeight(t, rendered, 48)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

// lastBodyLine returns the screen line just above the key hints.
func lastBodyLine(model dashboardview.Model) string {
	lines := strings.Split(screen(model), "\n")

	return lines[len(lines)-2]
}

func TestModelShrinksRowsToFitAShortScreen(t *testing.T) {
	t.Parallel()

	model, _, _ := ready(t)
	model, _ = send(t, model, tea.WindowSizeMsg{Width: 120, Height: 40})

	shown := screen(model)
	page := model.OverviewPage()

	if page.Above() || page.Below() {
		t.Fatalf("at 120x40 the default layout must fit by shrinking, got page %+v", page)
	}

	for _, want := range []string{"Health", "Traffic", "Top Clients", "Devices", "Events", "more ·", "+"} {
		if !strings.Contains(shown, want) {
			t.Errorf("the screen lacks %q:\n%s", want, shown)
		}
	}

	if strings.Contains(shown, "↓ more") {
		t.Error("a layout that fits must not hint at more rows")
	}

	if last := lastBodyLine(model); !strings.HasPrefix(last, "╰") || !strings.HasSuffix(last, "╯") {
		t.Errorf("the last row of panels has no bottom border: %q", last)
	}

	componenttest.AssertHeight(t, model.View().Content, 40)
	componenttest.AssertFits(t, shown, 120)
	tuitest.Golden(t, "screen-short-120x40", model.View().Content)
}

func TestModelPagesWhenRowsCannotShrinkEnough(t *testing.T) {
	t.Parallel()

	model, _, _ := ready(t)
	model, _ = send(t, model, tea.WindowSizeMsg{Width: 120, Height: 24})

	first := model.OverviewPage()
	if first.Above() || !first.Below() || first.Rows != 4 {
		t.Fatalf("at 120x24 the first page must have rows below, got %+v", first)
	}

	if shown := screen(model); !strings.Contains(shown, "↓ more") || !strings.Contains(shown, "pgup/pgdn scroll") || !strings.Contains(shown, "Health") {
		t.Errorf("the first page lacks the hint, the keys or the first row:\n%s", shown)
	}

	tuitest.Golden(t, "screen-paged-120x24", model.View().Content)

	seen := map[int]bool{}

	for range 6 {
		page := model.OverviewPage()
		for row := page.First; row <= page.Last; row++ {
			seen[row] = true
		}

		if last := lastBodyLine(model); !strings.HasPrefix(last, "╰") || !strings.HasSuffix(last, "╯") {
			t.Errorf("page %+v ends without a bottom border: %q", page, last)
		}

		componenttest.AssertHeight(t, model.View().Content, 24)
		componenttest.AssertFits(t, screen(model), 120)

		model, _ = send(t, model, tea.KeyPressMsg{Code: tea.KeyPgDown})
	}

	if len(seen) != 4 {
		t.Errorf("paging down showed rows %v, want all four", seen)
	}

	bottom := model.OverviewPage()
	if bottom.Below() || !bottom.Above() || !strings.Contains(screen(model), "↑ more") || !strings.Contains(screen(model), "Events") {
		t.Errorf("the last page is wrong: %+v\n%s", bottom, screen(model))
	}

	if focus := model.Focus(); focus < 5 {
		t.Errorf("the focus (%d) did not follow the page down", focus)
	}

	for range 6 {
		model, _ = send(t, model, tea.KeyPressMsg{Code: tea.KeyPgUp})
	}

	if top := model.OverviewPage(); top.First != 0 || !strings.Contains(screen(model), "Health") {
		t.Errorf("paging up did not return to the first row: %+v", top)
	}

	for range 9 {
		model, _ = press(t, model, "tab")
	}

	if page := model.OverviewPage(); page.Below() || !strings.Contains(screen(model), "Events") {
		t.Errorf("moving the focus to the last widget did not bring its row on screen: %+v", page)
	}
}
