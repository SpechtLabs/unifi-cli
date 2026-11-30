package components

import (
	"fmt"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/gauge"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// poe shows the power every PoE switch delivers.
type poe struct{}

// poeDraw is the PoE output of one switch.
type poeDraw struct {
	name  string
	watts float64
	ports int
}

// poeMaxLabelShare is the divisor of the share of the width the switch
// names may take.
const poeMaxLabelShare = 3

func (poe) Type() string { return "poe" }

func (poe) Sources() []dashboard.Part { return []dashboard.Part{dashboard.PartDevices} }

func (poe) Title() string              { return "PoE" }
func (poe) Settings() []widget.Setting { return nil }
func (poe) Grows() bool                { return false }
func (poe) Listing() bool              { return true }

func (poe) Description() string {
	return "Power over Ethernet delivered per switch, relative to the switch that delivers the most"
}

func (poe) Height(snapshot dashboard.Snapshot, _ int, _ widget.Options) int {
	return max(1, len(poeDraws(snapshot.Devices)))
}

func (poe) Frame(_ theme.Theme, snapshot dashboard.Snapshot, _ int, _ widget.Options) widget.Frame {
	total := 0.0
	for _, draw := range poeDraws(snapshot.Devices) {
		total += draw.watts
	}

	if total == 0 {
		return widget.Frame{}
	}

	return widget.Frame{Subtitle: fmt.Sprintf("%.1f W total", total), SubtitleTone: theme.TonePrimary}
}

func (poe) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, _ widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartDevices); failed != "" {
		return failed
	}

	draws := poeDraws(snapshot.Devices)
	if len(draws) == 0 {
		return hint(widgetTheme, width, "No switch on this site supplies PoE.")
	}

	highest, labelWidth := 0.0, 0
	for _, draw := range draws {
		highest = max(highest, draw.watts)
		labelWidth = max(labelWidth, format.Width(draw.name))
	}

	labelWidth = min(labelWidth, max(4, width/poeMaxLabelShare))
	lines := make([]string, 0, len(draws))

	for _, draw := range draws[:min(len(draws), max(1, height))] {
		percent := 0.0
		if highest > 0 {
			percent = draw.watts / highest * 100
		}

		lines = append(lines, gauge.New(widgetTheme,
			gauge.WithLabel(format.Truncate(draw.name, labelWidth, widgetTheme.Glyphs.Ellipsis)),
			gauge.WithLabelWidth(labelWidth),
			gauge.WithPercent(percent),
			gauge.WithTone(theme.TonePrimary),
			gauge.WithText(fmt.Sprintf("%5.1f W", draw.watts)+widgetTheme.Glyphs.Between()+plural(draw.ports, "port", "ports")),
		).Render(width))
	}

	return strings.Join(lines, "\n")
}

// poeDraws returns the PoE output of every switch with PoE ports, in
// device order.
func poeDraws(all []api.Device) []poeDraw {
	draws := []poeDraw{}

	for _, device := range sortedDevices(all) {
		draw, capable := poeDraw{name: device.Name}, false

		for _, port := range device.Ports {
			capable = capable || port.PoECapable

			if port.PoEActive {
				draw.watts += port.PoEWatts
				draw.ports++
			}
		}

		if capable {
			draws = append(draws, draw)
		}
	}

	return draws
}
