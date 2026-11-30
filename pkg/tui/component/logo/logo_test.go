package logo_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/logo"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// full returns the options of a logo with a tagline and a version.
func full() []logo.Option {
	return []logo.Option{logo.WithTagline("UniFi Network from your terminal"), logo.WithVersion("v0.4.0 (a1b2c3d) darwin/arm64")}
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		options []logo.Option
	}{
		{name: "default", theme: tuitest.Theme(), width: 0, options: full()},
		{name: "bare", theme: tuitest.Theme(), width: 0, options: nil},
		{name: "tagline-only", theme: tuitest.Theme(), width: 0, options: []logo.Option{logo.WithTagline("UniFi Network from your terminal")}},
		{name: "stacked", theme: tuitest.Theme(), width: 36, options: full()},
		{name: "narrow", theme: tuitest.Theme(), width: 12, options: full()},
		{name: "compact", theme: tuitest.Theme(), width: 0, options: append(full(), logo.WithCompact(true))},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 0, options: full()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := logo.New(tc.theme, tc.options...).Render(tc.width)

			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	for _, width := range componenttest.Widths() {
		componenttest.AssertFits(t, logo.New(tuitest.Theme(), full()...).Render(width), width)
		componenttest.AssertFits(t, logo.New(tuitest.ASCIITheme(), full()...).Render(width), width)
	}
}
