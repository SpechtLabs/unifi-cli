package widgets

import (
	"strconv"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/plot"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// devices lists the site's devices with their load.
type devices struct{}

// The widths from which the device table gains columns.
const (
	devicesUptimeWidth  = 34
	devicesMetersWidth  = 52
	devicesModelWidth   = 86
	devicesAddressWidth = 96
)

// meterCells is the width of the bar of a load meter.
const meterCells = 5

// The load percentages from which a meter turns to warning and danger.
const (
	loadWarning = 70
	loadDanger  = 90
)

func (devices) Type() string { return "devices" }

func (devices) Sources() []dashboard.Part { return []dashboard.Part{dashboard.PartDevices} }

func (devices) Title() string              { return "Devices" }
func (devices) Settings() []widget.Setting { return nil }
func (devices) Grows() bool                { return false }
func (devices) Listing() bool              { return true }

func (devices) Description() string {
	return "Compact device table: state, name, model, uptime, clients, CPU and memory meters"
}

func (devices) Height(snapshot dashboard.Snapshot, _ int, _ widget.Options) int {
	return len(snapshot.Devices) + 1
}

func (devices) Frame(_ theme.Theme, snapshot dashboard.Snapshot, _ int, _ widget.Options) widget.Frame {
	offline, updates := 0, 0

	for _, device := range snapshot.Devices {
		if device.State == api.DeviceOffline {
			offline++
		}

		if device.Upgradable {
			updates++
		}
	}

	frame := widget.Frame{Subtitle: plural(len(snapshot.Devices), "device", "devices")}

	if offline > 0 {
		frame.Subtitle, frame.SubtitleTone = plural(offline, "offline", "offline"), theme.ToneDanger
	}

	if updates > 0 {
		frame.Footer = plural(updates, "update available", "updates available")
	}

	return frame
}

func (devices) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, _ int, _ widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartDevices); failed != "" {
		return failed
	}

	columns := []table.Column{{Header: "Device", Flex: true}}
	columns = appendIf(columns, width >= devicesModelWidth, table.Column{Header: "Model", Flex: true})
	columns = appendIf(columns, width >= devicesAddressWidth, table.Column{Header: "IP"})
	columns = appendIf(columns, width >= devicesUptimeWidth, table.Column{Header: "Uptime", Align: table.Right})
	columns = append(columns, table.Column{Header: "Clients", Align: table.Right})
	columns = appendIf(columns, width >= devicesMetersWidth, table.Column{Header: "CPU"}, table.Column{Header: "Memory"})

	sorted := sortedDevices(snapshot.Devices)
	rows := make([][]table.Cell, 0, len(sorted))

	for _, device := range sorted {
		rows = append(rows, deviceRow(widgetTheme.Glyphs, device, width))
	}

	return table.New(widgetTheme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage("The site has no devices."),
	).Render(width)
}

// appendIf appends columns when a condition holds.
func appendIf(columns []table.Column, condition bool, extra ...table.Column) []table.Column {
	if !condition {
		return columns
	}

	return append(columns, extra...)
}

// deviceRow renders one device with the columns the width allows.
func deviceRow(glyphs theme.Glyphs, device api.Device, width int) []table.Cell {
	tone := deviceTone(device.State)
	online := device.State == api.DeviceOnline

	nameTone := theme.ToneText
	if !online {
		nameTone = tone
	}

	cells := []table.Cell{table.Toned(marked(glyphs, tone, device.Name), nameTone)}

	if width >= devicesModelWidth {
		cells = append(cells, table.Toned(device.Model, theme.ToneMuted))
	}

	if width >= devicesAddressWidth {
		cells = append(cells, table.Toned(device.IP, theme.ToneMuted))
	}

	if width >= devicesUptimeWidth {
		uptime := table.Text(format.Duration(device.Uptime))
		if !online {
			uptime = table.Toned(deviceStateWord(device.State), tone)
		}

		cells = append(cells, uptime)
	}

	clientCount := table.Text(strconv.Itoa(device.Clients))
	if !online {
		clientCount = table.Toned(format.Placeholder, theme.ToneSubtle)
	}

	cells = append(cells, clientCount)

	if width >= devicesMetersWidth {
		cells = append(cells, meter(glyphs, device.CPUPercent, online), meter(glyphs, device.MemoryPercent, online))
	}

	return cells
}

// meter renders a load percentage as a short bar and its value, toned by
// how high the load is.
func meter(glyphs theme.Glyphs, percent float64, online bool) table.Cell {
	if !online {
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	}

	filled := plot.Cells(plot.Ratio(percent, 0, 100), meterCells)
	bar := strings.Repeat(glyphs.BarFull, filled) + strings.Repeat(glyphs.BarEmpty, meterCells-filled)

	tone := theme.ToneSuccess

	switch {
	case percent >= loadDanger:
		tone = theme.ToneDanger
	case percent >= loadWarning:
		tone = theme.ToneWarning
	}

	return table.Toned(bar+" "+format.PadLeft(format.Percent(percent), 4), tone)
}
