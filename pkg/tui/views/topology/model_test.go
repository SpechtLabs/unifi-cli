package topology_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/dashboard/dashboardtest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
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
	model, _ = update(t, model, topologyview.LoadedMsg{Data: topologyview.Data{
		Devices: snapshot.Devices, Clients: snapshot.Clients, WANs: snapshot.Stats.WANs, FetchedAt: snapshot.FetchedAt,
	}})

	return model, &loads
}

func TestModelLoadsAndDraws(t *testing.T) {
	t.Parallel()

	fresh := topologyview.NewModel(topologyview.WithTheme(tuitest.Theme()))
	if !strings.Contains(content(fresh), "Loading the topology") || !fresh.View().AltScreen {
		t.Errorf("a fresh model does not show the loading state full-screen:\n%s", content(fresh))
	}

	model, _ := loadedModel(t)
	screen := content(model)

	for _, want := range []string{"UniFi Topology", "home · Default", "updated 20:30:00", "Nordlicht Fiber", "Dream Machine Pro Max", "c show clients", "l layout: auto"} {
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

	model, _ = update(t, model, key("c"))
	if !model.ShowsClients() || model.Offset() != 0 || !strings.Contains(content(model), "c hide clients") {
		t.Errorf("c did not show the clients from the top: clients=%v offset=%d", model.ShowsClients(), model.Offset())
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
