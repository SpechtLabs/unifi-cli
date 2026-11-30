package devices_test

import (
	"strings"
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/devices"
)

const hour = time.Hour

// switchPorts returns the ports of a small PoE switch.
func switchPorts() []api.Port {
	ports := []api.Port{}

	for idx, speed := range []int{2500, 2500, 1000, 1000, 100, 1000, 0, 0} {
		ports = append(ports, api.Port{
			Idx: idx + 1, Name: "Port", Up: speed > 0, Enabled: true, Connector: "RJ45", SpeedMbps: speed,
			MaxSpeedMbps: 2500, PoECapable: true, PoEMode: api.PoEAuto,
		})
	}

	ports[1].Name, ports[1].PoEActive, ports[1].PoEWatts = "AP Office", true, 17.84
	ports[4].Name, ports[4].PoEActive, ports[4].PoEWatts = "Desk Phone", true, 3.42
	ports[7].Enabled = false

	return append(ports,
		api.Port{Idx: 9, Name: "Uplink Core", Up: true, Enabled: true, Connector: "RJ45", SpeedMbps: 2500, Uplink: true},
		api.Port{Idx: 10, Name: "Port 10", Enabled: true, Connector: "SFP+"},
	)
}

func fleet() []api.Device {
	return []api.Device{
		{
			Name: "Dream Machine Pro Max", Model: "UDM Pro Max", Type: api.DeviceGateway, MAC: "02:15:6d:00:01:01",
			IP: "192.168.1.1", State: api.DeviceOnline, Version: "4.1.13", Uptime: 41*24*hour + 5*hour,
			CPUPercent: 14.2, MemoryPercent: 91.8, Clients: 2, TxBytes: 4 << 40, RxBytes: 2 << 40,
		},
		{
			Name: "Office Switch", Model: "USW Flex 2.5G 8 PoE", Type: api.DeviceSwitch, MAC: "02:15:6d:00:01:03",
			IP: "192.168.99.3", State: api.DeviceOnline, Version: "2.1.6", Upgradable: true, UpgradeVersion: "2.1.8",
			Uptime: 19*24*hour + 7*hour, CPUPercent: 6.1, MemoryPercent: 44, Clients: 5,
			TxBytes: 474 << 30, RxBytes: 136 << 30, TxRateBps: 19_900_000, RxRateBps: 4_500_000,
			Uplink: &api.Uplink{DeviceName: "Core Switch", PortIdx: 18, SpeedMbps: 2500},
			Ports:  switchPorts(),
		},
		{
			Name: "AP Living Room", Model: "U7 Pro", Type: api.DeviceAccessPoint, MAC: "02:15:6d:00:01:11",
			IP: "192.168.99.11", State: api.DeviceOnline, Version: "8.0.62", Uptime: 23*24*hour + 2*hour,
			CPUPercent: 11.8, MemoryPercent: 73.3, Clients: 11, TxBytes: 279 << 30, RxBytes: 22 << 30,
			TxRateBps: 19_100_000, RxRateBps: 1_300_000,
			Uplink: &api.Uplink{DeviceName: "Core Switch", PortIdx: 17, SpeedMbps: 2500},
			Radios: []api.Radio{
				{Band: "2.4GHz", Channel: 6, ChannelWidthMHz: 20, TxPowerDBm: 17, Clients: 7, UtilizationPercent: 74, InterferencePercent: 21, Satisfaction: 68},
				{Band: "5GHz", Channel: 44, ChannelWidthMHz: 80, TxPowerDBm: 23, Clients: 3, UtilizationPercent: 18, InterferencePercent: 6, Satisfaction: 97},
				{Band: "6GHz", Channel: 37, ChannelWidthMHz: 160, TxPowerDBm: 24, Clients: 1, UtilizationPercent: 4, InterferencePercent: 1, Satisfaction: 99},
			},
		},
		{
			Name: "AP Hallway Mesh", Model: "U6 Mesh", Type: api.DeviceAccessPoint, MAC: "02:15:6d:00:01:13",
			IP: "192.168.99.13", State: api.DeviceOnline, Version: "6.6.77", Uptime: 6*24*hour + 11*hour,
			CPUPercent: 16.9, MemoryPercent: 52.6, Clients: 9,
			Uplink: &api.Uplink{DeviceName: "AP Living Room", Wireless: true, SpeedMbps: 866},
		},
		{
			Name: "AP Garden", Model: "U7 Outdoor", Type: api.DeviceAccessPoint, MAC: "02:15:6d:00:01:14",
			IP: "192.168.99.14", State: api.DeviceOffline, Version: "8.0.62",
			Uplink: &api.Uplink{DeviceName: "Garage Switch", PortIdx: 1},
			Radios: []api.Radio{
				{Band: "2.4GHz", Channel: 1, ChannelWidthMHz: 20, TxPowerDBm: 20},
				{Band: "5GHz", Channel: 100, ChannelWidthMHz: 80, TxPowerDBm: 26},
			},
		},
		{
			Model: "USW Flex Mini", Type: api.DeviceSwitch, MAC: "02:15:6d:00:01:20", IP: "192.168.1.47",
			State: api.DevicePendingAdoption, Version: "2.1.2",
		},
	}
}

func variants() []struct {
	suffix string
	theme  theme.Theme
	width  int
} {
	return []struct {
		suffix string
		theme  theme.Theme
		width  int
	}{
		{suffix: "", theme: tuitest.Theme(), width: 120},
		{suffix: "-narrow", theme: tuitest.Theme(), width: 60},
		{suffix: "-ascii", theme: tuitest.ASCIITheme(), width: 120},
	}
}

func TestList(t *testing.T) {
	t.Parallel()

	for _, variant := range variants() {
		tuitest.Golden(t, "list"+variant.suffix, devices.List(variant.theme, fleet(), variant.width, devices.Options{}))
	}

	tuitest.Golden(t, "list-wide", devices.List(tuitest.Theme(), fleet(), 0, devices.Options{Wide: true}))
	// The wide form keeps every column on a terminal too narrow for them.
	tuitest.Golden(t, "list-wide-narrow", devices.List(tuitest.Theme(), fleet(), 60, devices.Options{Wide: true}))
	tuitest.Golden(t, "list-empty", devices.List(tuitest.Theme(), nil, 80, devices.Options{}))
}

func TestDescribe(t *testing.T) {
	t.Parallel()

	all := fleet()

	for _, variant := range variants() {
		tuitest.Golden(t, "describe-switch"+variant.suffix, devices.Describe(variant.theme, all[1], variant.width, devices.Options{}))
		tuitest.Golden(t, "describe-ap"+variant.suffix, devices.Describe(variant.theme, all[2], variant.width, devices.Options{}))
	}

	tuitest.Golden(t, "describe-gateway", devices.Describe(tuitest.Theme(), all[0], 0, devices.Options{}))
	tuitest.Golden(t, "describe-mesh", devices.Describe(tuitest.Theme(), all[3], 100, devices.Options{}))
	tuitest.Golden(t, "describe-offline", devices.Describe(tuitest.Theme(), all[4], 100, devices.Options{}))
	tuitest.Golden(t, "describe-pending", devices.Describe(tuitest.Theme(), all[5], 100, devices.Options{}))
}

func TestUpgrades(t *testing.T) {
	t.Parallel()

	all := fleet()
	all[2].Upgradable = true

	tuitest.Golden(t, "upgrades", devices.Upgrades(tuitest.Theme(), all[1:3], 100))
	tuitest.Golden(t, "upgrades-ascii", devices.Upgrades(tuitest.ASCIITheme(), all[1:3], 100))
	tuitest.Golden(t, "upgrades-narrow", devices.Upgrades(tuitest.Theme(), all[1:3], 40))
}

func TestLabels(t *testing.T) {
	t.Parallel()

	glyphs := tuitest.ASCIITheme().Glyphs

	cases := []struct {
		name   string
		device api.Device
		want   string
	}{
		{name: "gateway has no uplink", device: api.Device{Name: "UDM"}, want: "-"},
		{name: "wired uplink names the port", device: api.Device{Uplink: &api.Uplink{DeviceName: "Core", PortIdx: 3}}, want: "Core #3"},
		{name: "unnamed upstream falls back to its mac", device: api.Device{Uplink: &api.Uplink{DeviceMAC: "aa:bb", PortIdx: 3}}, want: "aa:bb #3"},
		{name: "unknown port", device: api.Device{Uplink: &api.Uplink{DeviceName: "Core"}}, want: "Core"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := devices.UplinkLabel(glyphs, tc.device); got != tc.want {
				t.Errorf("UplinkLabel() = %q, want %q", got, tc.want)
			}
		})
	}

	if got := devices.DisplayName(api.Device{MAC: "aa:bb"}); got != "aa:bb" {
		t.Errorf("DisplayName() of a nameless, modelless device = %q, want its MAC", got)
	}
}

// TestASCIIThemeDrawsOnlyASCII guards the ASCII glyph set: the goldens
// rendered with it must not hold a single non-ASCII rune.
func TestASCIIThemeDrawsOnlyASCII(t *testing.T) {
	t.Parallel()

	componenttest.AssertASCIIGoldens(t)
}

// firstDrop returns the widest width at which the table leaves a column
// out, and its header line there.
func firstDrop(t *testing.T, built table.Table) (int, string) {
	t.Helper()

	full := len([]rune(firstLine(tuitest.Strip(built.Render(0)))))

	for width := full; width > 20; width-- {
		if built.Hidden(width) > 0 {
			return width, firstLine(tuitest.Strip(built.Render(width)))
		}
	}

	t.Fatalf("the table never leaves a column out")

	return 0, ""
}

func TestWideTableOnATerminalDropsTheMACFirst(t *testing.T) {
	t.Parallel()

	wide := devices.Table(tuitest.Theme(), fleet(), devices.Options{Wide: true})

	if hidden := wide.Hidden(0); hidden != 0 {
		t.Errorf("without a width %d columns are hidden, want none", hidden)
	}

	width, header := firstDrop(t, wide)
	if strings.Contains(header, "MAC") {
		t.Errorf("at %d columns the MAC column is still there: %s", width, header)
	}

	for _, kept := range []string{"CPU", "MEMORY", "TRAFFIC", "UPDATE", "UPLINK", "MODEL"} {
		if !strings.Contains(header, kept) {
			t.Errorf("at %d columns the wide table lost %s before it had to: %s", width, kept, header)
		}
	}

	if hidden := wide.Hidden(width); hidden != 1 {
		t.Errorf("Hidden(%d) = %d, want 1", width, hidden)
	}

	// Names stay whole while there is anything else to give up.
	if narrow := tuitest.Strip(wide.Render(100)); !strings.Contains(narrow, "Dream Machine Pro Max") {
		t.Errorf("at 100 columns a name was shortened:\n%s", narrow)
	}

	tuitest.Golden(t, "list-wide-100", wide.Render(100))
}

func TestLoadFollowsTheOnePercentRule(t *testing.T) {
	t.Parallel()

	all := fleet()
	all[0].CPUPercent, all[0].MemoryPercent = 6.1, 44
	all[1].CPUPercent, all[1].MemoryPercent = 9.96, 100
	all[2].CPUPercent, all[2].MemoryPercent = 14.2, 0.5

	rendered := tuitest.Strip(devices.List(tuitest.Theme(), all[:3], 0, devices.Options{Wide: true}))

	// One decimal below 10, none from 10 up, for CPU and memory alike.
	for _, want := range []string{" 6.1% ", " 44% ", " 10% ", " 100% ", " 14% ", " 0.5% "} {
		if !strings.Contains(rendered, want) {
			t.Errorf("the table lacks %q:\n%s", want, rendered)
		}
	}

	for _, reject := range []string{"44.0%", "100.0%", "14.2%", "9.96%"} {
		if strings.Contains(rendered, reject) {
			t.Errorf("the table holds %q:\n%s", reject, rendered)
		}
	}
}

func TestStateWords(t *testing.T) {
	t.Parallel()

	cases := []struct {
		state    api.DeviceState
		wantWord string
		wantTone theme.Tone
	}{
		{state: api.DeviceOnline, wantWord: "Online", wantTone: theme.ToneSuccess},
		{state: api.DeviceOffline, wantWord: "Offline", wantTone: theme.ToneDanger},
		{state: api.DevicePendingAdoption, wantWord: "Pending", wantTone: theme.ToneWarning},
		{state: api.DeviceUpdating, wantWord: "Updating", wantTone: theme.ToneInfo},
		{state: api.DeviceState("SOMETHING_NEW"), wantWord: "Unknown", wantTone: theme.ToneMuted},
	}

	for _, tc := range cases {
		if got := devices.StateWord(tc.state); got != tc.wantWord {
			t.Errorf("StateWord(%q) = %q, want %q", tc.state, got, tc.wantWord)
		}

		if got := devices.StateTone(tc.state); got != tc.wantTone {
			t.Errorf("StateTone(%q) = %q, want %q", tc.state, got, tc.wantTone)
		}
	}
}

func TestUpgradeResults(t *testing.T) {
	t.Parallel()

	all := fleet()
	all[2].Upgradable, all[2].UpgradeVersion = true, "8.0.71"

	outcomes := []devices.UpgradeOutcome{
		{Device: all[2], Result: "started", Tone: theme.ToneSuccess},
		{Device: all[1], Result: "failed", Tone: theme.ToneDanger, Detail: "The controller answered 503 Service Unavailable."},
		{Device: all[0], Result: "up to date", Tone: theme.ToneMuted},
	}

	tuitest.Golden(t, "upgrade-results", devices.UpgradeResults(tuitest.Theme(), outcomes, 120))
	tuitest.Golden(t, "upgrade-results-narrow", devices.UpgradeResults(tuitest.Theme(), outcomes, 60))
	tuitest.Golden(t, "upgrade-results-ascii", devices.UpgradeResults(tuitest.ASCIITheme(), outcomes[:1], 120))
}

// firstLine returns the first line of a rendering: the header of a table.
func firstLine(rendered string) string {
	line, _, _ := strings.Cut(rendered, "\n")

	return line
}
