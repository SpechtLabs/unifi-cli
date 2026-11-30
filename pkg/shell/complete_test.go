package shell_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"

	unifimocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/shell"
	"github.com/spechtlabs/unifi-cli/pkg/shell/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/shell/plain"
)

// texts returns the texts of candidates.
func texts(candidates []shell.Candidate) []string {
	names := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		names = append(names, candidate.Text)
	}

	return names
}

func TestComplete(t *testing.T) {
	cases := []struct {
		name  string
		setup []string
		line  string
		// cursor is the byte offset of the cursor; -1 means the end.
		cursor int
		want   []string
		from   int
	}{
		{name: "empty line lists the commands", line: "", cursor: -1, want: []string{"show", "configure", "site", "reload", "locate", "upgrade", "block", "unblock", "kick", "exit", "end", "quit", "logout", "help", "clear"}, from: 0},
		{name: "first keyword", line: "sh", cursor: -1, want: []string{"show"}, from: 0},
		{name: "several keywords", line: "s", cursor: -1, want: []string{"show", "site"}, from: 0},
		{name: "upper case prefix", line: "SH", cursor: -1, want: []string{"show"}, from: 0},
		{name: "second keyword", line: "show ver", cursor: -1, want: []string{"version"}, from: 5},
		{name: "second keyword after an abbreviation", line: "sh i", cursor: -1, want: []string{"interfaces"}, from: 3},
		{name: "after a blank lists what follows", line: "show firewall ", cursor: -1, want: []string{"zones", "policies"}, from: 14},
		{name: "cursor in the middle of the line", line: "show ver sion", cursor: 8, want: []string{"version"}, from: 5},
		{name: "cursor inside the first word", line: "show version", cursor: 2, want: []string{"show"}, from: 0},
		{name: "device names", line: "reload ", cursor: -1, want: []string{`"AP Living Room"`, `"Core Switch"`, `"Dream Machine Pro Max"`}, from: 7},
		{name: "device name by prefix", line: "reload co", cursor: -1, want: []string{`"Core Switch"`}, from: 7},
		{name: "device name in an open quote", line: `reload "Core`, cursor: -1, want: []string{`"Core Switch"`}, from: 7},
		{name: "device name spanning unquoted words", line: "reload Core Sw", cursor: -1, want: []string{`"Core Switch"`}, from: 7},
		{name: "keywords and names together", line: "show interfaces ", cursor: -1, want: []string{"status", `"AP Living Room"`, `"Core Switch"`, `"Dream Machine Pro Max"`}, from: 16},
		{name: "port names of the chosen device", line: `show interfaces "Core Switch" `, cursor: -1, want: []string{"status", `"AP Living Room"`, `"Camera Driveway"`, "NAS", `"Office Desk"`, `"Port 6"`, `"Port 7"`, "Spare", `"Uplink UDM"`}, from: 30},
		{name: "port names after an unquoted device", line: "show interfaces Core Switch N", cursor: -1, want: []string{"NAS"}, from: 28},
		{name: "port names after an abbreviated device", line: "show interfaces Core O", cursor: -1, want: []string{`"Office Desk"`}, from: 21},
		{name: "port name spanning unquoted words", line: "show interfaces Core Office D", cursor: -1, want: []string{`"Office Desk"`}, from: 21},
		{name: "ports of a device without ports", line: `show interfaces "AP Living Room" `, cursor: -1, want: []string{"status"}, from: 33},
		{name: "client names", line: "block ", cursor: -1, want: []string{`"Guest Laptop"`, `"Pixel 9"`, `"Unknown Tablet"`, "nas", "workstation"}, from: 6},
		{name: "client name by prefix", line: "kick p", cursor: -1, want: []string{`"Pixel 9"`}, from: 5},
		{name: "sites", line: "site ", cursor: -1, want: []string{"Default", `"Lake House"`}, from: 5},
		{name: "kinds", line: "show running-config Fire", cursor: -1, want: []string{"FirewallGroup", "FirewallPolicy", "FirewallZone"}, from: 20},
		{name: "pipe keywords", line: "show clients | ", cursor: -1, want: []string{"include", "exclude", "begin", "count", "json"}, from: 15},
		{name: "pipe keyword by prefix", line: "show clients | inc", cursor: -1, want: []string{"include"}, from: 15},
		{name: "nothing after a pipe pattern", line: "show clients | include n", cursor: -1, want: nil, from: 23},
		{name: "nothing after an invalid word", line: "bogus ", cursor: -1, want: nil, from: 6},
		{name: "nothing at the end of a command", line: "show version ", cursor: -1, want: nil, from: 13},
		{name: "config mode commands", setup: []string{"conf t"}, line: "i", cursor: -1, want: []string{"interface"}, from: 0},
		{name: "config mode networks", setup: []string{"conf t"}, line: "network ", cursor: -1, want: []string{"Default", "IoT", "Trusted"}, from: 8},
		{name: "config mode wifi", setup: []string{"conf t"}, line: "wifi n", cursor: -1, want: []string{"Nordlicht", `"Nordlicht Guest"`}, from: 5},
		{name: "config mode range keyword and devices", setup: []string{"conf t"}, line: "interface ", cursor: -1, want: []string{"range", `"AP Living Room"`, `"Core Switch"`, `"Dream Machine Pro Max"`}, from: 10},
		{name: "config mode resource kinds", setup: []string{"conf t"}, line: "resource Port", cursor: -1, want: []string{"PortForward", "PortProfile"}, from: 9},
		{name: "config mode objects of a kind", setup: []string{"conf t"}, line: "resource PortProfile ", cursor: -1, want: []string{"All", "Disabled", "Trusted"}, from: 21},
		{name: "config mode no", setup: []string{"conf t"}, line: "no ", cursor: -1, want: []string{"network", "wifi", "resource"}, from: 3},
		{name: "do completes exec commands", setup: []string{"conf t"}, line: "do show ver", cursor: -1, want: []string{"version"}, from: 8},
		{name: "interface mode poe", setup: []string{"conf t", "int Core NAS"}, line: "poe ", cursor: -1, want: []string{"auto", "off", "passthrough", "24v", "cycle"}, from: 4},
		{name: "interface mode profiles", setup: []string{"conf t", "int Core NAS"}, line: "profile ", cursor: -1, want: []string{"All", "Disabled", "Trusted"}, from: 8},
		{name: "interface mode vlan", setup: []string{"conf t", "int Core NAS"}, line: "switchport access vlan t", cursor: -1, want: []string{"Trusted"}, from: 23},
		{name: "interface mode sh", setup: []string{"conf t", "int Core NAS"}, line: "sh", cursor: -1, want: []string{"shutdown", "show"}, from: 0},
		{name: "resource mode field paths", setup: []string{"conf t", "network IoT"}, line: "set ip", cursor: -1, want: []string{"ipv4Configuration.subnet"}, from: 4},
		{name: "resource mode unset paths", setup: []string{"conf t", "network IoT"}, line: "unset i", cursor: -1, want: []string{"internetAccessEnabled", "ipv4Configuration.subnet", "isolationEnabled"}, from: 6},
		{name: "network mode has vlan", setup: []string{"conf t", "network IoT"}, line: "v", cursor: -1, want: []string{"vlan"}, from: 0},
		{name: "wifi mode has no vlan", setup: []string{"conf t", "wifi Nordlicht"}, line: "v", cursor: -1, want: nil, from: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, _ := newShell(t)

			if refreshErr := engine.Refresh(t.Context()); refreshErr != nil {
				t.Fatalf("refresh: %v", refreshErr)
			}

			run(t, engine, tc.setup...)

			cursor := tc.cursor
			if cursor < 0 {
				cursor = len(tc.line)
			}

			candidates, from := engine.Complete(tc.line, cursor)

			if got := texts(candidates); !reflect.DeepEqual(got, tc.want) && (len(got) > 0 || len(tc.want) > 0) {
				t.Errorf("Complete(%q, %d)\n got %q\nwant %q", tc.line, cursor, got, tc.want)
			}

			if from != tc.from {
				t.Errorf("Complete(%q, %d) replaces from %d, want %d", tc.line, cursor, from, tc.from)
			}

			for _, candidate := range candidates {
				if candidate.Description == "" {
					t.Errorf("candidate %q has no description", candidate.Text)
				}
			}
		})
	}
}

func TestCompleteNeverTouchesTheNetwork(t *testing.T) {
	engine, backend := newShell(t)

	candidates, _ := engine.Complete("reload ", 7)
	if len(candidates) != 0 {
		t.Errorf("an empty cache offered names: %v", texts(candidates))
	}

	engine.Help("reload ")

	if made := backend.Controller.Calls(); len(made) != 0 {
		t.Errorf("completion and help called the controller: %+v", made)
	}

	if !engine.Stale() {
		t.Errorf("a shell that never loaded names is not stale")
	}
}

func TestCacheRefresh(t *testing.T) {
	now := unifimocks.ReferenceTime()
	backend := mocks.NewBackend()
	engine := shell.New(backend, shell.WithRenderer(plain.Renderer{}), shell.WithClock(func() time.Time { return now }))

	if refreshErr := engine.Refresh(t.Context()); refreshErr != nil {
		t.Fatalf("refresh: %v", refreshErr)
	}

	if engine.Stale() {
		t.Errorf("stale right after a refresh")
	}

	now = now.Add(29 * time.Second)

	if engine.Stale() {
		t.Errorf("stale before the time to live passed")
	}

	now = now.Add(2 * time.Second)

	if !engine.Stale() {
		t.Errorf("fresh after the time to live passed")
	}

	if refreshErr := engine.Refresh(t.Context()); refreshErr != nil {
		t.Fatalf("refresh: %v", refreshErr)
	}

	// A change marks the names as outdated at once.
	run(t, engine, "conf t", "int Core NAS", "description Storage")

	if !engine.Stale() {
		t.Errorf("fresh after a change")
	}

	// The next line that needs names reloads them, so the new name works
	// unquoted and completes.
	run(t, engine, "int Core Stor")

	candidates, _ := engine.Complete("do show interfaces Core Sto", 27)
	if got := texts(candidates); !reflect.DeepEqual(got, []string{"Storage"}) {
		t.Errorf("after the rename, completion offers %q", got)
	}

	// Switching sites forgets the names of the old site.
	run(t, engine, "end", "site Lake House")

	backend.Controller.DevicesResult = nil

	if refreshErr := engine.Refresh(t.Context()); refreshErr != nil {
		t.Fatalf("refresh: %v", refreshErr)
	}

	if candidates, _ := engine.Complete("reload ", 7); len(candidates) != 0 {
		t.Errorf("names of the old site survive a site switch: %q", texts(candidates))
	}
}

func TestRefreshReportsFailuresButKeepsWorking(t *testing.T) {
	engine, backend := newShell(t)

	backend.Controller.ClientsFunc = nil
	backend.Controller.Err = failure("The controller is unreachable.")

	refreshErr := engine.Refresh(t.Context())
	if refreshErr == nil {
		t.Fatalf("a failing refresh reported no error")
	}

	if len(refreshErr.Advice()) == 0 {
		t.Errorf("the refresh error carries no advice")
	}

	backend.Controller.Err = nil

	if refreshErr := engine.Refresh(t.Context()); refreshErr != nil {
		t.Fatalf("refresh after recovery: %v", refreshErr)
	}

	if candidates, _ := engine.Complete("reload c", 8); len(candidates) != 1 {
		t.Errorf("completion after recovery offers %q", texts(candidates))
	}
}

// A refresh that is still in flight when the site is switched must not
// fill the cache with the names of the site the shell has left.
func TestRefreshOfAnOlderSiteIsDropped(t *testing.T) {
	engine, backend := newShell(t)

	switched := false

	backend.Controller.DevicesFunc = func(_ context.Context, site api.Site) ([]api.Device, humane.Error) {
		if !switched {
			// The user switches sites while the list request is under way.
			switched = true

			if result := engine.Execute(t.Context(), "site Lake House"); result.Err != nil {
				t.Errorf("site switch: %v", result.Err)
			}
		}

		return []api.Device{{Name: "Device of " + site.Name, MAC: "02:00:00:00:00:01"}}, nil
	}

	if refreshErr := engine.Refresh(t.Context()); refreshErr != nil {
		t.Fatalf("refresh: %v", refreshErr)
	}

	if candidates, _ := engine.Complete("reload ", 7); len(candidates) != 0 {
		t.Errorf("names of the old site are offered after the switch: %q", texts(candidates))
	}

	if !engine.Stale() {
		t.Errorf("the cache counts as fresh although the refresh belonged to the old site")
	}

	if refreshErr := engine.Refresh(t.Context()); refreshErr != nil {
		t.Fatalf("refresh: %v", refreshErr)
	}

	candidates, _ := engine.Complete("reload ", 7)
	if got := texts(candidates); !reflect.DeepEqual(got, []string{`"Device of Lake House"`}) {
		t.Errorf("after refreshing on the new site, completion offers %q", got)
	}
}

// count returns how often the controller was asked for something.
func count(backend *mocks.Backend, method string) int {
	return len(calls(backend, method))
}

// Name lookups fetch only what they need, and a line never fetches the
// same list twice.
func TestLookupsFetchOnlyWhatALineNeeds(t *testing.T) {
	cases := []struct {
		name      string
		setup     []string
		line      string
		devices   int
		clients   int
		sites     int
		summaries int
		full      int
	}{
		{name: "unquoted device name", line: "show interfaces Core Switch", devices: 1},
		{name: "quoted device name", line: `show interfaces "Core Switch"`, devices: 1},
		{name: "unquoted device and port", line: "show interfaces Core Switch Office Desk", devices: 1},
		{name: "devices", line: "show devices", devices: 1},
		{name: "unquoted client name", line: "block Pixel 9", clients: 1},
		{name: "topology", line: "show topology", devices: 1, clients: 1},
		{name: "a kind", line: "show port-profiles", summaries: 1},
		{name: "a kind whose table needs a field summaries lack", line: "show networks", summaries: 1, full: 1},
		{name: "a kind with a reference", line: "show wifi", summaries: 2},
		{name: "site by unquoted name", line: "site Lake House", sites: 2},
		{name: "entering an interface", setup: []string{"conf t"}, line: "interface Core Switch NAS", devices: 1},
		{name: "a port command", setup: []string{"conf t", "interface Core Switch NAS"}, line: "poe auto"},
		{name: "a profile by name", setup: []string{"conf t", "interface Core Switch NAS"}, line: "profile All", summaries: 1},
		{name: "no command at all", line: "show version"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, backend := newShell(t)
			run(t, engine, tc.setup...)
			backend.Controller.ResetCalls()

			run(t, engine, tc.line)

			got := []int{
				count(backend, unifimocks.MethodDevices), count(backend, unifimocks.MethodClients), count(backend, unifimocks.MethodSites),
				count(backend, unifimocks.MethodListSummaries), count(backend, unifimocks.MethodListResources),
			}
			want := []int{tc.devices, tc.clients, tc.sites, tc.summaries, tc.full}

			if !reflect.DeepEqual(got, want) {
				t.Errorf("%q made [devices clients sites summaries full] = %v requests, want %v", tc.line, got, want)
			}
		})
	}
}

// A change outdates only the names it touched.
func TestChangesInvalidateSelectively(t *testing.T) {
	engine, backend := newShell(t)

	if refreshErr := engine.Refresh(t.Context()); refreshErr != nil {
		t.Fatalf("refresh: %v", refreshErr)
	}

	run(t, engine, "conf t", "interface Core Switch NAS")
	backend.Controller.ResetCalls()

	run(t, engine, "description Storage")

	if !engine.Stale() {
		t.Fatalf("a port rename left the device names fresh")
	}

	if refreshErr := engine.Refresh(t.Context()); refreshErr != nil {
		t.Fatalf("refresh: %v", refreshErr)
	}

	if got := count(backend, unifimocks.MethodDevices); got != 1 {
		t.Errorf("the refresh after a port change listed devices %d times, want 1", got)
	}

	for _, method := range []string{unifimocks.MethodClients, unifimocks.MethodSites, unifimocks.MethodListSummaries, unifimocks.MethodListResources} {
		if got := count(backend, method); got != 0 {
			t.Errorf("the refresh after a port change called %s %d times; nothing of that was touched", method, got)
		}
	}

	if engine.Stale() {
		t.Errorf("still stale after the refresh")
	}

	// A fresh cache costs nothing to refresh.
	backend.Controller.ResetCalls()

	if refreshErr := engine.Refresh(t.Context()); refreshErr != nil || len(backend.Controller.Calls()) != 0 {
		t.Errorf("refreshing a fresh cache made %d requests (%v)", len(backend.Controller.Calls()), refreshErr)
	}
}
