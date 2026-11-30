package themes

import (
	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/barchart"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	devicesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/devices"
)

// sampleDevice is one row of the showcase's table.
type sampleDevice struct {
	name    string
	model   string
	state   api.DeviceState
	clients string
	uptime  string
}

// sampleDevices returns the devices the showcase lists: one per state, so
// every status tone appears.
func sampleDevices() []sampleDevice {
	return []sampleDevice{
		{name: "Gateway", model: "UDM Pro Max", state: api.DeviceOnline, clients: "42", uptime: "31d 4h"},
		{name: "Core Switch", model: "USW Pro 24 PoE", state: api.DeviceOnline, clients: "18", uptime: "31d 4h"},
		{name: "AP Living Room", model: "U7 Pro", state: api.DeviceUpdating, clients: "9", uptime: "2m"},
		{name: "AP Garage", model: "U6 Mesh", state: api.DeviceOffline, clients: "0", uptime: ""},
	}
}

// sampleRows turns the sample devices into table rows, with or without the
// model column.
func sampleRows(withModel bool) [][]table.Cell {
	devices := sampleDevices()
	rows := make([][]table.Cell, 0, len(devices))

	for _, device := range devices {
		uptime, uptimeTone := device.uptime, theme.ToneMuted
		if uptime == "" {
			uptime, uptimeTone = "-", theme.ToneSubtle
		}

		cells := []table.Cell{table.Text(device.name)}
		if withModel {
			cells = append(cells, table.Toned(device.model, theme.ToneMuted))
		}

		rows = append(rows, append(cells,
			table.Toned(devicesview.StateWord(device.state), devicesview.StateTone(device.state)),
			table.Text(device.clients),
			table.Toned(uptime, uptimeTone),
		))
	}

	return rows
}

// sampleDays is how often the daily pattern repeats, so the plot is filled
// at every width.
const sampleDays = 3

// repeat tiles a daily pattern over the sample days.
func repeat(day []float64) []float64 {
	values := make([]float64, 0, sampleDays*len(day))
	for range sampleDays {
		values = append(values, day...)
	}

	return values
}

// sampleTraffic returns download throughput shaped like a household's:
// quiet at night, a peak in the evening.
func sampleTraffic() []float64 {
	return repeat([]float64{
		4, 3, 2, 2, 1, 1, 2, 5, 9, 12, 14, 13, 11, 12, 15, 18, 17, 21, 26, 34, 41, 38, 29, 22,
		16, 11, 8, 6, 5, 4, 6, 9, 13, 17, 19, 24, 31, 37, 44, 48, 43, 35, 27, 19, 14, 10, 7, 5,
	})
}

// sampleUpload returns the matching upload throughput.
func sampleUpload() []float64 {
	return repeat([]float64{
		1, 1, 1, 0, 0, 0, 1, 2, 3, 3, 4, 6, 5, 4, 4, 5, 7, 6, 8, 9, 11, 10, 8, 6,
		4, 3, 2, 2, 1, 1, 2, 3, 4, 5, 8, 12, 9, 7, 9, 13, 12, 9, 7, 5, 4, 3, 2, 1,
	})
}

// sampleLatency returns a latency series with one spike.
func sampleLatency() []float64 {
	return []float64{11, 12, 11, 13, 12, 11, 12, 14, 13, 12, 28, 46, 19, 13, 12, 11, 12, 13, 12, 11, 12, 12, 13, 11}
}

// sampleUsage returns the showcase's top talkers, one per series color.
func sampleUsage() []barchart.Bar {
	return []barchart.Bar{
		{Label: "nas", Value: 48, Text: "48 GB"},
		{Label: "apple-tv", Value: 31, Text: "31 GB"},
		{Label: "macbook", Value: 22, Text: "22 GB"},
		{Label: "console", Value: 14, Text: "14 GB"},
		{Label: "doorbell", Value: 6, Text: "6 GB"},
	}
}
