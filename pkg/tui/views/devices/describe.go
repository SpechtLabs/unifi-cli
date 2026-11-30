package devices

import (
	"slices"
	"strconv"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/gauge"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	portsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/ports"
)

// The geometry of the detail view, in cells.
const (
	// defaultWidth is the width the view is laid out at when the output is
	// not a terminal.
	defaultWidth = 100

	// maxWidth caps the view on very wide terminals, where two columns of
	// facts would drift too far apart to read as one block.
	maxWidth = 120

	// twoColumnWidth is the narrowest width at which the identity and the
	// system facts sit side by side.
	twoColumnWidth = 84

	// columnGap separates the two columns of facts.
	columnGap = 4

	// gaugeWidth is the widest the load gauges get.
	gaugeWidth = 48

	// meterCells is the length of the utilization bars in the radio table.
	meterCells = 10
)

// Describe renders everything known about one device.
func Describe(describeTheme theme.Theme, device api.Device, width int, _ Options) string {
	switch {
	case width <= 0:
		width = defaultWidth
	case width > maxWidth:
		width = maxWidth
	}

	return layout.Rows(1,
		title(describeTheme, device, width),
		facts(describeTheme, device, width),
		load(describeTheme, device, width),
		portsSection(describeTheme, device, width),
		radiosSection(describeTheme, device, width),
	)
}

// title renders the device's name with its state and, when a firmware
// update waits, a note of it.
func title(describeTheme theme.Theme, device api.Device, width int) string {
	state, stateTone := StateLabel(device.State)

	note := status.Text(describeTheme, state, stateTone)
	if device.Upgradable {
		note += describeTheme.Style(theme.ToneMuted).Render(" "+describeTheme.Glyphs.Separator+" ") +
			describeTheme.Style(theme.ToneWarning).Render("update available")
	}

	return layout.Flow(width, 2, describeTheme.Title().Render(DisplayName(device)), note)
}

// facts renders the identity and system sections, side by side when the
// width allows.
func facts(describeTheme theme.Theme, device api.Device, width int) string {
	identity := keyvalue.Section{Title: "Identity", Pairs: []keyvalue.Pair{
		keyvalue.Item("Model", device.Model),
		keyvalue.Item("Type", TypeName(device.Type)),
		keyvalue.Item("MAC", device.MAC),
		keyvalue.Item("IP", device.IP),
		uplinkPair(describeTheme, device),
	}}

	system := keyvalue.Section{Title: "System", Pairs: []keyvalue.Pair{
		firmwarePair(describeTheme, device),
		keyvalue.Item("Uptime", uptime(device)),
		keyvalue.Item("Clients", clients(device)),
		keyvalue.Item("Throughput", throughput(describeTheme.Glyphs, device)),
		keyvalue.Item("Traffic", traffic(describeTheme.Glyphs, device)),
	}}

	if width < twoColumnWidth {
		return keyvalue.New(describeTheme, keyvalue.WithSections(identity, system)).Render(width)
	}

	widths := layout.Split(width, columnGap, []int{1, 1})

	return trimmed(layout.Columns(width, columnGap, []int{1, 1},
		keyvalue.New(describeTheme, keyvalue.WithSections(identity)).Render(widths[0]),
		keyvalue.New(describeTheme, keyvalue.WithSections(system)).Render(widths[1]),
	))
}

// uplinkPair describes the device's connection toward the gateway.
func uplinkPair(describeTheme theme.Theme, device api.Device) keyvalue.Pair {
	label := UplinkLabel(describeTheme.Glyphs, device)
	if device.Uplink == nil || label == format.Placeholder {
		return keyvalue.Item("Uplink", "")
	}

	switch {
	case device.Uplink.Wireless:
		label += " mesh"
	case device.Uplink.SpeedMbps > 0:
		label += ", " + format.Speed(device.Uplink.SpeedMbps)
	}

	return keyvalue.Item("Uplink", label)
}

// firmwarePair renders the installed firmware and the update that waits.
func firmwarePair(describeTheme theme.Theme, device api.Device) keyvalue.Pair {
	if !device.Upgradable {
		return keyvalue.Item("Firmware", device.Version)
	}

	target := device.UpgradeVersion
	if target == "" {
		target = "update available"
	}

	return keyvalue.Toned("Firmware", device.Version+" "+describeTheme.Glyphs.ArrowRight+" "+target, theme.ToneWarning)
}

// uptime renders how long the device has been running.
func uptime(device api.Device) string {
	if device.State != api.DeviceOnline || device.Uptime <= 0 {
		return ""
	}

	return format.Duration(device.Uptime)
}

// clients renders the client count of a device that is online.
func clients(device api.Device) string {
	if device.State != api.DeviceOnline {
		return ""
	}

	return strconv.Itoa(device.Clients)
}

// throughput renders the current rates of a device that is online,
// download first.
func throughput(glyphs theme.Glyphs, device api.Device) string {
	if device.State != api.DeviceOnline {
		return ""
	}

	return glyphs.ArrowDown + " " + format.Rate(device.TxRateBps) + "  " + glyphs.ArrowUp + " " + format.Rate(device.RxRateBps)
}

// traffic renders the transferred totals, download first.
func traffic(glyphs theme.Glyphs, device api.Device) string {
	if device.TxBytes == 0 && device.RxBytes == 0 {
		return ""
	}

	return glyphs.ArrowDown + " " + format.Bytes(device.TxBytes) + "  " + glyphs.ArrowUp + " " + format.Bytes(device.RxBytes)
}

// load renders the CPU and memory gauges of a device that reports them.
func load(describeTheme theme.Theme, device api.Device, width int) string {
	if device.State != api.DeviceOnline {
		return ""
	}

	const labelWidth = len("Memory")

	gauges := []string{describeTheme.Heading().Render("Load")}

	for _, entry := range []struct {
		label   string
		percent float64
	}{
		{label: "CPU", percent: device.CPUPercent},
		{label: "Memory", percent: device.MemoryPercent},
	} {
		gauges = append(gauges, gauge.New(describeTheme,
			gauge.WithLabel(entry.label),
			gauge.WithLabelWidth(labelWidth),
			gauge.WithPercent(entry.percent),
		).Render(min(width, gaugeWidth)))
	}

	return strings.Join(gauges, "\n")
}

// portsSection renders the faceplate and the PoE summary of a device with
// ports.
func portsSection(describeTheme theme.Theme, device api.Device, width int) string {
	if len(device.Ports) == 0 {
		return ""
	}

	summary := portsview.Summarize(device)

	pairs := []keyvalue.Pair{
		keyvalue.Item("Ports", strconv.Itoa(summary.Up)+" of "+strconv.Itoa(summary.Total)+" up"+disabledNote(summary)),
	}

	if summary.PoECapable {
		pairs = append(pairs, keyvalue.Toned("PoE", poeLine(summary), poeTone(summary)))
	}

	if summary.Busiest.Idx > 0 && summary.PoEPorts > 1 {
		pairs = append(pairs, keyvalue.Item("Top draw",
			portsview.Watts(summary.Busiest.PoEWatts)+" on port "+strconv.Itoa(summary.Busiest.Idx)+" "+summary.Busiest.Name))
	}

	return layout.Rows(1,
		portsview.Faceplate(describeTheme, "Ports", device, width),
		keyvalue.New(describeTheme, keyvalue.WithPairs(pairs...)).Render(width),
	)
}

// disabledNote mentions administratively disabled ports.
func disabledNote(summary portsview.Summary) string {
	if summary.Disabled == 0 {
		return ""
	}

	return ", " + strconv.Itoa(summary.Disabled) + " disabled"
}

// poeLine describes the power a device delivers.
func poeLine(summary portsview.Summary) string {
	if summary.PoEPorts == 0 {
		return "not delivering power"
	}

	noun := "ports"
	if summary.PoEPorts == 1 {
		noun = "port"
	}

	return portsview.Watts(summary.PoEWatts) + " in use across " + strconv.Itoa(summary.PoEPorts) + " " + noun
}

// poeTone quiets the PoE line of a device that delivers nothing.
func poeTone(summary portsview.Summary) theme.Tone {
	if summary.PoEPorts == 0 {
		return theme.ToneMuted
	}

	return theme.ToneText
}

// radioDropOrder lists the indexes of the radio table's columns in the
// order they are left out on a narrow terminal: interference, transmit
// power, channel width. Later indexes come first so that dropping one does
// not shift the ones still to drop.
func radioDropOrder() []int {
	return []int{6, 3, 2}
}

// radiosSection renders the radio table of an access point.
func radiosSection(describeTheme theme.Theme, device api.Device, width int) string {
	if len(device.Radios) == 0 {
		return ""
	}

	online := device.State == api.DeviceOnline
	headers := []table.Column{
		{Header: "Band"},
		{Header: "Channel", Align: table.Right},
		{Header: "Width", Align: table.Right},
		{Header: "TX power", Align: table.Right},
		{Header: "Clients", Align: table.Right},
		{Header: "Utilization"},
		{Header: "Interference", Align: table.Right},
		{Header: "Satisfaction", Align: table.Right},
	}
	rows := make([][]table.Cell, 0, len(device.Radios))

	for _, radio := range device.Radios {
		rows = append(rows, radioRow(describeTheme, radio, online))
	}

	rendered := table.New(describeTheme, table.WithColumns(headers...), table.WithRows(rows...)).Render(width)

	for _, index := range radioDropOrder() {
		if format.BlockWidth(rendered) <= width {
			break
		}

		headers = slices.Delete(headers, index, index+1)
		for row := range rows {
			rows[row] = slices.Delete(rows[row], index, index+1)
		}

		rendered = table.New(describeTheme, table.WithColumns(headers...), table.WithRows(rows...)).Render(width)
	}

	return layout.Rows(0, describeTheme.Heading().Render("Radios"), rendered)
}

// radioRow renders one radio. An offline access point reports its radio
// configuration but no live figures.
func radioRow(describeTheme theme.Theme, radio api.Radio, online bool) []table.Cell {
	cells := []table.Cell{
		table.Text(bandLabel(radio.Band)),
		table.Text(positive(radio.Channel, "")),
		table.Text(positive(radio.ChannelWidthMHz, " MHz")),
		table.Text(positive(radio.TxPowerDBm, " dBm")),
	}

	if !online {
		quiet := table.Toned(format.Placeholder, theme.ToneSubtle)

		return append(cells, quiet, quiet, quiet, quiet)
	}

	return append(cells,
		table.Text(strconv.Itoa(radio.Clients)),
		table.Toned(meter(describeTheme.Glyphs, radio.UtilizationPercent), LoadTone(radio.UtilizationPercent)),
		table.Toned(format.Percent(radio.InterferencePercent), LoadTone(radio.InterferencePercent)),
		satisfaction(radio),
	)
}

// bandLabel spaces a band the way it is written, "5GHz" as "5 GHz".
func bandLabel(band string) string {
	if number, found := strings.CutSuffix(band, "GHz"); found && !strings.HasSuffix(number, " ") {
		return number + " GHz"
	}

	return orPlaceholder(band)
}

// positive renders a positive number with a unit, or the placeholder.
func positive(value int, unit string) string {
	if value <= 0 {
		return format.Placeholder
	}

	return strconv.Itoa(value) + unit
}

// meter renders a percentage as a short bar followed by its value.
func meter(glyphs theme.Glyphs, percent float64) string {
	filled := int(percent/100*meterCells + 0.5)

	switch {
	case filled > meterCells:
		filled = meterCells
	case filled < 0:
		filled = 0
	case filled == 0 && percent > 0:
		filled = 1
	}

	return strings.Repeat(glyphs.BarFull, filled) + strings.Repeat(glyphs.BarEmpty, meterCells-filled) +
		" " + format.PadLeft(format.Percent(percent), len("100%"))
}

// satisfaction renders a radio's client experience score.
func satisfaction(radio api.Radio) table.Cell {
	switch {
	case radio.Satisfaction <= 0:
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	case radio.Satisfaction >= 80:
		return table.Toned(strconv.Itoa(radio.Satisfaction)+"%", theme.ToneSuccess)
	case radio.Satisfaction >= 50:
		return table.Toned(strconv.Itoa(radio.Satisfaction)+"%", theme.ToneWarning)
	}

	return table.Toned(strconv.Itoa(radio.Satisfaction)+"%", theme.ToneDanger)
}

// trimmed removes the padding at the end of every line of a block. Columns
// pad their last column to its full width, which nothing follows.
func trimmed(block string) string {
	lines := strings.Split(block, "\n")
	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " ")
	}

	return strings.Join(lines, "\n")
}
