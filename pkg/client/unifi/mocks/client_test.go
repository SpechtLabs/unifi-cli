package mocks_test

import (
	"context"
	"sync"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

func descriptorFor(t *testing.T, kind api.Kind) resource.Descriptor {
	t.Helper()

	descriptor, found := resource.Builtin().Lookup(string(kind))
	if !found {
		t.Fatalf("kind %q is not in the built-in registry", kind)
	}

	return descriptor
}

func TestZeroValueReturnsEmptyResults(t *testing.T) {
	ctx := context.Background()
	site := api.Site{Name: "Default"}
	network := descriptorFor(t, resource.KindNetwork)

	cases := []struct {
		name string
		call func(client *mocks.Client) (int, humane.Error)
	}{
		{name: "sites", call: func(client *mocks.Client) (int, humane.Error) {
			sites, err := client.Sites(ctx)
			return len(sites), err
		}},
		{name: "devices", call: func(client *mocks.Client) (int, humane.Error) {
			devices, err := client.Devices(ctx, site)
			return len(devices), err
		}},
		{name: "clients", call: func(client *mocks.Client) (int, humane.Error) {
			clients, err := client.Clients(ctx, site)
			return len(clients), err
		}},
		{name: "events", call: func(client *mocks.Client) (int, humane.Error) {
			events, err := client.Events(ctx, site, api.EventQuery{})
			return len(events), err
		}},
		{name: "admins", call: func(client *mocks.Client) (int, humane.Error) {
			admins, err := client.Admins(ctx, site)
			return len(admins), err
		}},
		{name: "resources", call: func(client *mocks.Client) (int, humane.Error) {
			manifests, err := client.ListResources(ctx, site, network)
			return len(manifests), err
		}},
		{name: "stats", call: func(client *mocks.Client) (int, humane.Error) {
			stats, err := client.Stats(ctx, site)
			return len(stats.WANs), err
		}},
		{name: "device action", call: func(client *mocks.Client) (int, humane.Error) {
			return 0, client.DeviceAction(ctx, site, api.Device{}, api.DeviceActionRestart)
		}},
		{name: "set port", call: func(client *mocks.Client) (int, humane.Error) {
			return 0, client.SetPort(ctx, site, api.Device{}, 1, api.PortPatch{})
		}},
		{name: "cycle port", call: func(client *mocks.Client) (int, humane.Error) {
			return 0, client.CyclePort(ctx, site, api.Device{}, 1)
		}},
		{name: "client action", call: func(client *mocks.Client) (int, humane.Error) {
			return 0, client.ClientAction(ctx, site, api.Client{}, api.ClientActionBlock)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := &mocks.Client{}

			count, err := tc.call(client)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if count != 0 {
				t.Errorf("got %d results, want none", count)
			}
			if got := len(client.Calls()); got != 1 {
				t.Errorf("recorded %d calls, want 1", got)
			}
		})
	}
}

func TestNewClientDefaultData(t *testing.T) {
	ctx := context.Background()
	client := mocks.NewClient()
	site := mocks.DefaultSite()

	info, infoErr := client.Info(ctx)
	if infoErr != nil || info.ApplicationVersion != "10.0.160" {
		t.Fatalf("Info() = %+v, %v", info, infoErr)
	}

	devices, devicesErr := client.Devices(ctx, site)
	if devicesErr != nil {
		t.Fatalf("Devices() error: %v", devicesErr)
	}

	clients, clientsErr := client.Clients(ctx, site)
	if clientsErr != nil {
		t.Fatalf("Clients() error: %v", clientsErr)
	}

	cases := []struct {
		name string
		got  any
		want any
	}{
		{name: "device count", got: len(devices), want: 3},
		{name: "gateway name", got: devices[0].Name, want: "Dream Machine Pro Max"},
		{name: "gateway type", got: devices[0].Type, want: api.DeviceGateway},
		{name: "switch name", got: devices[1].Name, want: "Core Switch"},
		{name: "switch ports", got: len(devices[1].Ports), want: 8},
		{name: "switch uplink", got: devices[1].Uplink.DeviceMAC, want: mocks.GatewayMAC},
		{name: "access point radios", got: len(devices[2].Radios), want: 2},
		{name: "client count", got: len(clients), want: 5},
		{name: "blocked client offline", got: clients[4].Blocked && !clients[4].Online, want: true},
		{name: "guest client", got: clients[3].Guest, want: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Errorf("got %v, want %v", tc.got, tc.want)
			}
		})
	}
}

func TestNewClientResourcesCoverKinds(t *testing.T) {
	ctx := context.Background()
	client := mocks.NewClient()

	cases := []struct {
		kind api.Kind
		want int
	}{
		{kind: resource.KindNetwork, want: 3},
		{kind: resource.KindWifiBroadcast, want: 2},
		{kind: resource.KindFirewallPolicy, want: 2},
		{kind: resource.KindPortProfile, want: 3},
		{kind: resource.KindSetting, want: 2},
		{kind: resource.KindVoucher, want: 0},
	}

	for _, tc := range cases {
		t.Run(string(tc.kind), func(t *testing.T) {
			manifests, err := client.ListResources(ctx, mocks.DefaultSite(), descriptorFor(t, tc.kind))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(manifests) != tc.want {
				t.Fatalf("got %d manifests, want %d", len(manifests), tc.want)
			}
			for _, manifest := range manifests {
				if manifest.Kind != tc.kind || manifest.APIVersion != api.APIVersion || manifest.Metadata.Name == "" {
					t.Errorf("incoherent manifest: %+v", manifest)
				}
			}
		})
	}
}

func TestEventsAppliesQuery(t *testing.T) {
	reference := mocks.ReferenceTime()

	cases := []struct {
		name      string
		query     api.EventQuery
		wantCount int
		wantFirst string
	}{
		{name: "all newest first", query: api.EventQuery{}, wantCount: 6, wantFirst: "evt-0001"},
		{name: "category", query: api.EventQuery{Category: api.CategorySecurity}, wantCount: 1, wantFirst: "evt-0003"},
		{name: "since", query: api.EventQuery{Since: reference.Add(-3 * time.Hour)}, wantCount: 3, wantFirst: "evt-0001"},
		{name: "limit", query: api.EventQuery{Limit: 2}, wantCount: 2, wantFirst: "evt-0001"},
		{name: "category and since", query: api.EventQuery{Category: api.CategoryUpdate, Since: reference.Add(-time.Hour)}, wantCount: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := mocks.NewClient()

			events, err := client.Events(context.Background(), mocks.DefaultSite(), tc.query)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(events) != tc.wantCount {
				t.Fatalf("got %d events, want %d", len(events), tc.wantCount)
			}
			if tc.wantCount > 0 && events[0].ID != tc.wantFirst {
				t.Errorf("first event is %q, want %q", events[0].ID, tc.wantFirst)
			}
		})
	}
}

func TestResourceLifecycle(t *testing.T) {
	ctx := context.Background()
	site := mocks.DefaultSite()

	cases := []struct {
		name      string
		run       func(t *testing.T, client *mocks.Client, descriptor resource.Descriptor) humane.Error
		wantErr   bool
		wantNames []string
	}{
		{
			name: "create assigns an id",
			run: func(t *testing.T, client *mocks.Client, descriptor resource.Descriptor) humane.Error {
				t.Helper()

				created, err := client.CreateResource(ctx, site, descriptor, api.Manifest{
					Metadata: api.Metadata{Name: "Servers"},
					Spec:     map[string]any{"name": "Servers"},
				})
				if created.Metadata.ID != "mock-1" || created.Kind != descriptor.Kind || created.Metadata.Site != "Default" {
					t.Errorf("unexpected stored manifest: %+v", created)
				}

				return err
			},
			wantNames: []string{"Default", "Trusted", "IoT", "Servers"},
		},
		{
			name: "update replaces by id",
			run: func(_ *testing.T, client *mocks.Client, descriptor resource.Descriptor) humane.Error {
				_, err := client.UpdateResource(ctx, site, descriptor, api.Manifest{
					Metadata: api.Metadata{Name: "Lab", ID: "0e7a0000-0000-4000-8000-000000000020"},
					Spec:     map[string]any{"name": "Lab"},
				})

				return err
			},
			wantNames: []string{"Default", "Trusted", "Lab"},
		},
		{
			name: "update unknown id fails",
			run: func(_ *testing.T, client *mocks.Client, descriptor resource.Descriptor) humane.Error {
				_, err := client.UpdateResource(ctx, site, descriptor, api.Manifest{Metadata: api.Metadata{ID: "nope"}})

				return err
			},
			wantErr:   true,
			wantNames: []string{"Default", "Trusted", "IoT"},
		},
		{
			name: "delete removes",
			run: func(_ *testing.T, client *mocks.Client, descriptor resource.Descriptor) humane.Error {
				return client.DeleteResource(ctx, site, descriptor, "0e7a0000-0000-4000-8000-000000000010")
			},
			wantNames: []string{"Default", "IoT"},
		},
		{
			name: "delete unknown id fails",
			run: func(_ *testing.T, client *mocks.Client, descriptor resource.Descriptor) humane.Error {
				return client.DeleteResource(ctx, site, descriptor, "nope")
			},
			wantErr:   true,
			wantNames: []string{"Default", "Trusted", "IoT"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := mocks.NewClient()
			descriptor := descriptorFor(t, resource.KindNetwork)

			err := tc.run(t, client, descriptor)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
			if err != nil && len(err.Advice()) == 0 {
				t.Errorf("error carries no advice: %v", err)
			}

			manifests, listErr := client.ListResources(ctx, site, descriptor)
			if listErr != nil {
				t.Fatalf("ListResources() error: %v", listErr)
			}

			names := make([]string, 0, len(manifests))
			for _, manifest := range manifests {
				names = append(names, manifest.Metadata.Name)
			}
			if len(names) != len(tc.wantNames) {
				t.Fatalf("names = %v, want %v", names, tc.wantNames)
			}
			for index := range names {
				if names[index] != tc.wantNames[index] {
					t.Fatalf("names = %v, want %v", names, tc.wantNames)
				}
			}
		})
	}
}

func TestListResourcesReturnsCopies(t *testing.T) {
	ctx := context.Background()
	client := mocks.NewClient()
	descriptor := descriptorFor(t, resource.KindNetwork)

	first, _ := client.ListResources(ctx, mocks.DefaultSite(), descriptor)
	first[0].Spec["name"] = "mutated"
	first[0].Spec["ipv4Configuration"].(map[string]any)["subnet"] = "mutated"

	second, _ := client.ListResources(ctx, mocks.DefaultSite(), descriptor)
	if second[0].Spec["name"] != "Default" {
		t.Errorf("top-level spec leaked a mutation: %v", second[0].Spec["name"])
	}
	if second[0].Spec["ipv4Configuration"].(map[string]any)["subnet"] != "192.168.1.0/24" {
		t.Errorf("nested spec leaked a mutation: %v", second[0].Spec["ipv4Configuration"])
	}
}

func TestStatefulActions(t *testing.T) {
	ctx := context.Background()
	site := mocks.DefaultSite()
	name := "Printer"
	mode := api.PoEOff
	disabled := false

	cases := []struct {
		name  string
		run   func(client *mocks.Client) humane.Error
		check func(t *testing.T, client *mocks.Client)
	}{
		{
			name: "set port patches the stored port",
			run: func(client *mocks.Client) humane.Error {
				return client.SetPort(ctx, site, api.Device{MAC: mocks.SwitchMAC}, 2, api.PortPatch{Name: &name, PoEMode: &mode, Enabled: &disabled})
			},
			check: func(t *testing.T, client *mocks.Client) {
				t.Helper()

				port := client.DevicesResult[1].Ports[1]
				if port.Name != "Printer" || port.PoEMode != api.PoEOff || port.Enabled {
					t.Errorf("port not patched: %+v", port)
				}
				if client.DevicesResult[1].Ports[0].Name != "Uplink UDM" {
					t.Errorf("another port changed: %+v", client.DevicesResult[1].Ports[0])
				}
			},
		},
		{
			name: "set port on unknown device only records",
			run: func(client *mocks.Client) humane.Error {
				return client.SetPort(ctx, site, api.Device{MAC: "02:00:00:00:00:99"}, 2, api.PortPatch{Name: &name})
			},
			check: func(t *testing.T, client *mocks.Client) {
				t.Helper()

				if client.CallCount(mocks.MethodSetPort) != 1 {
					t.Errorf("SetPort not recorded")
				}
			},
		},
		{
			name: "block marks the client blocked and offline",
			run: func(client *mocks.Client) humane.Error {
				return client.ClientAction(ctx, site, api.Client{MAC: "02:42:ac:10:00:0a"}, api.ClientActionBlock)
			},
			check: func(t *testing.T, client *mocks.Client) {
				t.Helper()

				if !client.ClientsResult[0].Blocked || client.ClientsResult[0].Online {
					t.Errorf("client not blocked: %+v", client.ClientsResult[0])
				}
			},
		},
		{
			name: "unblock clears the block",
			run: func(client *mocks.Client) humane.Error {
				return client.ClientAction(ctx, site, api.Client{MAC: "02:42:ac:10:00:0e"}, api.ClientActionUnblock)
			},
			check: func(t *testing.T, client *mocks.Client) {
				t.Helper()

				if client.ClientsResult[4].Blocked {
					t.Errorf("client still blocked: %+v", client.ClientsResult[4])
				}
			},
		},
		{
			name: "reconnect leaves the clients alone",
			run: func(client *mocks.Client) humane.Error {
				return client.ClientAction(ctx, site, api.Client{MAC: "02:42:ac:10:00:0a"}, api.ClientActionReconnect)
			},
			check: func(t *testing.T, client *mocks.Client) {
				t.Helper()

				if client.ClientsResult[0].Blocked || !client.ClientsResult[0].Online {
					t.Errorf("client changed: %+v", client.ClientsResult[0])
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := mocks.NewClient()

			if err := tc.run(client); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			tc.check(t, client)
		})
	}
}

func TestErrIsReturnedByEveryMethod(t *testing.T) {
	ctx := context.Background()
	site := mocks.DefaultSite()
	failure := humane.New("The controller is unreachable.", "Check the address.")

	cases := []struct {
		name string
		call func(client *mocks.Client, descriptor resource.Descriptor) humane.Error
	}{
		{name: mocks.MethodInfo, call: func(client *mocks.Client, _ resource.Descriptor) humane.Error {
			_, err := client.Info(ctx)
			return err
		}},
		{name: mocks.MethodSites, call: func(client *mocks.Client, _ resource.Descriptor) humane.Error {
			_, err := client.Sites(ctx)
			return err
		}},
		{name: mocks.MethodDevices, call: func(client *mocks.Client, _ resource.Descriptor) humane.Error {
			_, err := client.Devices(ctx, site)
			return err
		}},
		{name: mocks.MethodDeviceAction, call: func(client *mocks.Client, _ resource.Descriptor) humane.Error {
			return client.DeviceAction(ctx, site, api.Device{}, api.DeviceActionRestart)
		}},
		{name: mocks.MethodSetPort, call: func(client *mocks.Client, _ resource.Descriptor) humane.Error {
			return client.SetPort(ctx, site, api.Device{}, 1, api.PortPatch{})
		}},
		{name: mocks.MethodCyclePort, call: func(client *mocks.Client, _ resource.Descriptor) humane.Error {
			return client.CyclePort(ctx, site, api.Device{}, 1)
		}},
		{name: mocks.MethodClients, call: func(client *mocks.Client, _ resource.Descriptor) humane.Error {
			_, err := client.Clients(ctx, site)
			return err
		}},
		{name: mocks.MethodClientAction, call: func(client *mocks.Client, _ resource.Descriptor) humane.Error {
			return client.ClientAction(ctx, site, api.Client{}, api.ClientActionBlock)
		}},
		{name: mocks.MethodEvents, call: func(client *mocks.Client, _ resource.Descriptor) humane.Error {
			_, err := client.Events(ctx, site, api.EventQuery{})
			return err
		}},
		{name: mocks.MethodStats, call: func(client *mocks.Client, _ resource.Descriptor) humane.Error {
			_, err := client.Stats(ctx, site)
			return err
		}},
		{name: mocks.MethodAdmins, call: func(client *mocks.Client, _ resource.Descriptor) humane.Error {
			_, err := client.Admins(ctx, site)
			return err
		}},
		{name: mocks.MethodListResources, call: func(client *mocks.Client, descriptor resource.Descriptor) humane.Error {
			_, err := client.ListResources(ctx, site, descriptor)
			return err
		}},
		{name: mocks.MethodListSummaries, call: func(client *mocks.Client, descriptor resource.Descriptor) humane.Error {
			_, err := client.ListResourceSummaries(ctx, site, descriptor)
			return err
		}},
		{name: mocks.MethodGetResource, call: func(client *mocks.Client, descriptor resource.Descriptor) humane.Error {
			_, err := client.GetResource(ctx, site, descriptor, "anything")
			return err
		}},
		{name: mocks.MethodCreateResource, call: func(client *mocks.Client, descriptor resource.Descriptor) humane.Error {
			_, err := client.CreateResource(ctx, site, descriptor, api.Manifest{})
			return err
		}},
		{name: mocks.MethodUpdateResource, call: func(client *mocks.Client, descriptor resource.Descriptor) humane.Error {
			_, err := client.UpdateResource(ctx, site, descriptor, api.Manifest{})
			return err
		}},
		{name: mocks.MethodDeleteResource, call: func(client *mocks.Client, descriptor resource.Descriptor) humane.Error {
			return client.DeleteResource(ctx, site, descriptor, "x")
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := mocks.NewClient()
			client.Err = failure

			err := tc.call(client, descriptorFor(t, resource.KindNetwork))
			if err != failure {
				t.Fatalf("got %v, want the configured error", err)
			}
			if client.CallCount(tc.name) != 1 {
				t.Errorf("call to %s not recorded", tc.name)
			}
		})
	}
}

func TestOverridesAndRecordedCalls(t *testing.T) {
	ctx := context.Background()
	site := mocks.DefaultSite()
	client := mocks.NewClient()
	client.DevicesFunc = func(_ context.Context, _ api.Site) ([]api.Device, humane.Error) {
		return []api.Device{{Name: "Override"}}, nil
	}
	client.DeleteResourceFunc = func(_ context.Context, _ api.Site, _ resource.Descriptor, _ string) humane.Error {
		return humane.New("The object is protected.", "Pick another object.")
	}

	devices, devicesErr := client.Devices(ctx, site)
	if devicesErr != nil || len(devices) != 1 || devices[0].Name != "Override" {
		t.Fatalf("Devices() = %+v, %v", devices, devicesErr)
	}

	network := descriptorFor(t, resource.KindNetwork)
	if err := client.DeleteResource(ctx, site, network, "abc"); err == nil {
		t.Fatalf("DeleteResource() override was not used")
	}
	if err := client.CyclePort(ctx, site, api.Device{Name: "Core Switch"}, 5); err != nil {
		t.Fatalf("CyclePort() error: %v", err)
	}

	calls := client.Calls()
	cases := []struct {
		name  string
		index int
		check func(call mocks.Call) bool
	}{
		{name: "devices", index: 0, check: func(call mocks.Call) bool {
			return call.Method == mocks.MethodDevices && call.Site.Name == "Default"
		}},
		{name: "delete", index: 1, check: func(call mocks.Call) bool {
			return call.Method == mocks.MethodDeleteResource && call.Kind == resource.KindNetwork && call.ID == "abc"
		}},
		{name: "cycle port", index: 2, check: func(call mocks.Call) bool {
			return call.Method == mocks.MethodCyclePort && call.Device.Name == "Core Switch" && call.PortIdx == 5
		}},
	}

	if len(calls) != len(cases) {
		t.Fatalf("recorded %d calls, want %d", len(calls), len(cases))
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.check(calls[tc.index]) {
				t.Errorf("unexpected call: %+v", calls[tc.index])
			}
		})
	}

	client.ResetCalls()
	if got := len(client.Calls()); got != 0 {
		t.Errorf("ResetCalls() left %d calls", got)
	}
}

func TestConcurrentUse(t *testing.T) {
	ctx := context.Background()
	client := mocks.NewClient()
	descriptor := descriptorFor(t, resource.KindNetwork)

	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			_, _ = client.Devices(ctx, mocks.DefaultSite())
			_, _ = client.CreateResource(ctx, mocks.DefaultSite(), descriptor, api.Manifest{Metadata: api.Metadata{Name: "n"}})
			_, _ = client.ListResources(ctx, mocks.DefaultSite(), descriptor)
		})
	}
	group.Wait()

	if got := client.CallCount(mocks.MethodCreateResource); got != 8 {
		t.Errorf("recorded %d creates, want 8", got)
	}
}
