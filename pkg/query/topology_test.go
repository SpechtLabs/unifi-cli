package query_test

import (
	"slices"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/query"
)

// tree is a site four levels deep: gateway, core switch, office switch and
// access points at two different depths.
func tree() []api.Device {
	uplink := func(mac string) *api.Uplink { return &api.Uplink{DeviceMAC: mac} }

	return []api.Device{
		{Name: "Gateway", MAC: "00:00:00:00:00:01", Type: api.DeviceGateway},
		{Name: "Core Switch", MAC: "00:00:00:00:00:02", Type: api.DeviceSwitch, Uplink: uplink("00:00:00:00:00:01")},
		{Name: "Office Switch", MAC: "00:00:00:00:00:03", Type: api.DeviceSwitch, Uplink: uplink("00-00-00-00-00-02")},
		{Name: "AP Office", MAC: "00:00:00:00:00:04", Type: api.DeviceAccessPoint, Uplink: uplink("00:00:00:00:00:03")},
		{Name: "AP Living Room", MAC: "00:00:00:00:00:05", Type: api.DeviceAccessPoint, Uplink: uplink("00:00:00:00:00:02")},
		{Name: "AP Mesh", MAC: "00:00:00:00:00:06", Type: api.DeviceAccessPoint, Uplink: uplink("00:00:00:00:00:05")},
		{Name: "Orphan", MAC: "00:00:00:00:00:07", Type: api.DeviceSwitch, Uplink: uplink("00:00:00:00:00:99")},
		{Name: "Loop A", MAC: "00:00:00:00:00:08", Type: api.DeviceSwitch, Uplink: uplink("00:00:00:00:00:09")},
		{Name: "Loop B", MAC: "00:00:00:00:00:09", Type: api.DeviceSwitch, Uplink: uplink("00:00:00:00:00:08")},
	}
}

func TestUplinkDepth(t *testing.T) {
	t.Parallel()

	site := tree()

	cases := []struct {
		name string
		want int
	}{
		{name: "Gateway", want: 0},
		{name: "Core Switch", want: 1},
		{name: "Office Switch", want: 2},
		{name: "AP Office", want: 3},
		{name: "AP Living Room", want: 2},
		{name: "AP Mesh", want: 3},
		{name: "Orphan", want: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			device, findErr := query.FindDevice(site, tc.name)
			if findErr != nil {
				t.Fatalf("FindDevice failed: %v", findErr)
			}

			if got := query.UplinkDepth(site, device); got != tc.want {
				t.Errorf("UplinkDepth(%s) = %d, want %d", tc.name, got, tc.want)
			}
		})
	}

	// Inconsistent data must not hang the walk.
	loop, _ := query.FindDevice(site, "Loop A")
	if depth := query.UplinkDepth(site, loop); depth > len(site) {
		t.Errorf("UplinkDepth of a loop = %d, want it bounded by the site", depth)
	}
}

func TestSortLeafFirst(t *testing.T) {
	t.Parallel()

	site := tree()
	targets := slices.Clone(site[:6])
	slices.Reverse(targets)

	query.SortLeafFirst(targets, site)

	got := make([]string, 0, len(targets))
	for _, device := range targets {
		got = append(got, device.Name)
	}

	want := []string{"AP Mesh", "AP Office", "AP Living Room", "Office Switch", "Core Switch", "Gateway"}
	if !slices.Equal(got, want) {
		t.Errorf("SortLeafFirst = %v, want %v", got, want)
	}

	// No device comes after one it reaches the network through.
	position := map[string]int{}
	for index, device := range targets {
		position[device.MAC] = index
	}

	for _, device := range targets {
		if device.Uplink == nil {
			continue
		}

		if upstream, listed := position[device.Uplink.DeviceMAC]; listed && upstream < position[device.MAC] {
			t.Errorf("%s comes after the device it hangs on", device.Name)
		}
	}
}
