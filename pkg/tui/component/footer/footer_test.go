package footer_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/footer"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// bindings returns the key hints of the dashboard.
func bindings() []footer.Binding {
	return []footer.Binding{
		{Key: "q", Label: "quit"},
		{Key: "tab", Label: "next panel"},
		{Key: "↑/↓", Label: "select"},
		{Key: "enter", Label: "open"},
		{Key: "ctrl+r", Label: "refresh"},
		{Key: "?", Label: "help"},
	}
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		options []footer.Option
	}{
		{name: "default", theme: tuitest.Theme(), width: 80, options: []footer.Option{footer.WithBindings(bindings()...)}},
		{name: "status", theme: tuitest.Theme(), width: 80, options: []footer.Option{footer.WithBindings(bindings()...), footer.WithStatus("every 5s")}},
		{name: "natural", theme: tuitest.Theme(), width: 0, options: []footer.Option{footer.WithBindings(bindings()...), footer.WithStatus("every 5s")}},
		{name: "drops-hints", theme: tuitest.Theme(), width: 40, options: []footer.Option{footer.WithBindings(bindings()...), footer.WithStatus("every 5s")}},
		{name: "narrow", theme: tuitest.Theme(), width: 5, options: []footer.Option{footer.WithBindings(bindings()...), footer.WithStatus("every 5s")}},
		{name: "empty", theme: tuitest.Theme(), width: 40, options: nil},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 60, options: []footer.Option{
			footer.WithBindings(footer.Binding{Key: "q", Label: "quit"}, footer.Binding{Key: "?", Label: "help"}), footer.WithStatus("1/3"),
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := footer.New(tc.theme, tc.options...).Render(tc.width)

			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)
			componenttest.AssertHeight(t, rendered, 1)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	for _, width := range append(componenttest.Widths(), 55) {
		rendered := footer.New(tuitest.Theme(), footer.WithBindings(bindings()...), footer.WithStatus("every 5s")).Render(width)

		componenttest.AssertFits(t, rendered, width)
	}
}
