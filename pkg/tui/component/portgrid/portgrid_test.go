package portgrid_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/portgrid"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// faceplate returns the ports of a switch with copper ports and SFP cages
// in a deterministic mix of states.
func faceplate(copper, cages int) []portgrid.Port {
	ports := make([]portgrid.Port, 0, copper+cages)

	for index := 1; index <= copper; index++ {
		port := portgrid.Port{Idx: index, Enabled: index%11 != 0, Up: index%3 != 0, SpeedMbps: 1000, PoE: index%4 == 1}

		switch {
		case index%7 == 0:
			port.SpeedMbps = 100
		case index%5 == 0:
			port.SpeedMbps = 2500
		}

		ports = append(ports, port)
	}

	for index := 1; index <= cages; index++ {
		ports = append(ports, portgrid.Port{Idx: copper + index, Enabled: true, Up: index == 1, SpeedMbps: 10000, Uplink: index == 1, SFP: true})
	}

	return ports
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		options []portgrid.Option
	}{
		{name: "24-port", theme: tuitest.Theme(), width: 0, options: []portgrid.Option{portgrid.WithPorts(faceplate(24, 2)...)}},
		{name: "48-port", theme: tuitest.Theme(), width: 0, options: []portgrid.Option{portgrid.WithPorts(faceplate(48, 4)...)}},
		{name: "16-port", theme: tuitest.Theme(), width: 0, options: []portgrid.Option{portgrid.WithPorts(faceplate(16, 2)...)}},
		{name: "8-port", theme: tuitest.Theme(), width: 0, options: []portgrid.Option{portgrid.WithPorts(faceplate(8, 0)...)}},
		{name: "5-port", theme: tuitest.Theme(), width: 0, options: []portgrid.Option{portgrid.WithPorts(faceplate(5, 0)...)}},
		{name: "aggregation", theme: tuitest.Theme(), width: 0, options: []portgrid.Option{portgrid.WithPorts(faceplate(0, 8)...)}},
		{name: "unsorted", theme: tuitest.Theme(), width: 0, options: []portgrid.Option{portgrid.WithPorts(
			portgrid.Port{Idx: 3, Enabled: true}, portgrid.Port{Idx: 1, Enabled: true, Up: true, Uplink: true}, portgrid.Port{Idx: 2, Enabled: true, Up: true, PoE: true},
		)}},
		{name: "no-legend", theme: tuitest.Theme(), width: 0, options: []portgrid.Option{portgrid.WithPorts(faceplate(24, 2)...), portgrid.WithoutLegend(true)}},
		{name: "wrapped", theme: tuitest.Theme(), width: 40, options: []portgrid.Option{portgrid.WithPorts(faceplate(48, 4)...)}},
		{name: "narrow", theme: tuitest.Theme(), width: 14, options: []portgrid.Option{portgrid.WithPorts(faceplate(16, 2)...)}},
		{name: "empty", theme: tuitest.Theme(), width: 40, options: []portgrid.Option{portgrid.WithEmptyMessage("This device has no ports.")}},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 0, options: []portgrid.Option{portgrid.WithPorts(faceplate(24, 2)...)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := portgrid.New(tc.theme, tc.options...).Render(tc.width)

			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	for _, width := range componenttest.Widths() {
		componenttest.AssertFits(t, portgrid.New(tuitest.Theme(), portgrid.WithPorts(faceplate(48, 4)...)).Render(width), width)
		componenttest.AssertFits(t, portgrid.New(tuitest.Theme(), portgrid.WithPorts(faceplate(5, 0)...)).Render(width), width)
		componenttest.AssertFits(t, portgrid.New(tuitest.Theme(), portgrid.WithEmptyMessage("This device has no ports.")).Render(width), width)
	}
}
