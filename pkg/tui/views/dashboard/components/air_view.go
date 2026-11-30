package components

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/heatmap"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// airView shows the channel utilization of every radio as a heatmap.
type airView struct{}

// bandOrder is the display order of the frequency bands.
var bandOrder = []string{"2.4GHz", "5GHz", "6GHz"} //nolint:gochecknoglobals // immutable lookup table

// The geometry of the heatmap: the narrowest and the widest a cell is
// drawn, the space after the row labels, and the divisor of the share of
// the width the row labels may take.
const (
	airMinCellWidth = 5

	// airLongLabelWidth is the cell width from which the columns are
	// headed "2.4 GHz" instead of "2.4G".
	airLongLabelWidth = 7
	airMaxCellWidth   = 12
	airLabelGap       = 2
	airLabelShare     = 3
)

// airViewLegendLines is the number of lines the legend adds.
const airViewLegendLines = 2

func (airView) Type() string { return "air-view" }

func (airView) Sources() []dashboard.Part { return []dashboard.Part{dashboard.PartDevices} }

func (airView) Title() string              { return "Air View" }
func (airView) Settings() []widget.Setting { return nil }
func (airView) Grows() bool                { return false }
func (airView) Listing() bool              { return false }

func (airView) Description() string {
	return "Channel utilization heatmap: one row per access point, one column per band, labeled with the channel"
}

func (airView) Height(snapshot dashboard.Snapshot, _ int, _ widget.Options) int {
	return max(1, len(accessPoints(snapshot.Devices))+1+airViewLegendLines)
}

func (airView) Frame(_ theme.Theme, snapshot dashboard.Snapshot, _ int, _ widget.Options) widget.Frame {
	busiest, channel := 0.0, 0

	for _, accessPoint := range accessPoints(snapshot.Devices) {
		for _, radio := range accessPoint.Radios {
			if radio.UtilizationPercent > busiest {
				busiest, channel = radio.UtilizationPercent, radio.Channel
			}
		}
	}

	if channel == 0 {
		return widget.Frame{Subtitle: "utilization"}
	}

	return widget.Frame{Subtitle: "utilization", Footer: "busiest: channel " + strconv.Itoa(channel) + " at " + strconv.Itoa(int(math.Round(busiest))) + "%"}
}

func (airView) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, _ widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartDevices); failed != "" {
		return failed
	}

	aps := sortedDevices(accessPoints(snapshot.Devices))

	slices.SortStableFunc(aps, func(left, right api.Device) int {
		return cmp.Compare(offlineRank(left), offlineRank(right))
	})

	bands := presentBands(aps)
	rows := make([]heatmap.Row, 0, len(aps))

	for _, accessPoint := range aps {
		rows = append(rows, airRow(accessPoint, bands))
	}

	cellWidth := airCellWidth(width, aps, len(bands))
	columns := make([]string, 0, len(bands))

	for _, band := range bands {
		label := strings.Replace(band, "GHz", " GHz", 1)
		if cellWidth < airLongLabelWidth {
			label = strings.Replace(band, "GHz", "G", 1)
		}

		columns = append(columns, label)
	}

	return heatmap.New(widgetTheme,
		heatmap.WithCellWidth(cellWidth),
		heatmap.WithColumns(columns...),
		heatmap.WithRows(rows...),
		heatmap.WithLegend(height >= len(rows)+1+airViewLegendLines),
		heatmap.WithEmptyMessage("The site has no access points."),
	).Render(width)
}

// offlineRank sorts the access points that are online first.
func offlineRank(accessPoint api.Device) int {
	if accessPoint.State == api.DeviceOnline {
		return 0
	}

	return 1
}

// airCellWidth sizes the cells to fill the width: at least airMinCellWidth,
// which holds a shade and a three-digit channel, at most airMaxCellWidth.
func airCellWidth(width int, aps []api.Device, bands int) int {
	if bands == 0 {
		return airMinCellWidth
	}

	labelWidth := 0
	for _, accessPoint := range aps {
		labelWidth = max(labelWidth, format.Width(accessPoint.Name))
	}

	labelWidth = min(labelWidth, max(1, width/airLabelShare))

	return max(airMinCellWidth, min(airMaxCellWidth, (width-labelWidth-airLabelGap-(bands-1))/bands))
}

// presentBands returns the bands any access point has a radio for, in
// display order.
func presentBands(aps []api.Device) []string {
	bands := []string{}

	for _, band := range bandOrder {
		for _, accessPoint := range aps {
			if slices.ContainsFunc(accessPoint.Radios, func(radio api.Radio) bool { return radio.Band == band }) {
				bands = append(bands, band)
				break
			}
		}
	}

	return bands
}

// airRow renders one access point: the utilization and the channel of its
// radio in every band. An access point that is not online has no data.
func airRow(accessPoint api.Device, bands []string) heatmap.Row {
	row := heatmap.Row{Label: accessPoint.Name, Values: make([]float64, len(bands)), Texts: make([]string, len(bands))}

	for index, band := range bands {
		row.Values[index] = math.NaN()

		for _, radio := range accessPoint.Radios {
			if radio.Band != band {
				continue
			}

			row.Texts[index] = strconv.Itoa(radio.Channel)

			if accessPoint.State == api.DeviceOnline {
				row.Values[index] = radio.UtilizationPercent
			}
		}
	}

	return row
}
