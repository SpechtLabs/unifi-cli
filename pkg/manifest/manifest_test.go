package manifest_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// fakeClient is a controller holding manifests in memory. It embeds the
// interface so the test only implements the resource methods it exercises.
type fakeClient struct {
	unifi.Client

	objects map[api.Kind][]api.Manifest
	nextID  int
	calls   []string
	failOn  string
}

func newFakeClient() *fakeClient {
	return &fakeClient{objects: map[api.Kind][]api.Manifest{}}
}

func (client *fakeClient) seed(kind api.Kind, name string, spec map[string]any) {
	client.nextID++
	client.objects[kind] = append(client.objects[kind], api.Manifest{
		APIVersion: api.APIVersion, Kind: kind,
		Metadata: api.Metadata{Name: name, ID: fmt.Sprintf("id-%d", client.nextID)},
		Spec:     spec,
	})
}

func (client *fakeClient) ListResources(_ context.Context, _ api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	return append([]api.Manifest{}, client.objects[descriptor.Kind]...), nil
}

func (client *fakeClient) ListResourceSummaries(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	return client.ListResources(ctx, site, descriptor)
}

func (client *fakeClient) CreateResource(_ context.Context, _ api.Site, descriptor resource.Descriptor, object api.Manifest) (api.Manifest, humane.Error) {
	client.calls = append(client.calls, "create "+object.Metadata.Name)

	if client.failOn == object.Metadata.Name {
		return api.Manifest{}, humane.New("The controller rejected the object.", "Fix the manifest.")
	}

	client.nextID++
	object.Metadata.ID = fmt.Sprintf("id-%d", client.nextID)
	client.objects[descriptor.Kind] = append(client.objects[descriptor.Kind], object)

	return object, nil
}

func (client *fakeClient) UpdateResource(_ context.Context, _ api.Site, descriptor resource.Descriptor, object api.Manifest) (api.Manifest, humane.Error) {
	client.calls = append(client.calls, "update "+object.Metadata.Name)

	for index, existing := range client.objects[descriptor.Kind] {
		if existing.Metadata.ID == object.Metadata.ID {
			client.objects[descriptor.Kind][index] = object
		}
	}

	return object, nil
}

func (client *fakeClient) DeleteResource(_ context.Context, _ api.Site, descriptor resource.Descriptor, id string) humane.Error {
	client.calls = append(client.calls, "delete "+id)

	kept := []api.Manifest{}

	for _, existing := range client.objects[descriptor.Kind] {
		if existing.Metadata.ID != id {
			kept = append(kept, existing)
		}
	}

	client.objects[descriptor.Kind] = kept

	return nil
}

const networks = `
apiVersion: network.unifi.specht-labs.de/v1alpha1
kind: Network
metadata:
  name: IoT
spec:
  vlanId: 20
  enabled: true
  ipv4Configuration:
    subnet: 192.168.20.0/24
---
apiVersion: network.unifi.specht-labs.de/v1alpha1
kind: Network
metadata:
  name: Guest
spec:
  vlanId: 30
  enabled: true
`

func decode(t *testing.T, text string) []api.Manifest {
	t.Helper()

	manifests, decodeErr := manifest.Decode(strings.NewReader(text), "test.yaml", resource.Builtin())
	if decodeErr != nil {
		t.Fatalf("Decode failed: %v", decodeErr)
	}

	return manifests
}

func TestDecodeRejectsInvalidDocuments(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		text string
	}{
		{name: "wrong api version", text: "apiVersion: v1\nkind: Network\nmetadata: {name: a}\nspec: {}\n"},
		{name: "unknown kind", text: "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Toaster\nmetadata: {name: a}\nspec: {}\n"},
		{name: "missing name", text: "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Network\nmetadata: {}\nspec: {}\n"},
		{name: "missing spec", text: "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Network\nmetadata: {name: a}\n"},
		{name: "broken yaml", text: "kind: [unterminated\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, decodeErr := manifest.Decode(strings.NewReader(tc.text), "test.yaml", resource.Builtin())
			if decodeErr == nil {
				t.Fatalf("Decode succeeded, want an error")
			}

			if len(decodeErr.Advice()) == 0 {
				t.Errorf("the error carries no advice")
			}
		})
	}
}

func TestPlanAndApply(t *testing.T) {
	t.Parallel()

	registry := resource.Builtin()
	site := api.Site{ID: "site-1", Name: "Default", InternalReference: "default"}

	cases := []struct {
		name    string
		seed    func(client *fakeClient)
		options manifest.PlanOptions
		check   func(t *testing.T, plan manifest.Plan, client *fakeClient)
	}{
		{
			name: "missing objects are created",
			seed: func(*fakeClient) {},
			check: func(t *testing.T, plan manifest.Plan, client *fakeClient) {
				if got := plan.Count(manifest.ActionCreate); got != 2 {
					t.Errorf("creates = %d, want 2", got)
				}

				if len(client.objects[resource.KindNetwork]) != 2 {
					t.Errorf("stored networks = %d, want 2", len(client.objects[resource.KindNetwork]))
				}

				if client.objects[resource.KindNetwork][0].Spec["name"] != "IoT" {
					t.Errorf("the created spec does not carry the name from metadata")
				}
			},
		},
		{
			name: "matching objects are left alone",
			seed: func(client *fakeClient) {
				client.seed(resource.KindNetwork, "IoT", map[string]any{
					"name": "IoT", "vlanId": int64(20), "enabled": true, "management": "GATEWAY",
					"ipv4Configuration": map[string]any{"subnet": "192.168.20.0/24", "dhcp": true},
				})
				client.seed(resource.KindNetwork, "Guest", map[string]any{"name": "Guest", "vlanId": int64(30), "enabled": true})
			},
			check: func(t *testing.T, plan manifest.Plan, client *fakeClient) {
				if plan.Changed() {
					t.Errorf("the plan changes something: %+v", plan.Steps)
				}

				if len(client.calls) != 0 {
					t.Errorf("apply called the controller: %v", client.calls)
				}
			},
		},
		{
			name: "differing fields are merged into the existing object",
			seed: func(client *fakeClient) {
				client.seed(resource.KindNetwork, "IoT", map[string]any{
					"name": "IoT", "vlanId": int64(21), "enabled": true, "management": "GATEWAY",
					"ipv4Configuration": map[string]any{"subnet": "192.168.20.0/24", "dhcp": true},
				})
				client.seed(resource.KindNetwork, "Guest", map[string]any{"name": "Guest", "vlanId": int64(30), "enabled": true})
			},
			check: func(t *testing.T, plan manifest.Plan, client *fakeClient) {
				if got := plan.Count(manifest.ActionUpdate); got != 1 {
					t.Fatalf("updates = %d, want 1", got)
				}

				change := plan.Steps[0].Changes[0]
				if change.Path != "vlanId" {
					t.Errorf("changed path = %q, want vlanId", change.Path)
				}

				stored := client.objects[resource.KindNetwork][0].Spec
				if stored["vlanId"] != int64(20) {
					t.Errorf("stored vlanId = %v, want 20", stored["vlanId"])
				}

				if stored["management"] != "GATEWAY" {
					t.Errorf("a field the manifest does not mention was lost")
				}

				nested, _ := stored["ipv4Configuration"].(map[string]any)
				if nested["dhcp"] != true {
					t.Errorf("a nested field the manifest does not mention was lost")
				}
			},
		},
		{
			name:    "prune deletes what the manifests do not name",
			options: manifest.PlanOptions{Prune: true},
			seed: func(client *fakeClient) {
				client.seed(resource.KindNetwork, "Legacy", map[string]any{"name": "Legacy", "vlanId": int64(99)})
				client.seed(resource.KindWifiBroadcast, "Untouched", map[string]any{"name": "Untouched"})
			},
			check: func(t *testing.T, plan manifest.Plan, client *fakeClient) {
				if got := plan.Count(manifest.ActionDelete); got != 1 {
					t.Fatalf("deletes = %d, want 1", got)
				}

				if plan.Steps[len(plan.Steps)-1].Action != manifest.ActionDelete {
					t.Errorf("the delete does not run last")
				}

				if len(client.objects[resource.KindWifiBroadcast]) != 1 {
					t.Errorf("prune touched a kind that is not in the manifests")
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := newFakeClient()
			tc.seed(client)

			plan, planErr := manifest.MakePlan(t.Context(), client, site, registry, decode(t, networks), tc.options)
			if planErr != nil {
				t.Fatalf("MakePlan failed: %v", planErr)
			}

			if _, applyErr := manifest.Apply(t.Context(), client, plan); applyErr != nil {
				t.Fatalf("Apply failed: %v", applyErr)
			}

			tc.check(t, plan, client)
		})
	}
}

func TestApplyKeepsGoingAfterAFailure(t *testing.T) {
	t.Parallel()

	client := newFakeClient()
	client.failOn = "IoT"
	site := api.Site{Name: "Default"}

	plan, planErr := manifest.MakePlan(t.Context(), client, site, resource.Builtin(), decode(t, networks), manifest.PlanOptions{})
	if planErr != nil {
		t.Fatalf("MakePlan failed: %v", planErr)
	}

	results, applyErr := manifest.Apply(t.Context(), client, plan)
	if applyErr == nil {
		t.Fatalf("Apply succeeded, want an error")
	}

	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}

	if results[0].Error == nil {
		t.Errorf("the failed step carries no error")
	}

	if results[1].Error != nil {
		t.Errorf("the step after the failure did not run cleanly: %v", results[1].Error)
	}
}

func TestExportRoundTripIsIdempotent(t *testing.T) {
	t.Parallel()

	registry := resource.Builtin()
	site := api.Site{Name: "Default"}

	client := newFakeClient()
	client.seed(resource.KindNetwork, "IoT", map[string]any{"name": "IoT", "vlanId": int64(20), "tags": []any{"a", "b"}})
	client.seed(resource.KindNetwork, "Default", map[string]any{"name": "Default", "vlanId": int64(1)})
	client.seed(resource.KindSetting, "mgmt", map[string]any{"key": "mgmt", "auto_upgrade": true})

	exported, skipped, exportErr := manifest.Export(t.Context(), client, site, registry, manifest.ExportOptions{})
	if exportErr != nil {
		t.Fatalf("Export failed: %v", exportErr)
	}

	if len(skipped) != 0 {
		t.Errorf("skipped kinds = %d, want 0", len(skipped))
	}

	if exported[0].Metadata.Name != "Default" {
		t.Errorf("first exported network = %q, want Default (sorted by name)", exported[0].Metadata.Name)
	}

	if exported[0].Metadata.ID != "" {
		t.Errorf("the export kept the ID")
	}

	if _, hasName := exported[0].Spec["name"]; hasName {
		t.Errorf("the export repeats the name in the spec")
	}

	var encoded bytes.Buffer
	if encodeErr := manifest.EncodeYAML(&encoded, exported); encodeErr != nil {
		t.Fatalf("EncodeYAML failed: %v", encodeErr)
	}

	plan, planErr := manifest.MakePlan(t.Context(), client, site, registry, decode(t, encoded.String()), manifest.PlanOptions{Prune: true})
	if planErr != nil {
		t.Fatalf("MakePlan failed: %v", planErr)
	}

	if plan.Changed() {
		t.Errorf("re-applying an export plans changes: %+v", plan.Steps)
	}
}

func TestExportRejectsUnknownKinds(t *testing.T) {
	t.Parallel()

	_, _, exportErr := manifest.Export(t.Context(), newFakeClient(), api.Site{}, resource.Builtin(), manifest.ExportOptions{Kinds: []string{"toasters"}})
	if exportErr == nil {
		t.Fatalf("Export succeeded, want an error")
	}
}
