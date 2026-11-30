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

// topAPs ranks the access points by connected clients.
type topAPs struct{}

func (topAPs) Type() string { return "top-aps" }

func (topAPs) Sources() []dashboard.Part {
	return []dashboard.Part{dashboard.PartDevices, dashboard.PartClients}
}

func (topAPs) Title() string { return "Top Access Points" }
func (topAPs) Grows() bool   { return false }
func (topAPs) Listing() bool { return true }

func (topAPs) Description() string {
	return "Access points ranked by connected clients, with their WiFi experience"
}

func (topAPs) Settings() []widget.Setting {
	return []widget.Setting{{Name: optionLimit, Description: "number of access points shown", Default: "5"}}
}

func (topAPs) Height(snapshot dashboard.Snapshot, _ int, options widget.Options) int {
	return clampLimit(options.Int(optionLimit, defaultTopLimit), len(accessPoints(snapshot.Devices)))
}

func (topAPs) Frame(widgetTheme theme.Theme, snapshot dashboard.Snapshot, _ int, _ widget.Options) widget.Frame {
	aps := accessPoints(snapshot.Devices)
	if len(aps) == 0 {
		return widget.Frame{}
	}

	return widget.Frame{Subtitle: "clients" + widgetTheme.Glyphs.Between() + "experience", Footer: plural(len(aps), "access point", "access points")}
}

func (topAPs) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, options widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartDevices); failed != "" {
		return failed
	}

	aps := accessPoints(snapshot.Devices)

	slices.SortStableFunc(aps, func(left, right api.Device) int {
		return cmp.Or(cmp.Compare(right.Clients, left.Clients), strings.Compare(left.Name, right.Name))
	})

	bars := make([]barchart.Bar, 0, len(aps))

	for _, accessPoint := range aps {
		bars = append(bars, apBar(widgetTheme.Glyphs, accessPoint, snapshot))
	}

	return barchart.New(widgetTheme,
		barchart.WithBars(bars...),
		barchart.WithLimit(min(height, clampLimit(options.Int(optionLimit, defaultTopLimit), len(bars)))),
		barchart.WithEmptyMessage("The site has no access points."),
	).Render(width)
}

// apBar renders one access point: its client count as the bar, and the
// count and the experience as the text.
func apBar(glyphs theme.Glyphs, accessPoint api.Device, snapshot dashboard.Snapshot) barchart.Bar {
	if accessPoint.State != api.DeviceOnline {
		return barchart.Bar{Label: accessPoint.Name, Text: deviceStateWord(accessPoint.State), Tone: deviceTone(accessPoint.State)}
	}

	score := apExperience(accessPoint, snapshot)
	text := strconv.Itoa(accessPoint.Clients)

	if score > 0 {
		text += glyphs.Between() + fmt.Sprintf("%.0f%%", score)
	}

	return barchart.Bar{Label: accessPoint.Name, Value: float64(accessPoint.Clients), Text: text, Tone: experienceTone(score)}
}

// apExperience returns the experience of an access point: the average
// score of its clients, else the average satisfaction of its busy radios.
func apExperience(accessPoint api.Device, snapshot dashboard.Snapshot) float64 {
	sum, count := 0, 0

	for _, client := range snapshot.ClientsOf(accessPoint.MAC) {
		if client.Experience > 0 {
			sum += client.Experience
			count++
		}
	}

	if count == 0 {
		for _, radio := range accessPoint.Radios {
			if radio.Satisfaction > 0 {
				sum += radio.Satisfaction
				count++
			}
		}
	}

	if count == 0 {
		return 0
	}

	return float64(sum) / float64(count)
}
