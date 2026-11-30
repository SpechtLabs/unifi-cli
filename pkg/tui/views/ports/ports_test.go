package ports_test

import (
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/ports"
)

// copper returns a PoE-capable RJ45 port.
func copper(idx int, name string, speed int, watts float64) api.Port {
	port := api.Port{
		Idx: idx, Name: name, Up: speed > 0, Enabled: true, Connector: "RJ45",
		SpeedMbps: speed, MaxSpeedMbps: max(speed, 1000), FullDuplex: speed > 0,
		PoECapable: true, PoEMode: api.PoEAuto, PoEActive: watts > 0, PoEWatts: watts,
		Profile: "All", NativeNetwork: "Default",
	}

	if speed > 0 {
		port.ConnectedTo = name
		port.TxRateBps, port.RxRateBps = int64(idx)*1_200_000, int64(idx)*310_000
		port.TxBytes, port.RxBytes = int64(idx)*42<<30, int64(idx)*7<<30
	}

	return port
}

// coreSwitch is a 16-port PoE switch with two SFP+ cages.
func coreSwitch() api.Device {
	device := api.Device{
		ID: "d2", Name: "Core Switch", Model: "USW Pro Max 16 PoE", Type: api.DeviceSwitch,
		MAC: "02:15:6d:00:01:02", IP: "192.168.99.2", State: api.DeviceOnline,
		Uplink: &api.Uplink{DeviceName: "Dream Machine Pro Max", PortIdx: 11, SpeedMbps: 10000},
		Ports: []api.Port{
			copper(1, "Home Assistant", 1000, 0),
			copper(2, "Proxmox Node 1", 1000, 0),
			copper(3, "Printer", 100, 0),
			copper(4, "Port 4", 0, 0),
			copper(5, "Camera Front Door", 100, 4.12),
			copper(6, "Camera Driveway", 100, 5.31),
			copper(7, "Intercom", 100, 2.77),
			copper(8, "Port 8", 0, 0),
			copper(9, "AP Living Room", 2500, 14.22),
			copper(10, "Office Switch", 2500, 38.5),
			copper(11, "Gaming PC", 2500, 0),
			copper(12, "Port 12", 0, 0),
			copper(13, "Spare", 0, 0),
			copper(14, "Port 14", 0, 0),
			copper(15, "Port 15", 0, 0),
			copper(16, "Port 16", 0, 0),
			{
				Idx: 17, Name: "Uplink UDM", Up: true, Enabled: true, Connector: "SFP+", SpeedMbps: 10000,
				MaxSpeedMbps: 10000, FullDuplex: true, Profile: "Trunk", NativeNetwork: "Default", Uplink: true,
				TxRateBps: 28_200_000, RxRateBps: 170_000_000, TxBytes: 2 << 40, RxBytes: 4 << 40,
			},
			{
				Idx: 18, Name: "NAS", Up: true, Enabled: true, Connector: "SFP+", SpeedMbps: 10000,
				MaxSpeedMbps: 10000, FullDuplex: true, Profile: "All", NativeNetwork: "Servers", ConnectedTo: "NAS",
				TxRateBps: 38_400_000, RxRateBps: 4_200_000, TxBytes: 1700 << 30, RxBytes: 849 << 30,
			},
		},
	}

	device.Ports[4].Profile, device.Ports[4].NativeNetwork = "IoT", "IoT"
	device.Ports[5].Profile, device.Ports[5].NativeNetwork = "IoT", "IoT"
	device.Ports[8].Profile, device.Ports[9].Profile = "Trunk", "Trunk"
	device.Ports[12].Enabled, device.Ports[12].Profile = false, "Disabled"
	device.Ports[13].PoEMode = api.PoEOff

	return device
}

// garageSwitch is a small desktop switch without PoE.
func garageSwitch() api.Device {
	uplinks := make([]api.Port, 0, 5)

	for idx, speed := range []int{1000, 100, 0, 0, 1000} {
		port := copper(idx+1, "Port "+string(rune('1'+idx)), speed, 0)
		port.PoECapable, port.PoEMode = false, ""
		uplinks = append(uplinks, port)
	}

	uplinks[4].Name, uplinks[4].Uplink = "Uplink Core", true

	return api.Device{ID: "d3", Name: "Garage Switch", Model: "USW Flex Mini", Type: api.DeviceSwitch, State: api.DeviceOnline, Ports: uplinks}
}

func themes() []struct {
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

	device := coreSwitch()

	for _, variant := range themes() {
		tuitest.Golden(t, "list"+variant.suffix, ports.List(variant.theme, device, device.Ports, variant.width, ports.Options{}))
	}

	tuitest.Golden(t, "list-wide", ports.List(tuitest.Theme(), device, device.Ports, 160, ports.Options{Wide: true}))
	// The wide form keeps every column on a terminal too narrow for them.
	tuitest.Golden(t, "list-wide-narrow", ports.List(tuitest.Theme(), device, device.Ports, 60, ports.Options{Wide: true}))
	tuitest.Golden(t, "list-unbounded", ports.List(tuitest.Theme(), device, device.Ports[4:7], 0, ports.Options{Filtered: true}))
	tuitest.Golden(t, "list-tiny", ports.List(tuitest.Theme(), device, device.Ports, 40, ports.Options{}))
	tuitest.Golden(t, "list-no-match", ports.List(tuitest.Theme(), device, nil, 100, ports.Options{Filtered: true}))
}

func TestOverview(t *testing.T) {
	t.Parallel()

	devices := []api.Device{coreSwitch(), garageSwitch(), {Name: "AP Office", Type: api.DeviceAccessPoint}}

	for _, variant := range themes() {
		tuitest.Golden(t, "overview"+variant.suffix, ports.Overview(variant.theme, devices, variant.width, ports.Options{}))
	}

	tuitest.Golden(t, "overview-empty", ports.Overview(tuitest.Theme(), devices[2:], 80, ports.Options{}))
}

func TestDescribe(t *testing.T) {
	t.Parallel()

	device := coreSwitch()

	for _, variant := range themes() {
		tuitest.Golden(t, "describe"+variant.suffix, ports.Describe(variant.theme, device, device.Ports[9], variant.width, ports.Options{}))
	}

	tuitest.Golden(t, "describe-uplink", ports.Describe(tuitest.Theme(), device, device.Ports[16], 80, ports.Options{}))
	tuitest.Golden(t, "describe-uplink-ascii", ports.Describe(tuitest.ASCIITheme(), device, device.Ports[16], 80, ports.Options{}))
	tuitest.Golden(t, "describe-sfp", ports.Describe(tuitest.Theme(), device, device.Ports[17], 80, ports.Options{}))
	tuitest.Golden(t, "describe-disabled", ports.Describe(tuitest.Theme(), device, device.Ports[12], 80, ports.Options{}))
}

func TestSummarize(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		device api.Device
		want   string
	}{
		{name: "poe switch", device: coreSwitch(), want: "11/18 up · PoE 64.9 W"},
		{name: "switch without poe", device: garageSwitch(), want: "3/5 up"},
		{name: "no ports", device: api.Device{}, want: "0/0 up"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := ports.Summarize(tc.device).Line(tuitest.Theme().Glyphs); got != tc.want {
				t.Errorf("Summarize().Line() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPoELabel(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		port api.Port
		want string
	}{
		{name: "not capable", port: api.Port{}, want: "-"},
		{name: "delivering", port: api.Port{PoECapable: true, PoEMode: api.PoEAuto, PoEActive: true, PoEWatts: 14.22}, want: "auto 14.2 W"},
		{name: "idle", port: api.Port{PoECapable: true, PoEMode: api.PoEAuto}, want: "auto"},
		{name: "off", port: api.Port{PoECapable: true, PoEMode: api.PoEOff}, want: "off"},
		{name: "passive", port: api.Port{PoECapable: true, PoEMode: api.PoE24V, PoEActive: true, PoEWatts: 6}, want: "24v 6.0 W"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := ports.PoELabel(tc.port); got != tc.want {
				t.Errorf("PoELabel() = %q, want %q", got, tc.want)
			}
		})
	}
}
