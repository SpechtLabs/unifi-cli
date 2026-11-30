package clients_test

import (
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/clients"
)

func now() time.Time {
	return time.Date(2026, time.March, 14, 20, 30, 0, 0, time.UTC)
}

func household() []api.Client {
	return []api.Client{
		{
			ID: "c1", Name: "NAS", Hostname: "nas", MAC: "02:aa:00:00:00:01", IP: "192.168.30.10", Type: api.ClientWired,
			Vendor: "Synology", Network: "Servers", VLAN: 30, ConnectedAt: now().Add(-41 * 24 * time.Hour),
			UplinkDeviceName: "Core Switch", UplinkPortIdx: 26, Experience: 100, Online: true,
			TxBytes: 1_840_000_000_000, RxBytes: 912_000_000_000, TxRateBps: 38_400_000, RxRateBps: 4_200_000,
		},
		{
			ID: "c2", Name: "Living Room Apple TV 4K", Hostname: "appletv", MAC: "02:aa:00:00:00:02", IP: "192.168.20.42", Type: api.ClientWireless,
			Vendor: "Apple", Network: "IoT", VLAN: 20, ConnectedAt: now().Add(-3 * time.Hour),
			UplinkDeviceName: "AP Living Room", SSID: "Nordlicht IoT", Band: "5GHz", Channel: 44, SignalDBm: -54,
			Experience: 97, Online: true, TxBytes: 84_000_000_000, RxBytes: 1_200_000_000, TxRateBps: 24_600_000, RxRateBps: 310_000,
		},
		{
			ID: "c3", Name: "Weather Station", MAC: "02:aa:00:00:00:03", IP: "192.168.20.61", Type: api.ClientWireless,
			Vendor: "Espressif", Network: "IoT", VLAN: 20, ConnectedAt: now().Add(-9 * 24 * time.Hour),
			UplinkDeviceName: "AP Hallway Mesh", SSID: "Nordlicht IoT", Band: "2.4GHz", Channel: 11, SignalDBm: -78,
			Experience: 46, Online: true, TxBytes: 12_000_000, RxBytes: 48_000_000, TxRateBps: 2_000, RxRateBps: 6_000,
		},
		{
			ID: "c4", Name: "Pixel 9 Pro (WireGuard)", MAC: "02:aa:00:00:00:04", IP: "192.168.90.2", Type: api.ClientVPN,
			Network: "WireGuard", ConnectedAt: now().Add(-47 * time.Minute), Online: true,
			TxBytes: 310_000_000, RxBytes: 42_000_000, TxRateBps: 1_200_000, RxRateBps: 90_000,
		},
		{
			ID: "c5", Name: "Unknown ESP Device", MAC: "02:aa:00:00:00:05", Type: api.ClientWireless,
			Vendor: "Espressif", Network: "IoT", Band: "2.4GHz", Blocked: true,
		},
		{
			ID: "c6", Name: "Kindle", MAC: "02:aa:00:00:00:06", IP: "192.168.10.77", Type: api.ClientWireless,
			Vendor: "Amazon", Network: "Trusted", ConnectedAt: now().Add(-19 * time.Hour),
			UplinkDeviceName: "AP Office", SSID: "Nordlicht", Band: "5GHz", Channel: 149,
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
		{suffix: "", theme: tuitest.Theme(), width: 140},
		{suffix: "-80", theme: tuitest.Theme(), width: 80},
		{suffix: "-narrow", theme: tuitest.Theme(), width: 50},
		{suffix: "-ascii", theme: tuitest.ASCIITheme(), width: 140},
	}
}

func TestList(t *testing.T) {
	t.Parallel()

	for _, variant := range variants() {
		tuitest.Golden(t, "list"+variant.suffix, clients.List(variant.theme, household(), variant.width, clients.Options{Now: now()}))
	}

	tuitest.Golden(t, "list-100", clients.List(tuitest.Theme(), household(), 100, clients.Options{Now: now()}))
	tuitest.Golden(t, "list-wide", clients.List(tuitest.Theme(), household(), 100, clients.Options{Now: now(), Wide: true}))
	tuitest.Golden(t, "list-empty", clients.List(tuitest.Theme(), nil, 80, clients.Options{Now: now()}))
}

func TestDescribe(t *testing.T) {
	t.Parallel()

	all := household()

	for _, variant := range variants() {
		tuitest.Golden(t, "describe-wired"+variant.suffix,
			clients.Describe(variant.theme, all[0], variant.width, clients.Options{Now: now(), UplinkPortName: "NAS"}))
		tuitest.Golden(t, "describe-wireless"+variant.suffix,
			clients.Describe(variant.theme, all[1], variant.width, clients.Options{Now: now()}))
	}

	tuitest.Golden(t, "describe-unnamed-port", clients.Describe(tuitest.Theme(), all[0], 80, clients.Options{Now: now(), UplinkPortName: "Port 26"}))
	tuitest.Golden(t, "describe-vpn", clients.Describe(tuitest.Theme(), all[3], 80, clients.Options{Now: now()}))
	tuitest.Golden(t, "describe-blocked", clients.Describe(tuitest.Theme(), all[4], 80, clients.Options{Now: now()}))
	tuitest.Golden(t, "describe-offline", clients.Describe(tuitest.Theme(), all[5], 80, clients.Options{Now: now()}))
}

func TestConnectionLabel(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		client api.Client
		want   string
	}{
		{name: "wired", client: api.Client{Type: api.ClientWired}, want: "wired"},
		{name: "wireless with a band", client: api.Client{Type: api.ClientWireless, Band: "5GHz"}, want: "WiFi 5 GHz"},
		{name: "wireless with a fractional band", client: api.Client{Type: api.ClientWireless, Band: "2.4GHz"}, want: "WiFi 2.4 GHz"},
		{name: "wireless with a spaced band", client: api.Client{Type: api.ClientWireless, Band: "6 GHz"}, want: "WiFi 6 GHz"},
		{name: "wireless without a band", client: api.Client{Type: api.ClientWireless}, want: "WiFi"},
		{name: "vpn", client: api.Client{Type: api.ClientVPN}, want: "VPN"},
		{name: "blocked wins", client: api.Client{Type: api.ClientWireless, Band: "5GHz", Blocked: true}, want: "blocked"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got, _ := clients.ConnectionLabel(tc.client); got != tc.want {
				t.Errorf("ConnectionLabel() = %q, want %q", got, tc.want)
			}
		})
	}
}
