package components

import (
	"fmt"
	"slices"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// health shows the state of every subsystem of the site.
type health struct{}

// The controller's keys of the subsystems.
const (
	subsystemInternet = "www"
	subsystemWAN      = "wan"
	subsystemLAN      = "lan"
	subsystemWLAN     = "wlan"
	subsystemVPN      = "vpn"
)

// subsystemOrder is the display order of the known subsystems.
var subsystemOrder = []string{subsystemInternet, subsystemWAN, subsystemLAN, subsystemWLAN, subsystemVPN} //nolint:gochecknoglobals // immutable lookup table

// subsystemNames maps the controller's subsystem keys onto display names.
var subsystemNames = map[string]string{ //nolint:gochecknoglobals // immutable lookup table
	subsystemInternet: "Internet",
	subsystemWAN:      "WAN",
	subsystemLAN:      "LAN",
	subsystemWLAN:     "WiFi",
	subsystemVPN:      wordVPN,
}

func (health) Type() string { return "health" }

func (health) Sources() []dashboard.Part {
	return []dashboard.Part{dashboard.PartStats, dashboard.PartClients}
}

func (health) Title() string              { return "Health" }
func (health) Settings() []widget.Setting { return nil }
func (health) Grows() bool                { return false }
func (health) Listing() bool              { return true }

func (health) Description() string {
	return "State of every subsystem (Internet, WAN, LAN, WiFi, VPN) with device and client counts"
}

func (health) Height(snapshot dashboard.Snapshot, _ int, _ widget.Options) int {
	return max(1, len(snapshot.Stats.Health))
}

func (health) Frame(_ theme.Theme, snapshot dashboard.Snapshot, _ int, _ widget.Options) widget.Frame {
	degraded, down := 0, 0

	for _, subsystem := range snapshot.Stats.Health {
		switch healthTone(subsystem.Status) {
		case theme.ToneWarning:
			degraded++
		case theme.ToneDanger:
			down++
		}
	}

	switch {
	case len(snapshot.Stats.Health) == 0:
		return widget.Frame{}
	case down > 0:
		return widget.Frame{Subtitle: plural(down, "subsystem down", "subsystems down"), SubtitleTone: theme.ToneDanger}
	case degraded > 0:
		return widget.Frame{Subtitle: plural(degraded, "degraded", "degraded"), SubtitleTone: theme.ToneWarning}
	}

	return widget.Frame{Subtitle: "all healthy", SubtitleTone: theme.ToneSuccess}
}

func (health) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, _ int, _ widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartStats); failed != "" {
		return failed
	}

	rows := make([][]table.Cell, 0, len(snapshot.Stats.Health))

	for _, subsystem := range orderedHealth(snapshot.Stats.Health) {
		tone := healthTone(subsystem.Status)

		detailTone := theme.ToneMuted
		if tone != theme.ToneSuccess {
			detailTone = tone
		}

		rows = append(rows, []table.Cell{
			table.Toned(marked(widgetTheme.Glyphs, tone, subsystemName(subsystem.Subsystem)), tone),
			table.Toned(healthDetail(widgetTheme.Glyphs, subsystem, snapshot), detailTone),
		})
	}

	return table.New(widgetTheme,
		table.WithColumns(table.Column{Header: "Subsystem"}, table.Column{Header: "Detail", Flex: true}),
		table.WithRows(rows...),
		table.WithoutHeader(true),
		table.WithEmptyMessage("The controller reports no health data."),
	).Render(width)
}

// orderedHealth sorts the subsystems into display order, unknown ones last
// by name.
func orderedHealth(subsystems []api.SubsystemHealth) []api.SubsystemHealth {
	ordered := slices.Clone(subsystems)

	rank := func(key string) int {
		if index := slices.Index(subsystemOrder, key); index >= 0 {
			return index
		}

		return len(subsystemOrder)
	}

	slices.SortStableFunc(ordered, func(left, right api.SubsystemHealth) int {
		if byRank := rank(left.Subsystem) - rank(right.Subsystem); byRank != 0 {
			return byRank
		}

		return strings.Compare(left.Subsystem, right.Subsystem)
	})

	return ordered
}

// subsystemName returns the display name of a subsystem.
func subsystemName(key string) string {
	if name, known := subsystemNames[key]; known {
		return name
	}

	return strings.ToUpper(key)
}

// healthTone maps a subsystem status onto a tone.
func healthTone(statusText string) theme.Tone {
	switch statusText {
	case "ok":
		return theme.ToneSuccess
	case "warning":
		return theme.ToneWarning
	case "error":
		return theme.ToneDanger
	}

	return theme.ToneMuted
}

// healthDetail summarizes the devices and clients of a subsystem, as in
// "3 of 4 APs · 24 clients".
func healthDetail(glyphs theme.Glyphs, subsystem api.SubsystemHealth, snapshot dashboard.Snapshot) string {
	parts := []string{}

	switch subsystem.Subsystem {
	case subsystemInternet:
		if wan, found := snapshot.ActiveWAN(); found && wan.ISP != "" {
			parts = append(parts, wan.ISP)
		}
	case subsystemWAN:
		parts = append(parts, deviceCount(subsystem, "gateway", "gateways"))
	case subsystemLAN:
		parts = append(parts, deviceCount(subsystem, "switch", "switches"))
	case subsystemWLAN:
		parts = append(parts, deviceCount(subsystem, "AP", "APs"))
	default:
		if subsystem.Devices > 0 {
			parts = append(parts, deviceCount(subsystem, "device", "devices"))
		}
	}

	clientCount := subsystem.Clients
	if subsystem.Subsystem == subsystemVPN && clientCount == 0 {
		clientCount = mixOf(snapshot.Clients).vpn
	}

	if clientCount > 0 && subsystem.Subsystem != subsystemInternet {
		parts = append(parts, plural(clientCount, "client", "clients"))
	}

	if len(parts) == 0 && subsystem.Subsystem == subsystemVPN && healthTone(subsystem.Status) == theme.ToneMuted {
		return "no tunnels"
	}

	if len(parts) == 0 {
		return healthWord(subsystem.Status)
	}

	return strings.Join(parts, glyphs.Between())
}

// deviceCount formats the devices of a subsystem, naming how many of them
// are online when some are not.
func deviceCount(subsystem api.SubsystemHealth, singular, pluralForm string) string {
	if subsystem.Offline == 0 {
		return plural(subsystem.Devices, singular, pluralForm)
	}

	return fmt.Sprintf("%d of %s", subsystem.Devices-subsystem.Offline, plural(subsystem.Devices, singular, pluralForm))
}

// healthWord names a subsystem status, for subsystems without devices or
// clients to count.
func healthWord(statusText string) string {
	switch statusText {
	case "ok":
		return "healthy"
	case "warning":
		return "degraded"
	case "error":
		return "down"
	}

	return wordUnknown
}
