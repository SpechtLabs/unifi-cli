package header_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/header"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// full returns the options of a header with every part set.
func full() []header.Option {
	return []header.Option{
		header.WithContext("home"), header.WithSite("Default"),
		header.WithItems(
			header.Item{Text: "refreshed 5s ago"},
			header.Item{Text: "v9.0.114"},
			header.Item{Text: "● Online", Tone: theme.ToneSuccess},
		),
	}
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		options []header.Option
	}{
		{name: "default", theme: tuitest.Theme(), width: 80, options: full()},
		{name: "filled", theme: tuitest.Theme(), width: 80, options: append(full(), header.WithFill(true))},
		{name: "natural", theme: tuitest.Theme(), width: 0, options: full()},
		{name: "drops-items", theme: tuitest.Theme(), width: 48, options: full()},
		{name: "narrow", theme: tuitest.Theme(), width: 20, options: full()},
		{name: "brand-only", theme: tuitest.Theme(), width: 40, options: nil},
		{name: "custom-brand", theme: tuitest.Theme(), width: 60, options: []header.Option{
			header.WithApplication(""), header.WithSite("東京オフィス"), header.WithItems(header.Item{Text: "3 sites"}),
		}},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 80, options: []header.Option{
			header.WithContext("home"), header.WithSite("Default"), header.WithItems(header.Item{Text: "v9.0.114"}, header.Item{Text: "* Online", Tone: theme.ToneSuccess}),
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := header.New(tc.theme, tc.options...).Render(tc.width)

			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)
			componenttest.AssertHeight(t, rendered, 1)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	for _, width := range append(componenttest.Widths(), 55, 89) {
		for _, fill := range []bool{false, true} {
			rendered := header.New(tuitest.Theme(), append(full(), header.WithFill(fill))...).Render(width)

			componenttest.AssertFits(t, rendered, width)

			if fill {
				componenttest.AssertRectangular(t, rendered, width)
			}
		}
	}
}
