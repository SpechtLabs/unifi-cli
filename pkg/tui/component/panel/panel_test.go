package panel_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/panel"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

const body = "Gateway   Dream Machine Pro\nUptime    12d 4h\nClients   47"

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		height  int
		options []panel.Option
	}{
		{name: "default", theme: tuitest.Theme(), width: 40, options: []panel.Option{panel.WithTitle("Internet"), panel.WithBody(body)}},
		{name: "full", theme: tuitest.Theme(), width: 44, options: []panel.Option{
			panel.WithTitle("Internet"), panel.WithSubtitle("online"), panel.WithSubtitleTone(theme.ToneSuccess),
			panel.WithFooter("1/3"), panel.WithBody(body),
		}},
		{name: "natural", theme: tuitest.Theme(), options: []panel.Option{panel.WithTitle("Internet"), panel.WithSubtitle("online"), panel.WithBody(body)}},
		{name: "fixed-height", theme: tuitest.Theme(), width: 40, height: 8, options: []panel.Option{panel.WithTitle("Internet"), panel.WithBody(body)}},
		{name: "cut-height", theme: tuitest.Theme(), width: 40, height: 4, options: []panel.Option{panel.WithTitle("Internet"), panel.WithBody(body)}},
		{name: "padded", theme: tuitest.Theme(), width: 40, options: []panel.Option{
			panel.WithTitle("Internet"), panel.WithBody(body), panel.WithPadding(3), panel.WithVerticalPadding(1),
		}},
		{name: "toned", theme: tuitest.Theme(), width: 40, options: []panel.Option{
			panel.WithTitle("WAN failover"), panel.WithTone(theme.ToneDanger), panel.WithBody("Primary uplink is down."),
		}},
		{name: "focused", theme: tuitest.Theme(), width: 40, options: []panel.Option{
			panel.WithTitle("Internet"), panel.WithSubtitle("online"), panel.WithFocus(true), panel.WithBody(body),
		}},
		{name: "focused-ascii", theme: tuitest.ASCIITheme(), width: 40, options: []panel.Option{
			panel.WithTitle("Internet"), panel.WithFocus(true), panel.WithBody(body),
		}},
		{name: "narrow", theme: tuitest.Theme(), width: 18, options: []panel.Option{
			panel.WithTitle("Internet connectivity"), panel.WithSubtitle("online"), panel.WithBody(body),
		}},
		{name: "wide-unicode", theme: tuitest.Theme(), width: 24, options: []panel.Option{panel.WithTitle("ネットワーク"), panel.WithBody("東京オフィスのスイッチ機器一覧\n状態: 良好")}},
		{name: "empty", theme: tuitest.Theme(), width: 24, options: nil},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 44, options: []panel.Option{
			panel.WithTitle("Internet"), panel.WithSubtitle("online"), panel.WithFooter("1/3"), panel.WithBody(body),
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := panel.New(tc.theme, tc.options...).Render(tc.width, tc.height)

			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)

			if tc.width > 0 {
				componenttest.AssertRectangular(t, rendered, tc.width)
			}

			if tc.height > 0 {
				componenttest.AssertHeight(t, rendered, tc.height)
			}

			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	options := []panel.Option{
		panel.WithTitle("Internet connectivity"), panel.WithSubtitle("online"),
		panel.WithFooter("page 1 of 3"), panel.WithBody(body), panel.WithVerticalPadding(1),
	}

	for _, width := range componenttest.Widths() {
		for _, height := range []int{0, 1, 2, 3, 6} {
			rendered := panel.New(tuitest.Theme(), options...).Render(width, height)

			componenttest.AssertFits(t, rendered, width)

			if height > 0 && width >= 2 {
				componenttest.AssertHeight(t, rendered, height)
			}
		}
	}
}

func TestInnerSize(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		options    []panel.Option
		width      int
		height     int
		wantWidth  int
		wantHeight int
	}{
		{name: "default padding", width: 40, height: 10, wantWidth: 36, wantHeight: 8},
		{name: "no padding", options: []panel.Option{panel.WithPadding(0)}, width: 40, height: 10, wantWidth: 38, wantHeight: 8},
		{name: "vertical padding", options: []panel.Option{panel.WithVerticalPadding(1)}, width: 40, height: 10, wantWidth: 36, wantHeight: 6},
		{name: "too small", width: 1, height: 1, wantWidth: 0, wantHeight: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			subject := panel.New(tuitest.Theme(), tc.options...)
			if got := subject.InnerWidth(tc.width); got != tc.wantWidth {
				t.Errorf("InnerWidth(%d) = %d, want %d", tc.width, got, tc.wantWidth)
			}

			if got := subject.InnerHeight(tc.height); got != tc.wantHeight {
				t.Errorf("InnerHeight(%d) = %d, want %d", tc.height, got, tc.wantHeight)
			}
		})
	}
}
