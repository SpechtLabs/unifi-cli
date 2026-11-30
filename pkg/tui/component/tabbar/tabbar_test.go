package tabbar_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/tabbar"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// screens returns the tabs of the dashboard.
func screens() []string {
	return []string{"Overview", "Devices", "Clients", "Topology", "Air View", "Events"}
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		options []tabbar.Option
	}{
		{name: "default", theme: tuitest.Theme(), width: 72, options: []tabbar.Option{tabbar.WithLabels(screens()...)}},
		{name: "active-middle", theme: tuitest.Theme(), width: 72, options: []tabbar.Option{tabbar.WithLabels(screens()...), tabbar.WithActive(2)}},
		{name: "natural", theme: tuitest.Theme(), width: 0, options: []tabbar.Option{tabbar.WithLabels(screens()...), tabbar.WithActive(5)}},
		{name: "no-rule", theme: tuitest.Theme(), width: 72, options: []tabbar.Option{tabbar.WithLabels(screens()...), tabbar.WithActive(1), tabbar.WithoutRule(true)}},
		{name: "scrolled", theme: tuitest.Theme(), width: 32, options: []tabbar.Option{tabbar.WithLabels(screens()...), tabbar.WithActive(4)}},
		{name: "scrolled-start", theme: tuitest.Theme(), width: 32, options: []tabbar.Option{tabbar.WithLabels(screens()...), tabbar.WithActive(0)}},
		{name: "narrow", theme: tuitest.Theme(), width: 6, options: []tabbar.Option{tabbar.WithLabels(screens()...), tabbar.WithActive(3)}},
		{name: "out-of-range", theme: tuitest.Theme(), width: 72, options: []tabbar.Option{tabbar.WithLabels(screens()...), tabbar.WithActive(42)}},
		{name: "empty", theme: tuitest.Theme(), width: 40, options: nil},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 72, options: []tabbar.Option{tabbar.WithLabels(screens()...), tabbar.WithActive(1)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := tabbar.New(tc.theme, tc.options...).Render(tc.width)

			componenttest.AssertFits(t, rendered, tc.width)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	for _, width := range componenttest.Widths() {
		for active := range screens() {
			rendered := tabbar.New(tuitest.Theme(), tabbar.WithLabels(screens()...), tabbar.WithActive(active)).Render(width)

			componenttest.AssertFits(t, rendered, width)
		}
	}
}
