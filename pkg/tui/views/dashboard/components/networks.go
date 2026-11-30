package components

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/barchart"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// networks shows how many clients each network holds.
type networks struct{}

// networkLoad is the client count of one network.
type networkLoad struct {
	name    string
	vlan    int
	clients int
}

func (networks) Type() string { return "networks" }

func (networks) Sources() []dashboard.Part { return []dashboard.Part{dashboard.PartClients} }

func (networks) Title() string { return "Networks" }
func (networks) Grows() bool   { return false }
func (networks) Listing() bool { return true }

func (networks) Description() string {
	return "Clients per network (VLAN)"
}

func (networks) Settings() []widget.Setting {
	return []widget.Setting{{Name: optionLimit, Description: "number of networks shown; 0 shows all", Default: "0"}}
}

func (networks) Height(snapshot dashboard.Snapshot, _ int, options widget.Options) int {
	return clampLimit(options.Int(optionLimit, 0), len(networkLoads(snapshot.Clients)))
}

func (networks) Frame(_ theme.Theme, snapshot dashboard.Snapshot, _ int, _ widget.Options) widget.Frame {
	loads := networkLoads(snapshot.Clients)
	if len(loads) == 0 {
		return widget.Frame{}
	}

	return widget.Frame{Subtitle: plural(len(loads), "network", "networks")}
}

func (networks) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, options widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartClients); failed != "" {
		return failed
	}

	loads := networkLoads(snapshot.Clients)
	bars := make([]barchart.Bar, 0, len(loads))

	for _, load := range loads {
		label := load.name
		if load.vlan > 0 {
			label = fmt.Sprintf("%s (%d)", load.name, load.vlan)
		}

		bars = append(bars, barchart.Bar{Label: label, Value: float64(load.clients), Text: strconv.Itoa(load.clients)})
	}

	return barchart.New(widgetTheme,
		barchart.WithBars(bars...),
		barchart.WithSeriesColors(true),
		barchart.WithLimit(min(height, clampLimit(options.Int(optionLimit, 0), len(bars)))),
		barchart.WithEmptyMessage("No clients are connected."),
	).Render(width)
}

// networkLoads counts the clients per network, fullest first. Clients
// without a network are grouped as VPN or as unassigned.
func networkLoads(connected []api.Client) []networkLoad {
	byName := map[string]*networkLoad{}

	for _, client := range connected {
		name := client.Network

		switch {
		case name != "":
		case client.Type == api.ClientVPN:
			name = wordVPN
		default:
			name = "Unassigned"
		}

		load, found := byName[name]
		if !found {
			load = &networkLoad{name: name, vlan: client.VLAN}
			byName[name] = load
		}

		load.clients++
	}

	loads := make([]networkLoad, 0, len(byName))
	for _, load := range byName {
		loads = append(loads, *load)
	}

	slices.SortFunc(loads, func(left, right networkLoad) int {
		return cmp.Or(cmp.Compare(right.clients, left.clients), strings.Compare(left.name, right.name))
	})

	return loads
}
