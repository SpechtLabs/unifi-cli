package skeleton_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/skeleton"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		theme  theme.Theme
		width  int
		height int
	}{
		{name: "default", theme: tuitest.Theme(), width: 40, height: 6},
		{name: "narrow", theme: tuitest.Theme(), width: 1, height: 3},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 24, height: 4},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := skeleton.Render(tc.theme, tc.width, tc.height)

			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)
			componenttest.AssertHeight(t, rendered, tc.height)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderWithoutRoom(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{0, 3}, {10, 0}, {-1, -1}} {
		if rendered := skeleton.Render(tuitest.Theme(), size[0], size[1]); rendered != "" {
			t.Errorf("Render(%d, %d) = %q, want nothing", size[0], size[1], rendered)
		}
	}
}
