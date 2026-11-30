package diagram_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/diagram"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// gateway returns a gateway node with the given children.
func gateway(children ...diagram.Node) diagram.Node {
	return diagram.Node{
		Title: "Dream Machine Pro", Subtitle: []string{"192.168.1.1", "WAN 847 Mbps"},
		Icon: "GW", Tone: theme.ToneSuccess, Children: children,
	}
}

// fan returns a gateway with count switches beneath it.
func fan(count int) diagram.Node {
	children := make([]diagram.Node, 0, count)
	for index := 1; index <= count; index++ {
		children = append(children, diagram.Node{
			Title: fmt.Sprintf("Switch %d", index), Subtitle: []string{fmt.Sprintf("192.168.1.%d", index+1)},
			Icon: "SW", Tone: theme.ToneSuccess, Edge: diagram.Edge{Label: fmt.Sprintf("1 GbE · port %d", index)},
		})
	}

	return gateway(children...)
}

// site returns a three-level topology with wired and wireless links, mixed
// states, and boxes of different heights.
func site() diagram.Node {
	return gateway(
		diagram.Node{
			Title: "USW Pro 24 PoE", Subtitle: []string{"192.168.1.2", "18 clients"}, Icon: "SW", Tone: theme.ToneSuccess,
			Edge: diagram.Edge{Label: "10 GbE · port 9"},
			Children: []diagram.Node{
				{Title: "U6 Pro Living Room", Subtitle: []string{"12 clients"}, Icon: "AP", Tone: theme.ToneSuccess, Edge: diagram.Edge{Label: "1 GbE · port 3"}},
				{Title: "U6 Mesh Garage", Subtitle: []string{"offline"}, Icon: "AP", Tone: theme.ToneDanger, Edge: diagram.Edge{Label: "-71 dBm", Wireless: true}},
			},
		},
		diagram.Node{
			Title: "USW Flex Mini", Icon: "SW", Tone: theme.ToneWarning, Edge: diagram.Edge{Label: "1 GbE · port 5"},
			Children: []diagram.Node{
				{Title: "nas", Subtitle: []string{"192.168.1.10"}, Edge: diagram.Edge{Label: "2.5 GbE"}},
			},
		},
	)
}

// plain returns a topology with the separators of its edge labels written
// in ASCII, the way a view labels edges when the glyph set is ASCII: the
// labels are the caller's text, which the diagram draws as it is.
func plain(node diagram.Node) diagram.Node {
	node.Edge.Label = strings.ReplaceAll(node.Edge.Label, " ·", ",")

	children := make([]diagram.Node, 0, len(node.Children))
	for _, child := range node.Children {
		children = append(children, plain(child))
	}

	node.Children = children

	return node
}

// unlabeled returns a topology without edge labels or tones.
func unlabeled() diagram.Node {
	return diagram.Node{Title: "Gateway", Children: []diagram.Node{
		{Title: "Switch A", Children: []diagram.Node{{Title: "AP 1"}, {Title: "AP 2"}, {Title: "AP 3"}}},
		{Title: "Switch B"},
	}}
}

// flows returns a gateway with two switches whose links carry traffic
// details, one of them without a label.
func flows() diagram.Node {
	return gateway(
		diagram.Node{Title: "Core Switch", Icon: "SW", Tone: theme.ToneSuccess, Edge: diagram.Edge{Label: "10 GbE · port 9", Detail: "↓ 38 Mbps ↑ 4 Mbps", DetailTone: theme.ToneInfo}, Children: []diagram.Node{
			{Title: "AP Garage", Icon: "AP", Tone: theme.ToneSuccess, Edge: diagram.Edge{Label: "-61 dBm", Wireless: true, Detail: "↓ 1.2 Mbps ↑ 96 kbps"}},
		}},
		diagram.Node{Title: "Flex Mini", Icon: "SW", Tone: theme.ToneSuccess, Edge: diagram.Edge{Label: "1 GbE · port 5"}},
		diagram.Node{Title: "nas", Edge: diagram.Edge{Detail: "↓ 2 Mbps ↑ 410 Mbps"}},
	)
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		options []diagram.Option
	}{
		{name: "root-only", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(fan(0))}},
		{name: "one-child", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(fan(1))}},
		{name: "two-children", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(fan(2))}},
		{name: "five-children", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(fan(5))}},
		{name: "three-levels", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(site())}},
		{name: "unlabeled", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(unlabeled())}},
		{name: "wide-root", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(diagram.Node{
			Title: "A gateway with a very long name", Children: []diagram.Node{{Title: "a", Edge: diagram.Edge{Wireless: true}}},
		})}},
		{name: "wide-label", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(diagram.Node{
			Title: "gw", Children: []diagram.Node{
				{Title: "a", Edge: diagram.Edge{Label: "aggregated 2 x 10 GbE · ports 9-10"}},
				{Title: "b", Edge: diagram.Edge{Label: "1 GbE"}},
			},
		})}},
		{name: "wide-unicode", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(diagram.Node{
			Title: "東京オフィス", Icon: "GW", Tone: theme.ToneSuccess, Children: []diagram.Node{
				{Title: "会議室のアクセスポイント", Subtitle: []string{"クライアント 12"}, Tone: theme.ToneSuccess, Edge: diagram.Edge{Label: "ポート 3"}},
			},
		})}},
		{name: "max-box-width", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(site()), diagram.WithMaxBoxWidth(16)}},
		{name: "indented", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(site()), diagram.WithLayout(diagram.LayoutIndented)}},
		{name: "indented-unlabeled", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(unlabeled()), diagram.WithLayout(diagram.LayoutIndented)}},
		{name: "auto-falls-back", theme: tuitest.Theme(), width: 60, options: []diagram.Option{diagram.WithRoot(site())}},
		{name: "auto-fits", theme: tuitest.Theme(), width: 100, options: []diagram.Option{diagram.WithRoot(site())}},
		{name: "narrow", theme: tuitest.Theme(), width: 24, options: []diagram.Option{diagram.WithRoot(site())}},
		{name: "edge-details", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(flows())}},
		{name: "edge-details-indented", theme: tuitest.Theme(), width: 0, options: []diagram.Option{diagram.WithRoot(flows()), diagram.WithLayout(diagram.LayoutIndented)}},
		{name: "empty", theme: tuitest.Theme(), width: 40, options: []diagram.Option{diagram.WithEmptyMessage("No devices to draw.")}},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 0, options: []diagram.Option{diagram.WithRoot(plain(site()))}},
		{name: "ascii-indented", theme: tuitest.ASCIITheme(), width: 50, options: []diagram.Option{diagram.WithRoot(plain(site()))}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := diagram.New(tc.theme, tc.options...).Render(tc.width)

			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	for _, width := range append(componenttest.Widths(), 55, 89, 144) {
		for _, layout := range []diagram.Layout{diagram.LayoutAuto, diagram.LayoutTopDown, diagram.LayoutIndented} {
			rendered := diagram.New(tuitest.Theme(), diagram.WithRoot(site()), diagram.WithLayout(layout)).Render(width)

			componenttest.AssertFits(t, rendered, width)
		}
	}
}

func TestLayout(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		options []diagram.Option
		width   int
		want    diagram.Layout
	}{
		{name: "unlimited width draws top-down", options: []diagram.Option{diagram.WithRoot(site())}, width: 0, want: diagram.LayoutTopDown},
		{name: "fits", options: []diagram.Option{diagram.WithRoot(site())}, width: 120, want: diagram.LayoutTopDown},
		{name: "too wide falls back", options: []diagram.Option{diagram.WithRoot(site())}, width: 40, want: diagram.LayoutIndented},
		{name: "forced top-down", options: []diagram.Option{diagram.WithRoot(site()), diagram.WithLayout(diagram.LayoutTopDown)}, width: 40, want: diagram.LayoutTopDown},
		{name: "forced indented", options: []diagram.Option{diagram.WithRoot(site()), diagram.WithLayout(diagram.LayoutIndented)}, width: 200, want: diagram.LayoutIndented},
		{name: "no root", options: nil, width: 10, want: diagram.LayoutTopDown},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := diagram.New(tuitest.Theme(), tc.options...).Layout(tc.width); got != tc.want {
				t.Errorf("Layout(%d) = %q, want %q", tc.width, got, tc.want)
			}
		})
	}
}
