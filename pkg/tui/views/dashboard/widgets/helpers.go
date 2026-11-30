package widgets

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// optionLimit is the option the top-N widgets read their length from.
const optionLimit = "limit"

// The words shared by several widgets.
const (
	wordVPN     = "VPN"
	wordUnknown = "unknown"
)

// megabit is the number of bits per second in one Mbps.
const megabit = 1_000_000

// The experience scores from which a client or radio counts as excellent,
// good and fair.
const (
	experienceExcellent = 90
	experienceGood      = 70
	experienceFair      = 50
)

// partNames names the parts of a snapshot in failure messages.
var partNames = map[dashboard.Part]string{ //nolint:gochecknoglobals // immutable lookup table
	dashboard.PartInfo:    "The controller information",
	dashboard.PartStats:   "The site statistics",
	dashboard.PartDevices: "The devices",
	dashboard.PartClients: "The clients",
	dashboard.PartEvents:  "The events",
	dashboard.PartISP:     "The ISP metrics",
}

// failure returns the body a widget shows instead of its content when one
// of the parts it draws from could not be fetched, or "" when all are there.
func failure(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width int, parts ...dashboard.Part) string {
	for _, part := range parts {
		reason := snapshot.Failed(part)
		if reason == "" {
			continue
		}

		return notice.Warning(widgetTheme, partNames[part]+" could not be loaded.", reason).Render(width)
	}

	return ""
}

// hint renders a muted message wrapped to the width, for empty states.
func hint(widgetTheme theme.Theme, width int, message string) string {
	muted := widgetTheme.Style(theme.ToneMuted)
	lines := format.Wrap(message, width)

	for index, line := range lines {
		lines[index] = muted.Render(line)
	}

	return strings.Join(lines, "\n")
}

// values extracts the values of a series.
func values(points []api.Point) []float64 {
	extracted := make([]float64, 0, len(points))
	for _, point := range points {
		extracted = append(extracted, point.Value)
	}

	return extracted
}

// mean returns the average of a series, zero when it is empty.
func mean(series []float64) float64 {
	if len(series) == 0 {
		return 0
	}

	sum := 0.0
	for _, value := range series {
		sum += value
	}

	return sum / float64(len(series))
}

// peak returns the largest value of a series, zero when it is empty.
func peak(series []float64) float64 {
	if len(series) == 0 {
		return 0
	}

	return slices.Max(series)
}

// rate formats a rate given in bits per second.
func rate(bitsPerSecond float64) string {
	return format.Rate(int64(bitsPerSecond))
}

// downUp formats a download and an upload rate behind their arrows, as in
// "↓ 170 Mbps  ↑ 28.2 Mbps".
func downUp(glyphs theme.Glyphs, down, up float64) string {
	return glyphs.ArrowDown + " " + rate(down) + "  " + glyphs.ArrowUp + " " + rate(up)
}

// milliseconds formats a latency, as in "4 ms" or "4.4 ms".
func milliseconds(value float64) string {
	if value >= 10 {
		return fmt.Sprintf("%.0f ms", value)
	}

	return strings.TrimSuffix(fmt.Sprintf("%.1f", value), ".0") + " ms"
}

// latencyTone grades a latency.
func latencyTone(latencyMs float64) theme.Tone {
	switch {
	case latencyMs <= 0:
		return theme.ToneMuted
	case latencyMs < 50:
		return theme.ToneSuccess
	case latencyMs < 150:
		return theme.ToneWarning
	default:
		return theme.ToneDanger
	}
}

// experienceTone grades an experience score from 0 to 100.
func experienceTone(score float64) theme.Tone {
	switch {
	case score <= 0:
		return theme.ToneMuted
	case score >= experienceExcellent:
		return theme.ToneSuccess
	case score >= experienceGood:
		return theme.ToneInfo
	case score >= experienceFair:
		return theme.ToneWarning
	default:
		return theme.ToneDanger
	}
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

// deviceStateWord names a device state that is not plain "online".
func deviceStateWord(state api.DeviceState) string {
	switch state {
	case api.DeviceOnline:
		return "online"
	case api.DeviceOffline:
		return "offline"
	case api.DeviceUpdating:
		return "updating"
	case api.DeviceAdopting:
		return "adopting"
	case api.DevicePendingAdoption:
		return "pending"
	case api.DeviceUnknown:
		return wordUnknown
	}

	return wordUnknown
}

// typeRank orders device types: gateways, switches, access points, others.
func typeRank(deviceType api.DeviceType) int {
	switch deviceType {
	case api.DeviceGateway:
		return 0
	case api.DeviceSwitch:
		return 1
	case api.DeviceAccessPoint:
		return 2
	case api.DeviceOther:
		return 3
	}

	return 3
}

// sortedDevices returns the devices ordered by role and name.
func sortedDevices(devices []api.Device) []api.Device {
	sorted := slices.Clone(devices)

	slices.SortStableFunc(sorted, func(left, right api.Device) int {
		return cmp.Or(
			cmp.Compare(typeRank(left.Type), typeRank(right.Type)),
			strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)),
		)
	})

	return sorted
}

// accessPoints returns the access points among the devices.
func accessPoints(devices []api.Device) []api.Device {
	aps := make([]api.Device, 0, len(devices))

	for _, device := range devices {
		if device.Type == api.DeviceAccessPoint {
			aps = append(aps, device)
		}
	}

	return aps
}

// marked prefixes text with the mark of a tone, unstyled, for table cells
// that are toned as a whole.
func marked(glyphs theme.Glyphs, tone theme.Tone, text string) string {
	return status.Glyph(glyphs, tone) + " " + text
}

// plural formats a count with its noun, as in "1 switch" or "3 switches".
func plural(count int, singular, pluralForm string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, singular)
	}

	return fmt.Sprintf("%d %s", count, pluralForm)
}

// facts renders "label value" pairs on one line, labels muted, separated by
// two spaces. Pairs that do not fit the width are dropped from the end.
func facts(widgetTheme theme.Theme, width int, pairs ...[2]string) string {
	muted := widgetTheme.Style(theme.ToneMuted)
	text := widgetTheme.Style(theme.ToneText)

	line, used := "", 0

	for _, pair := range pairs {
		cells := format.Width(pair[0]) + 1 + format.Width(pair[1])
		if used > 0 {
			cells += 2
		}

		if width > 0 && used+cells > width {
			break
		}

		if used > 0 {
			line += "  "
		}

		line += muted.Render(pair[0]) + " " + text.Render(pair[1])
		used += cells
	}

	return line
}

// seriesStyle returns the style of the n-th chart series.
func seriesStyle(widgetTheme theme.Theme, series int) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(widgetTheme.SeriesColor(series))
}

// clampLimit bounds a top-N limit to what is available, at least one line.
func clampLimit(limit, available int) int {
	if limit <= 0 || limit > available {
		limit = available
	}

	return max(1, limit)
}

// liftDivisor sets how far below a series' lowest value a lifted graph's
// baseline sits: a quarter of the series' swing.
const liftDivisor = 4

// lift moves a series' baseline up to just below its lowest value, so a
// series that barely moves, such as a client count or a latency, still shows
// its shape. It returns the lifted series and the value its baseline stands
// for, which axis labels add back.
func lift(series []float64) (lifted []float64, floor float64) {
	if len(series) == 0 {
		return nil, 0
	}

	lowest, highest := slices.Min(series), slices.Max(series)
	floor = math.Max(0, math.Floor(lowest-math.Max(1, (highest-lowest)/liftDivisor)))

	lifted = make([]float64, 0, len(series))
	for _, value := range series {
		lifted = append(lifted, value-floor)
	}

	return lifted, floor
}
