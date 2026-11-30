package topology_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/dashboard/dashboardtest"
	"github.com/spechtlabs/unifi-cli/pkg/topology"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	topologyview "github.com/spechtlabs/unifi-cli/pkg/tui/views/topology"
)

// site builds the demo site's topology, with or without clients.
func site(t *testing.T, clients bool) topologyview.Site {
	t.Helper()

	snapshot := dashboardtest.Local(t)

	return topologyview.Site{
		Tree: topology.Build(snapshot.Devices, snapshot.Clients, topology.Options{Clients: clients}),
		WANs: snapshot.Stats.WANs,
	}
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		clients bool
		options topologyview.Options
	}{
		{name: "devices-160", theme: tuitest.Theme(), width: 160},
		{name: "devices-100", theme: tuitest.Theme(), width: 100},
		{name: "devices-60", theme: tuitest.Theme(), width: 60},
		{name: "devices-40", theme: tuitest.Theme(), width: 40},
		{name: "clients-160", theme: tuitest.Theme(), width: 160, clients: true},
		{name: "clients-220", theme: tuitest.Theme(), width: 220, clients: true},
		{name: "clients-100", theme: tuitest.Theme(), width: 100, clients: true},
		{name: "clients-60", theme: tuitest.Theme(), width: 60, clients: true},
		{name: "tree-100", theme: tuitest.Theme(), width: 100, options: topologyview.Options{Layout: topologyview.LayoutTree}},
		{name: "tree-clients-120", theme: tuitest.Theme(), width: 120, clients: true, options: topologyview.Options{Layout: topologyview.LayoutTree, MaxClients: 2}},
		{name: "ascii-devices-160", theme: tuitest.ASCIITheme(), width: 160},
		{name: "ascii-clients-100", theme: tuitest.ASCIITheme(), width: 100, clients: true},
		{name: "ascii-tree-80", theme: tuitest.ASCIITheme(), width: 80, options: topologyview.Options{Layout: topologyview.LayoutTree}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := topologyview.Render(tc.theme, site(t, tc.clients), tc.width, tc.options)

			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderDegrades(t *testing.T) {
	t.Parallel()

	full := site(t, true)

	cases := []struct {
		name string
		site topologyview.Site
	}{
		{name: "full", site: full},
		{name: "empty", site: topologyview.Site{}},
		{name: "no-wans", site: topologyview.Site{Tree: full.Tree}},
	}

	for _, tc := range cases {
		for _, layout := range topologyview.Layouts() {
			t.Run(fmt.Sprintf("%s/%s", tc.name, layout), func(t *testing.T) {
				t.Parallel()

				for _, width := range append(componenttest.Widths(), 0, 30, 55, 56, 300) {
					rendered := topologyview.Render(tuitest.Theme(), tc.site, width, topologyview.Options{Layout: layout})
					componenttest.AssertFits(t, rendered, width)

					if rendered == "" {
						t.Errorf("width %d renders nothing", width)
					}
				}
			})
		}
	}
}

func TestLegend(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		width   int
		options topologyview.Options
		want    []string
		absent  []string
	}{
		{name: "diagram explains its connectors", width: 160, want: []string{"wired", "wireless", "current traffic"}},
		{name: "narrow wraps instead of truncating", width: 40, options: topologyview.Options{Layout: topologyview.LayoutDiagram}, want: []string{"wired", "wireless", "current traffic"}, absent: []string{"traff…"}},
		{name: "tree has no connectors to explain", width: 100, options: topologyview.Options{Layout: topologyview.LayoutTree}, want: []string{"9 devices", "current traffic"}, absent: []string{"wired", "wireless"}},
		{name: "narrow auto draws the tree", width: 30, want: []string{"current traffic"}, absent: []string{"wired", "…\n"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := tuitest.Strip(topologyview.Render(tuitest.Theme(), site(t, false), tc.width, tc.options))
			lines := strings.Split(rendered, "\n\n")
			legend := lines[len(lines)-1]

			componenttest.AssertFits(t, rendered, tc.width)

			for _, want := range tc.want {
				if !strings.Contains(legend, want) {
					t.Errorf("the legend lacks %q:\n%s", want, legend)
				}
			}

			for _, absent := range tc.absent {
				if strings.Contains(legend, absent) {
					t.Errorf("the legend contains %q:\n%s", absent, legend)
				}
			}
		})
	}
}
