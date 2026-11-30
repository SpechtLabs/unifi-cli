package topology_test

import (
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/topology"
)

func fixture() ([]api.Device, []api.Client) {
	devices := []api.Device{
		{Name: "AP Office", MAC: "aa:00:00:00:00:03", Type: api.DeviceAccessPoint, Uplink: &api.Uplink{DeviceMAC: "AA:00:00:00:00:02", PortIdx: 5, SpeedMbps: 2500}},
		{Name: "Core Switch", MAC: "aa:00:00:00:00:02", Type: api.DeviceSwitch, Uplink: &api.Uplink{DeviceMAC: "aa:00:00:00:00:01", PortIdx: 1, SpeedMbps: 10000},
			Ports: []api.Port{{Idx: 5, Name: "AP Office", SpeedMbps: 2500}, {Idx: 7, Name: "NAS", SpeedMbps: 1000}}},
		{Name: "Gateway", MAC: "aa:00:00:00:00:01", Type: api.DeviceGateway},
		{Name: "AP Mesh", MAC: "aa:00:00:00:00:04", Type: api.DeviceAccessPoint, Uplink: &api.Uplink{DeviceMAC: "aa:00:00:00:00:03", Wireless: true}},
		{Name: "Stray Switch", MAC: "aa:00:00:00:00:05", Type: api.DeviceSwitch, Uplink: &api.Uplink{DeviceMAC: "ff:ff:ff:ff:ff:ff"}},
	}
	clients := []api.Client{
		{Name: "nas", Type: api.ClientWired, UplinkDeviceMAC: "aa:00:00:00:00:02", UplinkPortIdx: 7},
		{Name: "phone", Type: api.ClientWireless, UplinkDeviceMAC: "aa:00:00:00:00:03", Band: "5GHz", SignalDBm: -55},
		{Name: "ghost", Type: api.ClientWired, UplinkDeviceMAC: "00:00:00:00:00:00"},
	}

	return devices, clients
}

func TestBuild(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		options topology.Options
		check   func(t *testing.T, tree topology.Tree)
	}{
		{
			name: "gateway is the first root and strays follow",
			check: func(t *testing.T, tree topology.Tree) {
				if len(tree.Roots) != 2 {
					t.Fatalf("roots = %d, want 2", len(tree.Roots))
				}

				if tree.Roots[0].Name() != "Gateway" {
					t.Errorf("first root = %q, want Gateway", tree.Roots[0].Name())
				}

				if tree.Roots[1].Name() != "Stray Switch" {
					t.Errorf("second root = %q, want Stray Switch", tree.Roots[1].Name())
				}
			},
		},
		{
			name: "devices nest along their uplinks",
			check: func(t *testing.T, tree topology.Tree) {
				core := tree.Roots[0].Children[0]
				if core.Name() != "Core Switch" {
					t.Fatalf("gateway child = %q, want Core Switch", core.Name())
				}

				office := core.Children[0]
				if office.Name() != "AP Office" {
					t.Fatalf("core child = %q, want AP Office", office.Name())
				}

				if office.Link.PortName != "AP Office" {
					t.Errorf("port name = %q, want AP Office", office.Link.PortName)
				}

				if !office.Children[0].Link.Wireless {
					t.Errorf("mesh link is not wireless")
				}
			},
		},
		{
			name: "clients are omitted by default",
			check: func(t *testing.T, tree topology.Tree) {
				core := tree.Roots[0].Children[0]
				if len(core.Children) != 1 {
					t.Errorf("core children = %d, want 1", len(core.Children))
				}
			},
		},
		{
			name:    "clients attach below their device after the devices",
			options: topology.Options{Clients: true},
			check: func(t *testing.T, tree topology.Tree) {
				core := tree.Roots[0].Children[0]
				if len(core.Children) != 2 {
					t.Fatalf("core children = %d, want 2", len(core.Children))
				}

				nas := core.Children[1]
				if nas.Name() != "nas" {
					t.Fatalf("second core child = %q, want nas", nas.Name())
				}

				if nas.Link.SpeedMbps != 1000 {
					t.Errorf("nas speed = %d, want 1000", nas.Link.SpeedMbps)
				}

				phone := core.Children[0].Children[1]
				if phone.Link.Band != "5GHz" {
					t.Errorf("phone band = %q, want 5GHz", phone.Link.Band)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			devices, clients := fixture()
			tc.check(t, topology.Build(devices, clients, tc.options))
		})
	}
}

func TestBuildBreaksUplinkCycles(t *testing.T) {
	t.Parallel()

	devices := []api.Device{
		{Name: "A", MAC: "aa:00:00:00:00:01", Uplink: &api.Uplink{DeviceMAC: "aa:00:00:00:00:02"}},
		{Name: "B", MAC: "aa:00:00:00:00:02", Uplink: &api.Uplink{DeviceMAC: "aa:00:00:00:00:01"}},
	}

	tree := topology.Build(devices, nil, topology.Options{})
	if len(tree.Roots) == 0 {
		t.Fatalf("a cycle left the tree without roots")
	}
}
