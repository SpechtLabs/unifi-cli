package dashboard_test

import (
	"image/color"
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
	for _, want := range []string{"connecting…", "home · Default", "1 Overview", "q quit", "Health ", "─ Traffic ", "─ Devices ", "─ Events ", "loading…", "refreshing…"} {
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
	for _, want := range []string{"The controller is unreachable.", "No data yet; retrying in 5s.", "Health ", "loading…"} {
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

	moved := tuitest.Strip(model.View().Content)
	if !strings.Contains(moved, "▸ Traffic") || strings.Contains(moved, "▸ Health") || strings.Count(moved, "▸") != 1 {
		t.Errorf("the focus is not marked on the traffic panel alone:\n%s", moved)
	}

	if strings.Count(moved, "\n") != strings.Count(tuitest.Strip(plain), "\n") {
		t.Error("moving the focus changed the height of the screen")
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

	if switched := screen(model); !strings.Contains(switched, "home · Lake House") || !strings.Contains(switched, "loading…") || strings.Contains(switched, "Nordlicht Fiber") {
		t.Errorf("switching the site does not show the new site's loading state:\n%s", switched)
	}

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: snapshot.Site, Snapshot: snapshot})
	if !model.Snapshot().Empty() || !model.Snapshot().Loading(dashboard.PartDevices) {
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

// clockAt returns a clock that tells a time the test can move.
func clockAt(start time.Time) (func() time.Time, func(time.Duration)) {
	now := start

	return func() time.Time { return now }, func(step time.Duration) { now = now.Add(step) }
}

// partial returns the snapshot with only the given parts settled, as a
// streaming loader delivers it: the other parts are pending and empty.
func partial(full dashboard.Snapshot, settled ...dashboard.Part) dashboard.Snapshot {
	update := dashboard.Skeleton(full.Context, full.Site)
	update.FetchedAt, update.Cloud = full.FetchedAt, full.Cloud

	if full.ISP != nil {
		update.Pending[dashboard.PartISP] = true
	}

	for _, part := range settled {
		delete(update.Pending, part)
	}

	// Merging the full snapshot, marked with what is still pending, over
	// the skeleton leaves exactly the settled parts filled in.
	source := full
	source.Pending = update.Pending

	return update.Merge(source)
}

// keepGoing is a stand-in for the command that waits for the next part.
func keepGoing() tea.Msg { return nil }

func TestModelFirstFrameHasTheFullLayout(t *testing.T) {
	t.Parallel()

	record := &loads{}
	model := dashboardview.NewModel(
		dashboardview.WithLoader(record.loader()),
		dashboardview.WithSite(api.Site{ID: "default", Name: "Default"}),
		dashboardview.WithContextName("home"),
	)
	model, _ = send(t, model, tea.WindowSizeMsg{Width: 140, Height: 48})

	if !model.Loading() {
		t.Error("a model with a loader does not start in the loading state")
	}

	first := screen(model)
	for _, title := range []string{"Health ", "─ Internet ", "─ ISP ", "─ Traffic ", "─ Clients ", "─ Top Clients ", "─ Top Access Points ", "─ Air View ", "─ Devices ", "─ Events "} {
		if !strings.Contains(first, title) {
			t.Errorf("the first frame lacks the panel %q", title)
		}
	}

	if strings.Count(first, "loading…") != 10 || strings.Contains(first, "could not be loaded") {
		t.Errorf("every panel must show the loading mark and none an error:\n%s", first)
	}

	if last := lastBodyLine(model); !strings.HasPrefix(last, "╰") {
		t.Errorf("the loading layout does not fill the screen: %q", last)
	}

	componenttest.AssertHeight(t, model.View().Content, 48)
	componenttest.AssertFits(t, first, 140)
	tuitest.Golden(t, "screen-loading", model.View().Content)

	for _, tab := range []string{"2", "3"} {
		model, _ = press(t, model, tab)
		componenttest.AssertHeight(t, model.View().Content, 48)

		if strings.Contains(screen(model), "no devices") || strings.Contains(screen(model), "No recent events") {
			t.Errorf("tab %s shows an empty state instead of a loading state:\n%s", tab, screen(model))
		}
	}
}

func TestModelFillsInPartByPart(t *testing.T) {
	t.Parallel()

	full := dashboardtest.Cloud(t)
	model := dashboardview.NewModel(dashboardview.WithLoader((&loads{}).loader()), dashboardview.WithSite(full.Site), dashboardview.WithContextName("home"))
	model, _ = send(t, model, tea.WindowSizeMsg{Width: 140, Height: 48})

	model, cmd := send(t, model, dashboardview.LoadedMsg{Site: full.Site, Snapshot: partial(full, dashboard.PartDevices, dashboard.PartInfo), Next: keepGoing})
	if cmd == nil || !model.Loading() {
		t.Fatal("a partial message must keep the load going")
	}

	shown := screen(model)
	for _, want := range []string{"Dream Machine Pro Max", "1 offline", "v10.0.160", "refreshing…"} {
		if !strings.Contains(shown, want) {
			t.Errorf("after the devices arrived the screen lacks %q", want)
		}
	}

	if strings.Contains(shown, "Nordlicht Fiber") || strings.Count(shown, "loading…") < 6 {
		t.Errorf("parts that did not arrive yet are shown, or their panels lost the loading mark:\n%s", shown)
	}

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: full.Site, Snapshot: partial(full, dashboard.PartDevices, dashboard.PartInfo, dashboard.PartStats, dashboard.PartClients), Next: keepGoing})

	shown = screen(model)
	if !strings.Contains(shown, "Nordlicht Fiber") || !strings.Contains(shown, "Gaming PC") || !strings.Contains(shown, "Dream Machine Pro Max") {
		t.Errorf("stats and clients did not fill in next to the devices:\n%s", shown)
	}

	if count := strings.Count(shown, "loading…"); count != 2 {
		t.Errorf("%d panels are loading, want events and ISP", count)
	}

	model, cmd = send(t, model, dashboardview.LoadedMsg{Site: full.Site, Snapshot: full})
	if cmd != nil || model.Loading() || strings.Contains(screen(model), "loading…") || !strings.Contains(screen(model), "Site Manager") {
		t.Errorf("the last message did not finish the load:\n%s", screen(model))
	}

	componenttest.AssertHeight(t, model.View().Content, 48)
}

func TestModelRefreshNeverBlanksAWidget(t *testing.T) {
	t.Parallel()

	model, _, full := ready(t)
	model, _ = press(t, model, "r")

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: full.Site, Snapshot: partial(full, dashboard.PartInfo), Next: keepGoing})

	shown := screen(model)
	if strings.Contains(shown, "loading…") {
		t.Errorf("a refresh put panels back into the loading state:\n%s", shown)
	}

	for _, want := range []string{"Dream Machine Pro Max", "Nordlicht Fiber", "Gaming PC", "refreshing…"} {
		if !strings.Contains(shown, want) {
			t.Errorf("during a refresh the screen lacks %q", want)
		}
	}
}

func TestModelCachedThenFresh(t *testing.T) {
	t.Parallel()

	fresh := dashboardtest.Cloud(t)
	clock, advance := clockAt(fresh.FetchedAt)

	cached := fresh
	cached.FetchedAt = fresh.FetchedAt.Add(-2 * time.Minute)
	cached.Devices = append([]api.Device{}, fresh.Devices...)
	cached.Devices[0].Name = "Old Gateway Name"

	model := dashboardview.NewModel(
		dashboardview.WithLoader((&loads{}).loader()),
		dashboardview.WithSite(fresh.Site),
		dashboardview.WithContextName("home"),
		dashboardview.WithCached(cached),
		dashboardview.WithClock(clock),
	)
	model, _ = send(t, model, tea.WindowSizeMsg{Width: 140, Height: 48})

	first := screen(model)
	if !model.Cached() || !strings.Contains(first, "cached 2m ago · refreshing") || !strings.Contains(first, "Old Gateway Name") || strings.Contains(first, "loading…") {
		t.Errorf("the first frame does not show the cached data with its marker:\n%s", first)
	}

	if strings.Contains(first, "updated ") {
		t.Error("cached data is presented as an update")
	}

	tuitest.Golden(t, "screen-cached", model.View().Content)

	advance(time.Second)

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: fresh.Site, Snapshot: partial(fresh, dashboard.PartDevices), Next: keepGoing})

	mixed := screen(model)
	if strings.Contains(mixed, "Old Gateway Name") || !strings.Contains(mixed, "Dream Machine Pro Max") || !strings.Contains(mixed, "cached 2m ago · refreshing") || !strings.Contains(mixed, "Nordlicht Fiber") {
		t.Errorf("fresh devices must replace the cached ones while the rest stays cached:\n%s", mixed)
	}

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: fresh.Site, Snapshot: fresh})

	done := screen(model)
	if model.Cached() || strings.Contains(done, "cached") || !strings.Contains(done, "updated 20:30:00") {
		t.Errorf("after the full refresh the cache marker must be gone:\n%s", done)
	}
}

func TestModelCachedDataSurvivesAFailedRefresh(t *testing.T) {
	t.Parallel()

	fresh := dashboardtest.Cloud(t)
	clock, _ := clockAt(fresh.FetchedAt.Add(3 * time.Hour))

	model := dashboardview.NewModel(dashboardview.WithLoader((&loads{}).loader()), dashboardview.WithSite(fresh.Site), dashboardview.WithCached(fresh), dashboardview.WithClock(clock))
	model, _ = send(t, model, dashboardview.LoadedMsg{Site: fresh.Site, Err: humane.New("The controller is unreachable.", "Check the address.")})

	shown := screen(model)
	for _, want := range []string{"cached 3h ago", "The last refresh failed", "The controller is unreachable.", "Dream Machine Pro Max"} {
		if !strings.Contains(shown, want) {
			t.Errorf("the screen lacks %q:\n%s", want, shown)
		}
	}

	if strings.Contains(shown, "refreshing") {
		t.Error("the header claims a refresh is running after it failed")
	}
}

func TestModelNeverOverlapsRefreshes(t *testing.T) {
	t.Parallel()

	record := &loads{}
	site := api.Site{ID: "default", Name: "Default"}
	model := dashboardview.NewModel(dashboardview.WithLoader(record.loader()), dashboardview.WithSite(site))

	for _, tick := range dashboardview.TickForTest() {
		var cmd tea.Cmd

		model, cmd = send(t, model, tick)
		if cmd == nil {
			t.Fatal("a skipped tick must still re-arm the timer")
		}
	}

	if len(record.sites) != 0 {
		t.Errorf("ticks during the first load started %d more loads", len(record.sites))
	}

	full := dashboardtest.Cloud(t)
	full.Site = site

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: site, Snapshot: partial(full, dashboard.PartDevices), Next: keepGoing})
	model, _ = send(t, model, dashboardview.TickForTest()[0])

	if len(record.sites) != 0 {
		t.Error("a tick between two parts of a load started another load")
	}

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: site, Snapshot: full})
	model, _ = send(t, model, dashboardview.TickForTest()[0])
	model, _ = send(t, model, dashboardview.TickForTest()[0])

	if len(record.sites) != 1 || !model.Loading() {
		t.Errorf("after the load finished, two ticks started %d loads, want 1", len(record.sites))
	}
}

func TestModelBacksOffWhenThrottled(t *testing.T) {
	t.Parallel()

	full := dashboardtest.Cloud(t)
	clock, advance := clockAt(full.FetchedAt)
	record := &loads{}

	model := dashboardview.NewModel(dashboardview.WithLoader(record.loader()), dashboardview.WithSite(full.Site), dashboardview.WithClock(clock), dashboardview.WithRefresh(5*time.Second))
	model, _ = send(t, model, tea.WindowSizeMsg{Width: 140, Height: 48})
	model, _ = send(t, model, dashboardview.LoadedMsg{Site: full.Site, Snapshot: full})

	throttled := dashboard.Snapshot{Site: full.Site, Throttled: true}
	limited := humane.New("The controller is rate limiting requests.", "Wait a minute.")

	model, _ = send(t, model, dashboardview.TickForTest()[0])
	model, _ = send(t, model, dashboardview.LoadedMsg{Site: full.Site, Snapshot: throttled, Err: limited})

	shown := screen(model)
	if !model.Throttled() || !strings.Contains(shown, "throttled, next refresh in 10s") {
		t.Errorf("the footer does not announce the pause:\n%s", shown)
	}

	if strings.Contains(shown, "The last refresh failed") || strings.Contains(shown, "rate limiting") || !strings.Contains(shown, "Dream Machine Pro Max") {
		t.Errorf("throttling must not raise the error banner nor drop the data:\n%s", shown)
	}

	advance(6 * time.Second)

	model, _ = send(t, model, dashboardview.TickForTest()[0])
	if len(record.sites) != 1 || !strings.Contains(screen(model), "throttled, next refresh in 4s") {
		t.Errorf("a tick during the pause started a load (%d) or the countdown is wrong:\n%s", len(record.sites), screen(model))
	}

	advance(5 * time.Second)

	model, _ = send(t, model, dashboardview.TickForTest()[0])
	if len(record.sites) != 2 {
		t.Fatalf("the tick after the pause did not refresh: %d loads", len(record.sites))
	}

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: full.Site, Snapshot: throttled, Err: limited})
	if !strings.Contains(screen(model), "throttled, next refresh in 20s") {
		t.Errorf("a second throttled refresh did not double the pause:\n%s", screen(model))
	}

	model, _ = press(t, model, "r")
	if len(record.sites) != 3 {
		t.Error("r must refresh at once, even during a pause")
	}

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: full.Site, Snapshot: full})
	if model.Throttled() || strings.Contains(screen(model), "throttled") {
		t.Error("a successful refresh did not end the pause")
	}
}

func TestModelPausesWhileTheTerminalIsNotFocused(t *testing.T) {
	t.Parallel()

	model, record, snapshot := ready(t)

	if !model.View().ReportFocus {
		t.Fatal("the view does not ask the terminal for focus events")
	}

	model, _ = send(t, model, tea.BlurMsg{})
	model, _ = send(t, model, dashboardview.TickForTest()[0])

	if len(record.sites) != 0 || !strings.Contains(screen(model), "paused") {
		t.Errorf("a tick refreshed while the terminal was not focused (%d loads)", len(record.sites))
	}

	model, cmd := send(t, model, tea.FocusMsg{})
	if cmd != nil || len(record.sites) != 0 {
		t.Error("regaining the focus right after a refresh must not refresh again")
	}

	model, _ = send(t, model, dashboardview.TickForTest()[0])
	if len(record.sites) != 1 || strings.Contains(screen(model), "paused") {
		t.Errorf("the tick after regaining the focus did not refresh (%d loads)", len(record.sites))
	}

	_ = snapshot
}

func TestModelFollowsTheTerminalBackground(t *testing.T) {
	t.Parallel()

	white := tea.BackgroundColorMsg{Color: color.White}

	fixed := dashboardview.NewModel()
	fixed, _ = send(t, fixed, white)

	if fixed.Theme().Scheme != theme.Dark {
		t.Error("without scheme detection the background color must not change the scheme")
	}

	detecting := dashboardview.NewModel(dashboardview.WithSchemeDetection(true))
	if detecting.Init() == nil {
		t.Fatal("Init returns no command")
	}

	detecting, _ = send(t, detecting, white)
	if detecting.Theme().Scheme != theme.Light {
		t.Error("a light background did not select the light scheme")
	}

	detecting, _ = send(t, detecting, tea.BackgroundColorMsg{Color: color.Black})
	if detecting.Theme().Scheme != theme.Dark {
		t.Error("a dark background did not select the dark scheme")
	}
}

func TestModelRedrawsWhatChangedOnly(t *testing.T) {
	t.Parallel()

	model, _, snapshot := ready(t)

	first := model.View().Content
	if again := model.View().Content; again != first {
		t.Fatal("two frames of the same state differ")
	}

	renamed := snapshot
	renamed.FetchedAt = snapshot.FetchedAt.Add(5 * time.Second)
	renamed.Devices = append([]api.Device{}, snapshot.Devices...)
	renamed.Devices[0].Name = "Renamed Gateway"

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: snapshot.Site, Snapshot: renamed})
	if shown := screen(model); !strings.Contains(shown, "Renamed Gateway") || strings.Contains(shown, "Dream Machine Pro Max") {
		t.Errorf("a remembered frame hid fresh data:\n%s", shown)
	}

	dark := model.View().Content

	model, _ = press(t, model, "c")
	if model.View().Content == dark {
		t.Error("a remembered frame hid the change of the color scheme")
	}

	model, _ = press(t, model, "c")
	if model.View().Content != dark {
		t.Error("switching the scheme back does not restore the frame")
	}

	model, _ = press(t, model, "tab")
	if model.View().Content == dark {
		t.Error("a remembered frame hid the move of the focus")
	}

	model, _ = send(t, model, tea.WindowSizeMsg{Width: 100, Height: 30})
	componenttest.AssertFits(t, screen(model), 100)
	componenttest.AssertHeight(t, model.View().Content, 30)
}

// connecting returns a 140x48 model that connects by itself, and counters
// of the connects, loads and cache lookups it asked for.
func connecting(t *testing.T) (dashboardview.Model, *int, *loads, *[]string) {
	t.Helper()

	connects := 0
	lookups := []string{}

	model := dashboardview.NewModel(
		dashboardview.WithContextName("home"),
		dashboardview.WithSite(api.Site{Name: "Default"}),
		dashboardview.WithConnector(func() tea.Cmd {
			connects++

			return func() tea.Msg { return nil }
		}),
	)
	model, _ = send(t, model, tea.WindowSizeMsg{Width: 140, Height: 48})

	return model, &connects, &loads{}, &lookups
}

// connection returns the message of a successful connect for the demo site.
func connection(site api.Site, record *loads, lookups *[]string) dashboardview.ConnectedMsg {
	return dashboardview.ConnectedMsg{
		ContextName: "home",
		Site:        site,
		Sites:       []api.Site{site, {ID: "lake", Name: "Lake House"}},
		Load:        record.loader(),
		Lookup: func(asked api.Site) tea.Cmd {
			*lookups = append(*lookups, asked.Name)

			return func() tea.Msg { return nil }
		},
	}
}

func TestModelConnectsInsideTheProgram(t *testing.T) {
	t.Parallel()

	full := dashboardtest.Cloud(t)
	model, connects, record, lookups := connecting(t)

	if cmd := model.Init(); cmd == nil {
		t.Fatal("Init returns no command")
	}

	first := screen(model)
	for _, want := range []string{"home · Default", "connecting…", "Health ", "─ Devices ", "loading…"} {
		if !strings.Contains(first, want) {
			t.Errorf("the frame before the connection lacks %q:\n%s", want, first)
		}
	}

	if len(record.sites) != 0 || !model.Loading() {
		t.Error("the model must wait for the connection before it loads")
	}

	model, _ = send(t, model, dashboardview.TickForTest()[0])
	model, _ = press(t, model, "r")

	if len(record.sites) != 0 {
		t.Error("a tick or r loaded before the connection was made")
	}

	model, cmd := send(t, model, connection(full.Site, record, lookups))
	if cmd == nil || len(record.sites) != 1 || len(*lookups) != 1 || (*lookups)[0] != "Default" {
		t.Fatalf("connecting did not start the load and the cache lookup: loads=%v lookups=%v", record.sites, *lookups)
	}

	if model.Err() != nil || *connects != 1 {
		t.Errorf("unexpected state after connecting: err=%v connects=%d", model.Err(), *connects)
	}

	cached := full
	cached.FetchedAt = full.FetchedAt.Add(-time.Hour)

	model, _ = send(t, model, dashboardview.CachedMsg{Site: full.Site, Snapshot: cached, Found: true})
	if shown := screen(model); !model.Cached() || !strings.Contains(shown, "cached") || !strings.Contains(shown, "Dream Machine Pro Max") {
		t.Errorf("the cached snapshot was not painted:\n%s", shown)
	}

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: full.Site, Snapshot: full})
	if model.Cached() || !strings.Contains(screen(model), "updated 20:30:00") {
		t.Error("fresh data did not replace the cached snapshot")
	}

	model, _ = send(t, model, dashboardview.CachedMsg{Site: full.Site, Snapshot: cached, Found: true})
	if model.Cached() {
		t.Error("a late cache answer replaced fresh data")
	}

	model, _ = press(t, model, "s")
	model, _ = press(t, model, "down")
	model, cmd = press(t, model, "enter")

	if cmd == nil || len(*lookups) != 2 || (*lookups)[1] != "Lake House" || len(record.sites) != 2 {
		t.Fatalf("switching the site did not look up its cache and load it: lookups=%v loads=%v", *lookups, record.sites)
	}

	lake := full
	lake.Site = model.Site()
	lake.FetchedAt = full.FetchedAt.Add(-30 * time.Minute)

	model, _ = send(t, model, dashboardview.CachedMsg{Site: full.Site, Snapshot: cached, Found: true})
	if model.Cached() {
		t.Error("the cache of the previous site was painted for the new one")
	}

	model, _ = send(t, model, dashboardview.CachedMsg{Site: model.Site(), Snapshot: lake, Found: true})
	if shown := screen(model); !model.Cached() || !strings.Contains(shown, "home · Lake House") || strings.Contains(shown, "loading…") {
		t.Errorf("the new site did not start from its cached snapshot:\n%s", shown)
	}
}

func TestModelConnectionFailure(t *testing.T) {
	t.Parallel()

	full := dashboardtest.Cloud(t)
	model, connects, record, lookups := connecting(t)

	failure := humane.New(`No API key is stored for the account "local".`, "Sign in again with `unifi login`.", "Or provide a key for this run through the UNIFI_API_KEY environment variable.")

	model, cmd := send(t, model, dashboardview.ConnectedMsg{Err: failure})
	if cmd != nil || model.Loading() || model.Err() == nil {
		t.Fatalf("a failed connection must stop and keep its error: loading=%v err=%v", model.Loading(), model.Err())
	}

	shown := screen(model)
	for _, want := range []string{`No API key is stored for the account "local".`, "Sign in again with `unifi login`.", "UNIFI_API_KEY", "Press r to retry, or q to quit.", "r retry", "q quit", "not connected", "home · Default"} {
		if !strings.Contains(shown, want) {
			t.Errorf("the error screen lacks %q:\n%s", want, shown)
		}
	}

	if strings.Contains(shown, "loading…") || strings.Contains(shown, "Health ") {
		t.Errorf("the error screen still shows the loading panels:\n%s", shown)
	}

	componenttest.AssertHeight(t, model.View().Content, 48)
	componenttest.AssertFits(t, shown, 140)
	tuitest.Golden(t, "screen-connect-failed", model.View().Content)

	model, _ = send(t, model, dashboardview.TickForTest()[0])
	model, _ = press(t, model, "2")
	model, _ = press(t, model, "s")

	if len(record.sites) != 0 || !strings.Contains(screen(model), "Press r to retry") {
		t.Error("other keys must not leave the error screen")
	}

	if _, quit := press(t, model, "q"); !isQuit(quit) || model.Err() == nil {
		t.Error("q must quit and leave the error for the command to report")
	}

	model, cmd = press(t, model, "r")
	if cmd == nil || *connects != 1 || model.Err() != nil || !strings.Contains(screen(model), "connecting…") || !strings.Contains(screen(model), "Health ") {
		t.Fatalf("r did not connect again: connects=%d\n%s", *connects, screen(model))
	}

	model, _ = send(t, model, connection(full.Site, record, lookups))
	model, _ = send(t, model, dashboardview.LoadedMsg{Site: full.Site, Snapshot: full})

	if model.Err() != nil || !strings.Contains(screen(model), "Dream Machine Pro Max") {
		t.Error("a retry that worked did not lead to the dashboard")
	}
}

func TestModelFailureBeforeAnyDataSaysSo(t *testing.T) {
	t.Parallel()

	site := api.Site{Name: "Default"}
	model := dashboardview.NewModel(dashboardview.WithLoader((&loads{}).loader()), dashboardview.WithSite(site), dashboardview.WithRefresh(7*time.Second))
	model, _ = send(t, model, dashboardview.LoadedMsg{Site: site, Err: humane.New("The controller is unreachable.", "Check the address.")})

	shown := screen(model)
	if !strings.Contains(shown, "No data yet; retrying in 7s.") || strings.Contains(shown, "none yet") || strings.Contains(shown, "showing the data from") {
		t.Errorf("a failure before any data must say that there is none yet:\n%s", shown)
	}
}

func TestModelTopologyTabScrollsWithinTheDrawing(t *testing.T) {
	t.Parallel()

	model, _, _ := ready(t)
	model, _ = send(t, model, tea.WindowSizeMsg{Width: 120, Height: 24})
	model, _ = press(t, model, "2")
	model, _ = press(t, model, "v")

	top := screen(model)
	if !strings.Contains(top, "Nordlicht Fiber") || !strings.Contains(top, "more:") || !strings.Contains(top, "↓") {
		t.Fatalf("the tab does not open at the root with a hint that more follows:\n%s", top)
	}

	for range 500 {
		model, _ = press(t, model, "down")
	}

	bottom := screen(model)
	lines := strings.Split(bottom, "\n")
	last := lines[len(lines)-2]

	if !strings.Contains(last, "devices") || !strings.Contains(last, "clients") {
		t.Errorf("scrolling down must stop with the legend on the last line, got %q\n%s", last, bottom)
	}

	if !strings.Contains(lines[len(lines)-1], "more: ↑ ·") {
		t.Errorf("at the end the hint must point up only: %q", lines[len(lines)-1])
	}

	componenttest.AssertHeight(t, model.View().Content, 24)
	componenttest.AssertFits(t, bottom, 120)

	model, _ = press(t, model, "up")
	if screen(model) == bottom {
		t.Error("one up after scrolling to the end does nothing: the offset ran past the end")
	}

	for range 500 {
		model, _ = press(t, model, "up")
	}

	if !strings.Contains(screen(model), "Nordlicht Fiber") {
		t.Error("scrolling up does not return to the root")
	}
}

func TestModelBuildsLayoutAndTopologyOncePerChange(t *testing.T) {
	t.Parallel()

	model, _, snapshot := ready(t)
	planned := dashboardview.ArrangementsForTest(model)

	for _, key := range []string{"tab", "tab", "?", "?", "c", "t", "enter", "enter", "3", "1"} {
		model, _ = press(t, model, key)
		_ = model.View()
		_ = model.View()
	}

	model, _ = send(t, model, dashboardview.TickForTest()[0])

	if again := dashboardview.ArrangementsForTest(model); again != planned {
		t.Errorf("the layout was planned %d more times without a change of data or width", again-planned)
	}

	model, _ = send(t, model, tea.WindowSizeMsg{Width: 100, Height: 48})
	if again := dashboardview.ArrangementsForTest(model); again != planned+1 {
		t.Errorf("a new width must plan the layout exactly once more, planned %d more times", again-planned)
	}

	later := snapshot
	later.FetchedAt = snapshot.FetchedAt.Add(5 * time.Second)

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: snapshot.Site, Snapshot: later})
	if again := dashboardview.ArrangementsForTest(model); again != planned+2 {
		t.Errorf("new data must plan the layout exactly once more, planned %d more times", again-planned)
	}

	model, _ = press(t, model, "2")
	drawing := dashboardview.CanvasStateForTest(model)

	for _, key := range []string{"down", "down", "up", "?", "?"} {
		model, _ = press(t, model, key)
		_ = model.View()
	}

	if dashboardview.CanvasStateForTest(model) != drawing {
		t.Error("scrolling the topology built its drawing again")
	}

	model, _ = press(t, model, "v")
	if dashboardview.CanvasStateForTest(model) == drawing {
		t.Error("showing the clients did not build the drawing again")
	}
}

func TestModelFooterNeverDropsHelp(t *testing.T) {
	t.Parallel()

	for _, keys := range [][]string{nil, {"2"}, {"3"}, {"enter"}} {
		model, _, _ := ready(t)
		model, _ = send(t, model, tea.WindowSizeMsg{Width: 80, Height: 24})

		for _, key := range keys {
			model, _ = press(t, model, key)
		}

		lines := strings.Split(screen(model), "\n")
		if footer := lines[len(lines)-1]; !strings.Contains(footer, "? help") || !strings.Contains(footer, "q quit") {
			t.Errorf("after %v the footer at 80 columns lacks help or quit: %q", keys, footer)
		}
	}
}

func TestModelShowsARefreshInTheHeader(t *testing.T) {
	t.Parallel()

	model, _, snapshot := ready(t)

	if strings.Contains(screen(model), "refreshing") {
		t.Fatal("an idle dashboard claims to refresh")
	}

	model, _ = press(t, model, "r")

	head, _, _ := strings.Cut(screen(model), "\n")
	if !strings.Contains(head, "refreshing…") || strings.Contains(head, "updated") {
		t.Errorf("r has no visible effect in the header: %q", head)
	}

	model, _ = send(t, model, dashboardview.LoadedMsg{Site: snapshot.Site, Snapshot: snapshot})
	if head, _, _ := strings.Cut(screen(model), "\n"); strings.Contains(head, "refreshing") || !strings.Contains(head, "updated 20:30:00") {
		t.Errorf("the header keeps saying refreshing after the refresh: %q", head)
	}
}

func TestModelZoomUsesTheSpace(t *testing.T) {
	t.Parallel()

	model, _, _ := ready(t)
	model, _ = press(t, model, "tab")

	before := screen(model)
	if strings.Contains(before, "CONNECTIONS") {
		t.Fatal("the internet widget shows its details in its place on the dashboard")
	}

	model, _ = press(t, model, "enter")

	zoomed := screen(model)
	for _, want := range []string{"▸ Internet", "CONNECTIONS", "WAN2", "Standby", "Polarnetz Mobile LTE", "LATENCY, LAST 24H", "avg "} {
		if !strings.Contains(zoomed, want) {
			t.Errorf("the zoomed internet widget lacks %q:\n%s", want, zoomed)
		}
	}

	componenttest.AssertHeight(t, model.View().Content, 48)
	tuitest.Golden(t, "screen-zoom-internet", model.View().Content)
}

func TestModelEventsTabScrollsAndShowsAbsoluteTimes(t *testing.T) {
	t.Parallel()

	model, _, snapshot := ready(t)
	model, _ = send(t, model, tea.WindowSizeMsg{Width: 140, Height: 20})
	model, _ = press(t, model, "3")

	first := screen(model)
	if !strings.Contains(first, snapshot.Events[0].Message[:30]) || !strings.Contains(first, "more") || strings.Contains(first, "2026-03-14") {
		t.Fatalf("the tab does not open at the newest event with relative times:\n%s", first)
	}

	model, _ = press(t, model, "down")
	model, _ = press(t, model, "down")

	scrolled := screen(model)
	if strings.Contains(scrolled, snapshot.Events[0].Message[:30]) || !strings.Contains(scrolled, snapshot.Events[2].Message[:30]) || !strings.Contains(scrolled, "from 3 of 50") {
		t.Errorf("two downs did not scroll two events:\n%s", scrolled)
	}

	for range 200 {
		model, _ = press(t, model, "down")
	}

	last := snapshot.Events[len(snapshot.Events)-1]

	end := screen(model)
	if !strings.Contains(end, last.Message[:30]) || strings.Contains(end, "more") {
		t.Errorf("scrolling down must stop with the oldest event at the bottom:\n%s", end)
	}

	lines := strings.Split(end, "\n")
	if body := lines[len(lines)-3]; !strings.Contains(body, last.Message[:30]) {
		t.Errorf("the last page is not filled to its end: %q", body)
	}

	componenttest.AssertHeight(t, model.View().Content, 20)

	model, _ = press(t, model, "a")

	stamped := screen(model)
	if !strings.Contains(stamped, last.Time.Format("2006-01-02 15:04:05")) || strings.Contains(stamped, "d ago") || !strings.Contains(stamped, "a relative time") {
		t.Errorf("a did not switch to absolute times:\n%s", stamped)
	}

	tuitest.Golden(t, "screen-events-absolute", model.View().Content)

	model, _ = send(t, model, tea.KeyPressMsg{Code: tea.KeyHome})
	if !strings.Contains(screen(model), snapshot.Events[0].Time.Format("2006-01-02 15:04:05")) {
		t.Error("home does not return to the newest event")
	}
}

func TestModelOverlaysClearTheirSurroundings(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"s", "?"} {
		model, _, _ := ready(t)
		model, _ = press(t, model, key)

		for line := range strings.SplitSeq(screen(model), "\n") {
			for _, corner := range []string{"╭─ Switch site", "╭─ Keys"} {
				start := strings.Index(line, corner)
				if start < 2 {
					continue
				}

				if before := line[:start]; !strings.HasSuffix(before, "  ") {
					t.Errorf("the overlay opened with %s touches what lies beneath: %q", key, line)
				}
			}
		}
	}
}

func TestModelDrawsOnlyASCIIWithTheASCIITheme(t *testing.T) {
	t.Parallel()

	full := dashboardtest.Cloud(t)
	ascii := []dashboardview.ThemeChoice{{Name: "plain", Dark: tuitest.ASCIITheme(), Light: tuitest.ASCIITheme()}}

	fresh := dashboardview.NewModel(dashboardview.WithThemes(ascii), dashboardview.WithLoader((&loads{}).loader()), dashboardview.WithSite(full.Site), dashboardview.WithContextName("home"))
	fresh, _ = send(t, fresh, tea.WindowSizeMsg{Width: 140, Height: 48})
	componenttest.AssertASCII(t, screen(fresh))

	failed, _ := send(t, fresh, dashboardview.ConnectedMsg{Err: humane.New("The controller refused the connection.", "Check the address.")})
	componenttest.AssertASCII(t, screen(failed))

	model, _ := send(t, fresh, dashboardview.LoadedMsg{Site: full.Site, Snapshot: full})
	model, _ = send(t, model, tea.WindowSizeMsg{Width: 140, Height: 24})

	for _, key := range []string{"tab", "enter", "enter", "?", "?", "s", "esc", "2", "v", "l", "down", "3", "a", "down", "1", "r"} {
		model, _ = press(t, model, key)
		componenttest.AssertASCII(t, screen(model))
	}

	tuitest.Golden(t, "screen-ascii", model.View().Content)
}
