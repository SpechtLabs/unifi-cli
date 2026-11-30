package topology

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/topology"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// plural formats a count with its noun.
func plural(count int, singular, pluralForm string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, singular)
	}

	return fmt.Sprintf("%d %s", count, pluralForm)
}

// deviceIcon names a device's role in two letters.
func deviceIcon(deviceType api.DeviceType) string {
	switch deviceType {
	case api.DeviceGateway:
		return "GW"
	case api.DeviceSwitch:
		return "SW"
	case api.DeviceAccessPoint:
		return "AP"
	case api.DeviceOther:
		return ""
	}

	return ""
}

// deviceTone maps a device's state onto a tone.
func deviceTone(state api.DeviceState) theme.Tone {
	switch state {
	case api.DeviceOnline:
		return theme.ToneSuccess
	case api.DeviceOffline:
		return theme.ToneDanger
	case api.DeviceUpdating, api.DeviceAdopting:
		return theme.ToneWarning
	case api.DevicePendingAdoption:
		return theme.ToneInfo
	case api.DeviceUnknown:
		return theme.ToneMuted
	}

	return theme.ToneMuted
}

// deviceState describes a device that is not plainly online, or "".
func deviceState(device *api.Device) string {
	switch device.State {
	case api.DeviceOnline:
		return ""
	case api.DeviceOffline:
		return "offline"
	case api.DeviceUpdating:
		return "updating firmware"
	case api.DeviceAdopting:
		return "adopting"
	case api.DevicePendingAdoption:
		return "pending adoption"
	case api.DeviceUnknown:
		return "state unknown"
	}

	return ""
}

// deviceFacts returns what is worth knowing about a device besides its
// name: its address, and its state or its client count.
func deviceFacts(device *api.Device) []string {
	facts := []string{}

	if device.IP != "" {
		facts = append(facts, device.IP)
	}

	if state := deviceState(device); state != "" {
		return append(facts, state)
	}

	if device.Clients > 0 {
		facts = append(facts, plural(device.Clients, "client", "clients"))
	}

	return facts
}

// linkLabel describes a link: the speed and the parent's port of a wired
// one, the band and the signal of a wireless one.
func linkLabel(link topology.Link) string {
	parts := []string{}

	if link.Wireless {
		if link.Band != "" {
			parts = append(parts, strings.Replace(link.Band, "GHz", " GHz", 1))
		}

		if link.SignalDBm != 0 {
			parts = append(parts, format.Signal(link.SignalDBm))
		}

		if len(parts) == 0 {
			parts = append(parts, "mesh")

			if link.SpeedMbps > 0 {
				parts = append(parts, format.Rate(int64(link.SpeedMbps)*megabit))
			}
		}

		return strings.Join(parts, " · ")
	}

	if link.SpeedMbps > 0 {
		parts = append(parts, format.Speed(link.SpeedMbps))
	}

	if link.PortIdx > 0 {
		parts = append(parts, fmt.Sprintf("port %d", link.PortIdx))
	}

	return strings.Join(parts, " · ")
}

// megabit is the number of bits per second in one Mbps.
const megabit = 1_000_000

// flow describes the traffic over a link, as in "↓ 38 Mbps ↑ 4 Mbps", or
// "" when the link is idle or its rates are unknown. Down is toward the
// node, up toward the gateway.
func flow(glyphs theme.Glyphs, downBps, upBps int64) string {
	if downBps <= 0 && upBps <= 0 {
		return ""
	}

	return glyphs.ArrowDown + " " + format.Rate(downBps) + " " + glyphs.ArrowUp + " " + format.Rate(upBps)
}

// nodeFlow returns the traffic over the link above a node.
func nodeFlow(glyphs theme.Glyphs, node *topology.Node) string {
	switch {
	case node.Device != nil && node.Device.State == api.DeviceOnline:
		return flow(glyphs, node.Device.TxRateBps, node.Device.RxRateBps)
	case node.Client != nil:
		return flow(glyphs, node.Client.TxRateBps, node.Client.RxRateBps)
	}

	return ""
}

// split separates a node's children into devices and clients, the clients
// busiest first so a summary names the ones that matter.
func split(node *topology.Node) (devices, clients []*topology.Node) {
	for _, child := range node.Children {
		if child.Client != nil {
			clients = append(clients, child)
			continue
		}

		devices = append(devices, child)
	}

	slices.SortStableFunc(clients, func(left, right *topology.Node) int {
		return cmp.Compare(
			right.Client.TxRateBps+right.Client.RxRateBps,
			left.Client.TxRateBps+left.Client.RxRateBps,
		)
	})

	return devices, clients
}

// activeWAN returns the connection traffic uses: the active one, else the
// first.
func activeWAN(wans []api.WAN) (api.WAN, bool) {
	for _, wan := range wans {
		if wan.Active {
			return wan, true
		}
	}

	if len(wans) == 0 {
		return api.WAN{}, false
	}

	return wans[0], true
}

// wanState names the role of a connection.
func wanState(wan api.WAN) string {
	switch {
	case !wan.Up:
		return "down"
	case wan.Active:
		return "active"
	}

	return "standby"
}

// internetTone grades the internet connection as a whole.
func internetTone(wans []api.WAN) theme.Tone {
	up := 0

	for _, wan := range wans {
		if wan.Up {
			up++
		}
	}

	switch {
	case len(wans) == 0:
		return theme.ToneMuted
	case up == 0:
		return theme.ToneDanger
	case up < len(wans):
		return theme.ToneWarning
	}

	return theme.ToneSuccess
}

// gateways separates the roots into the gateways, which hang below the
// internet, and the devices without an uplink.
func gateways(roots []*topology.Node) (connected, loose []*topology.Node) {
	for _, root := range roots {
		if root.Device != nil && root.Device.Type == api.DeviceGateway {
			connected = append(connected, root)
			continue
		}

		loose = append(loose, root)
	}

	return connected, loose
}
