package clients_test

import (
	"strings"
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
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

// TestASCIIThemeDrawsOnlyASCII guards the ASCII glyph set: the goldens
// rendered with it must not hold a single non-ASCII rune.
func TestASCIIThemeDrawsOnlyASCII(t *testing.T) {
	t.Parallel()

	componenttest.AssertASCIIGoldens(t)
}

func TestSortingByAHiddenColumnShowsIt(t *testing.T) {
	t.Parallel()

	cases := []struct {
		sortKey string
		want    string
		rejects []string
	}{
		{sortKey: "", want: "", rejects: []string{"SIGNAL", "USAGE", "CONNECTED"}},
		{sortKey: "name", want: "", rejects: []string{"SIGNAL", "USAGE", "CONNECTED"}},
		{sortKey: "signal", want: "SIGNAL", rejects: []string{"USAGE", "CONNECTED", "MAC"}},
		{sortKey: "usage", want: "USAGE", rejects: []string{"SIGNAL", "MAC"}},
		{sortKey: "Connected", want: "CONNECTED", rejects: []string{"SIGNAL"}},
	}

	for _, tc := range cases {
		t.Run("sorted by "+tc.sortKey, func(t *testing.T) {
			t.Parallel()

			table := clients.Table(tuitest.Theme(), household(), clients.Options{Now: now(), SortKey: tc.sortKey})
			header := firstLine(tuitest.Strip(table.Render(0)))

			if tc.want != "" && !strings.Contains(header, tc.want) {
				t.Errorf("the table sorted by %q lacks the column %s: %s", tc.sortKey, tc.want, header)
			}

			for _, reject := range tc.rejects {
				if strings.Contains(header, reject) {
					t.Errorf("the table sorted by %q has the column %s: %s", tc.sortKey, reject, header)
				}
			}

			// The column the order comes from is not the first to go on a
			// narrow terminal.
			narrow := firstLine(tuitest.Strip(table.Render(70)))
			if tc.want != "" && !strings.Contains(narrow, tc.want) {
				t.Errorf("at 70 columns the sort column %s is gone: %s", tc.want, narrow)
			}
		})
	}

	tuitest.Golden(t, "list-sorted-by-usage", clients.List(tuitest.Theme(), household(), 100, clients.Options{Now: now(), SortKey: "usage"}))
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

func TestWideTableOnATerminalDropsIdentifiersFirst(t *testing.T) {
	t.Parallel()

	wide := clients.Table(tuitest.Theme(), household(), clients.Options{Now: now(), Wide: true})

	if hidden := wide.Hidden(0); hidden != 0 {
		t.Errorf("without a width %d columns are hidden, want none", hidden)
	}

	width, header := firstDrop(t, wide)
	if strings.Contains(header, "MAC") {
		t.Errorf("at %d columns the MAC column is still there: %s", width, header)
	}

	for _, kept := range []string{"VENDOR", "SIGNAL", "USAGE", "CONNECTED", "UPLINK"} {
		if !strings.Contains(header, kept) {
			t.Errorf("at %d columns the wide table lost %s before it had to: %s", width, kept, header)
		}
	}

	if hidden := wide.Hidden(width); hidden != 1 {
		t.Errorf("Hidden(%d) = %d, want 1", width, hidden)
	}

	// Names stay whole while there is anything else to give up.
	if narrow := tuitest.Strip(wide.Render(100)); !strings.Contains(narrow, "Living Room Apple TV 4K") {
		t.Errorf("at 100 columns a name was shortened:\n%s", narrow)
	}

	tuitest.Golden(t, "list-wide-100", wide.Render(100))
}

func TestFooter(t *testing.T) {
	t.Parallel()

	all := household()

	cases := []struct {
		name    string
		clients []api.Client
		want    string
	}{
		{name: "empty", clients: nil, want: ""},
		{name: "one", clients: all[:1], want: "1 client"},
		{name: "connected only", clients: all[:4], want: "4 clients"},
		{name: "with a blocked and an offline client", clients: all, want: "6 clients · 1 offline · 1 blocked"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tuitest.Strip(clients.Footer(tuitest.Theme(), tc.clients)); got != tc.want {
				t.Errorf("Footer() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAClientWithoutAMACShowsThePlaceholder(t *testing.T) {
	t.Parallel()

	vpn := household()[3]
	vpn.MAC = ""

	rendered := tuitest.Strip(clients.List(tuitest.Theme(), []api.Client{vpn}, 0, clients.Options{Now: now(), Wide: true}))
	header, row, _ := strings.Cut(rendered, "\n")
	if cell := strings.TrimSpace(row[strings.Index(header, "MAC"):strings.Index(header, "VENDOR")]); cell != "-" {
		t.Errorf("the MAC cell of a VPN client is %q, want the placeholder", cell)
	}
}

// firstLine returns the first line of a rendering: the header of a table.
func firstLine(rendered string) string {
	line, _, _ := strings.Cut(rendered, "\n")

	return line
}
