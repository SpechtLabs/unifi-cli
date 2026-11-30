package layout_test

import (
	"slices"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/panel"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// widget renders a panel of the given size.
func widget(panelTheme theme.Theme, title, body string, width, height int) string {
	return panel.New(panelTheme, panel.WithTitle(title), panel.WithBody(body)).Render(width, height)
}

// dashboard composes a screen of panels for a width: two columns on top,
// a responsive grid below.
func dashboard(panelTheme theme.Theme, width int) string {
	const gap = 2

	widths := layout.Split(width, gap, []int{2, 1})
	top := layout.Columns(width, gap, []int{2, 1},
		widget(panelTheme, "Traffic", "down  847 Mbps\nup    42 Mbps\npeak  1.2 Gbps", widths[0], 0),
		widget(panelTheme, "Internet", "online", widths[1], 0),
	)

	titles := []string{"Gateway", "Switches", "Access Points", "Clients", "Alerts"}
	columns := layout.GridColumns(width, gap, 22, len(titles))
	cellWidth := layout.CellWidth(width, gap, columns)

	cells := make([]string, 0, len(titles))
	for _, title := range titles {
		cells = append(cells, widget(panelTheme, title, "ok", cellWidth, 0))
	}

	return layout.Rows(1, top, layout.Grid(width, gap, columns, cells...))
}

func TestCompose(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		width    int
		rendered string
	}{
		{name: "dashboard-wide", width: 100, rendered: dashboard(tuitest.Theme(), 100)},
		{name: "dashboard-medium", width: 72, rendered: dashboard(tuitest.Theme(), 72)},
		{name: "dashboard-narrow", width: 40, rendered: dashboard(tuitest.Theme(), 40)},
		{name: "dashboard-ascii", width: 72, rendered: dashboard(tuitest.ASCIITheme(), 72)},
		{name: "columns-equal", width: 41, rendered: layout.Columns(41, 1, nil, "one\ntwo", "three", "four\nfive\nsix")},
		{name: "columns-truncate", width: 12, rendered: layout.Columns(12, 2, []int{1, 1}, "Living Room", "東京オフィス")},
		{name: "columns-missing", width: 20, rendered: layout.Columns(20, 2, []int{1, 1, 1}, "a", "b")},
		{name: "flow", width: 30, rendered: layout.Flow(30, 2, "aaaaaaaaaa\naaaaaaaaaa", "bbbbbbbbbb", "cccccccccc", "dddddddddddddddddddd")},
		{name: "flow-unlimited", width: 0, rendered: layout.Flow(0, 2, "aaaa", "", "bbbb", "cccc")},
		{name: "center", width: 20, rendered: layout.Center("ab\nabcd", 20)},
		{name: "rows", width: 0, rendered: layout.Rows(1, "one", "", "two", "three")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			componenttest.AssertFits(t, tc.rendered, tc.width)
			tuitest.Golden(t, tc.name, tc.rendered)
		})
	}
}

func TestComposeNeverOverflows(t *testing.T) {
	t.Parallel()

	for _, width := range componenttest.Widths() {
		componenttest.AssertFits(t, dashboard(tuitest.Theme(), width), width)
		componenttest.AssertFits(t, layout.Flow(width, 2, "aaaaaaaaaa", "bbbbbbbbbb", "cccccccccc"), width)
		componenttest.AssertRectangular(t, layout.Columns(width, 1, []int{3, 1}, "Living Room\nOffice", "online"), width)
		componenttest.AssertRectangular(t, layout.Box("Living Room\nOffice", width, 3), width)
	}
}

func TestSplit(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		width  int
		gap    int
		ratios []int
		want   []int
	}{
		{name: "no ratios", width: 80, gap: 2, ratios: nil, want: nil},
		{name: "single", width: 80, gap: 2, ratios: []int{1}, want: []int{80}},
		{name: "equal", width: 82, gap: 2, ratios: []int{1, 1}, want: []int{40, 40}},
		{name: "weighted", width: 92, gap: 2, ratios: []int{2, 1}, want: []int{60, 30}},
		{name: "leftover goes first", width: 12, gap: 1, ratios: []int{1, 1, 1}, want: []int{4, 3, 3}},
		{name: "zero ratio counts as one", width: 21, gap: 1, ratios: []int{0, 1}, want: []int{10, 10}},
		{name: "narrower than the gaps", width: 1, gap: 2, ratios: []int{1, 1}, want: []int{0, 0}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := layout.Split(tc.width, tc.gap, tc.ratios); !slices.Equal(got, tc.want) {
				t.Errorf("Split(%d, %d, %v) = %v, want %v", tc.width, tc.gap, tc.ratios, got, tc.want)
			}
		})
	}
}

func TestMeasures(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		got  int
		want int
	}{
		{name: "height of empty", got: layout.Height(""), want: 0},
		{name: "height of one line", got: layout.Height("a"), want: 1},
		{name: "height of three lines", got: layout.Height("a\nb\nc"), want: 3},
		{name: "width of wide text", got: layout.Width("ab\n日本語"), want: 6},
		{name: "grid columns fit", got: layout.GridColumns(100, 2, 22, 5), want: 4},
		{name: "grid columns capped by count", got: layout.GridColumns(200, 2, 22, 3), want: 3},
		{name: "grid columns at least one", got: layout.GridColumns(10, 2, 22, 3), want: 1},
		{name: "grid columns without cells", got: layout.GridColumns(100, 2, 22, 0), want: 0},
		{name: "cell width", got: layout.CellWidth(100, 2, 4), want: 23},
		{name: "cell width without columns", got: layout.CellWidth(100, 2, 0), want: 0},
		{name: "equal height", got: layout.Height(layout.EqualHeight("a", "b\nc\nd")[0]), want: 3},
		{name: "boxed height", got: layout.Height(layout.Box("a\nb\nc", 4, 2)), want: 2},
		{name: "empty grid", got: layout.Height(layout.Grid(40, 2, 0, "a")), want: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if tc.got != tc.want {
				t.Errorf("got %d, want %d", tc.got, tc.want)
			}
		})
	}
}

// TestASCIIThemeDrawsOnlyASCII guards the ASCII glyph set: the goldens
// rendered with it must not hold a single non-ASCII rune.
func TestASCIIThemeDrawsOnlyASCII(t *testing.T) {
	t.Parallel()

	componenttest.AssertASCIIGoldens(t)
}
