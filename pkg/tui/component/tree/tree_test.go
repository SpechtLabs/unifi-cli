package tree_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/tree"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// site returns a site's devices as a tree.
func site() []tree.Node {
	return []tree.Node{
		{Label: "Dream Machine Pro", Tone: theme.TonePrimary, Suffix: "192.168.1.1", Children: []tree.Node{
			{Label: "USW Pro 24 PoE", Suffix: "online", SuffixTone: theme.ToneSuccess, Children: []tree.Node{
				{Label: "U6 Pro Living Room", Suffix: "online", SuffixTone: theme.ToneSuccess, Children: []tree.Node{
					{Label: "Cedi's MacBook Pro", Suffix: "-54 dBm"},
					{Label: "リビングのテレビ", Suffix: "-61 dBm"},
				}},
				{Label: "U6 Mesh Garage", Suffix: "offline", SuffixTone: theme.ToneDanger},
			}},
			{Label: "USW Flex Mini", Suffix: "updating", SuffixTone: theme.ToneWarning, Children: []tree.Node{
				{Label: "nas"},
			}},
		}},
		{Label: "Unadopted", Tone: theme.ToneMuted, Children: []tree.Node{{Label: "U7 Pro", Suffix: "pending adoption"}}},
	}
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		options []tree.Option
	}{
		{name: "default", theme: tuitest.Theme(), width: 0, options: []tree.Option{tree.WithRoots(site()...)}},
		{name: "narrow", theme: tuitest.Theme(), width: 26, options: []tree.Option{tree.WithRoots(site()...)}},
		{name: "single", theme: tuitest.Theme(), width: 0, options: []tree.Option{tree.WithRoots(tree.Node{Label: "nas", Suffix: "192.168.1.10"})}},
		{name: "empty", theme: tuitest.Theme(), width: 30, options: []tree.Option{tree.WithEmptyMessage("No devices.")}},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 0, options: []tree.Option{tree.WithRoots(site()...)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := tree.New(tc.theme, tc.options...).Render(tc.width)

			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	for _, width := range componenttest.Widths() {
		componenttest.AssertFits(t, tree.New(tuitest.Theme(), tree.WithRoots(site()...)).Render(width), width)
		componenttest.AssertFits(t, tree.New(tuitest.Theme(), tree.WithEmptyMessage("No devices.")).Render(width), width)
	}
}
