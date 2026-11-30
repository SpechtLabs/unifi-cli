package manifest_test

import (
	"context"
	"strings"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

func TestCheckTypes(t *testing.T) {
	t.Parallel()

	reference := map[string]any{
		"vlanId": int64(20), "enabled": true, "management": "GATEWAY", "ratio": 2.5, "unset": nil,
		"ipv4Configuration": map[string]any{"prefixLength": int64(24), "hostIpAddress": "192.168.20.1"},
		"tags":              []any{"a"},
	}

	cases := []struct {
		name    string
		desired map[string]any
		wantErr string
	}{
		{name: "same types", desired: map[string]any{"vlanId": 21, "enabled": false, "management": "SWITCH"}},
		{name: "whole and fractional numbers are compatible", desired: map[string]any{"vlanId": 21.0, "ratio": 3}},
		{name: "fields the reference does not have are not checked", desired: map[string]any{"brandNew": "x", "unset": 5}},
		{name: "lists and objects are not checked", desired: map[string]any{"tags": "a", "ipv4Configuration": map[string]any{"extra": true}}},
		{name: "text for a number", desired: map[string]any{"vlanId": "seventy"}, wantErr: `The field "vlanId" of the network "IoT" is text, but the controller keeps a number there.`},
		{name: "a number for a switch", desired: map[string]any{"enabled": 1}, wantErr: `"enabled" of the network "IoT" is a number, but the controller keeps true or false there.`},
		{name: "a switch for text", desired: map[string]any{"management": true}, wantErr: `"management" of the network "IoT" is true or false, but the controller keeps text there.`},
		{name: "nested", desired: map[string]any{"ipv4Configuration": map[string]any{"prefixLength": "24"}}, wantErr: `"ipv4Configuration.prefixLength"`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			typeErr := manifest.CheckTypes(tc.desired, reference, `network "IoT"`)
			if tc.wantErr == "" {
				if typeErr != nil {
					t.Fatalf("CheckTypes failed: %v", typeErr)
				}

				return
			}

			assertAdvised(t, typeErr, tc.wantErr)
		})
	}
}

func TestIsUndeletable(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		document api.Manifest
		want     bool
	}{
		{name: "ordinary object", document: api.Manifest{Spec: map[string]any{"default": false}}, want: false},
		{name: "default network", document: api.Manifest{Spec: map[string]any{"default": true}}, want: true},
		{name: "locked by the internal API", document: api.Manifest{Status: map[string]any{"attr_no_delete": true}}, want: true},
		{name: "edit lock alone", document: api.Manifest{Status: map[string]any{"attr_no_edit": true}}, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := manifest.IsUndeletable(tc.document); got != tc.want {
				t.Errorf("IsUndeletable = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestPlanChecksTypesReferencesAndUndeletableObjects(t *testing.T) {
	t.Parallel()

	site := api.Site{ID: "1", Name: "Lake House"}
	registry := resource.Builtin()

	seeded := func() *fakeClient {
		client := newFakeClient()
		client.seed(resource.KindFirewallZone, "Internal", map[string]any{"name": "Internal", "networkIds": []any{"wan-only-the-controller-knows"}}) // id-1
		client.seed(resource.KindNetwork, "Default", map[string]any{"name": "Default", "vlanId": int64(1), "default": true, "zoneId": "id-1"})       // id-2
		client.seed(resource.KindNetwork, "IoT", map[string]any{"name": "IoT", "vlanId": int64(20), "enabled": true, "zoneId": "id-1"})              // id-3
		client.seed(resource.KindPortProfile, "All", map[string]any{"name": "All", "forward": "all"})                                                // id-4
		client.objects[resource.KindPortProfile][0].Status = map[string]any{"attr_no_delete": true}
		client.seed(resource.KindPortProfile, "Mine", map[string]any{"name": "Mine", "forward": "all"}) // id-5

		return client
	}

	manifestOf := func(kind api.Kind, name string, spec map[string]any) api.Manifest {
		return api.Manifest{APIVersion: api.APIVersion, Kind: kind, Metadata: api.Metadata{Name: name}, Spec: spec}
	}

	cases := []struct {
		name        string
		desired     []api.Manifest
		options     manifest.PlanOptions
		wantActions string
		wantErr     string
		wantAdvice  string
	}{
		{
			name:    "an update with the wrong type",
			desired: []api.Manifest{manifestOf(resource.KindNetwork, "IoT", map[string]any{"vlanId": "seventy"})},
			wantErr: `The field "vlanId" of the network "IoT" is text`,
		},
		{
			name:    "a create is compared with an existing object",
			desired: []api.Manifest{manifestOf(resource.KindNetwork, "Lab", map[string]any{"vlanId": "seventy"})},
			wantErr: `The field "vlanId" of the new network "Lab" is text`,
		},
		{
			name:    "a create referring to an object of another site",
			desired: []api.Manifest{manifestOf(resource.KindNetwork, "Lab", map[string]any{"vlanId": 70, "zoneId": "zone-of-another-site"})},
			wantErr: `The network "Lab" refers to the firewall zone "zone-of-another-site" in "zoneId", which site "Lake House" does not have.`, wantAdvice: "not portable across sites or controllers yet",
		},
		{
			name:    "an update changing a reference to an object of another site",
			desired: []api.Manifest{manifestOf(resource.KindNetwork, "IoT", map[string]any{"zoneId": "zone-of-another-site"})},
			wantErr: `refers to the firewall zone "zone-of-another-site"`, wantAdvice: "unifi firewall zones get --output wide",
		},
		{
			name:        "references the site has are fine",
			desired:     []api.Manifest{manifestOf(resource.KindNetwork, "Lab", map[string]any{"vlanId": 70, "zoneId": "id-1"})},
			wantActions: "create Lab",
		},
		{
			name:        "an identifier another object of the kind already holds is accepted",
			desired:     []api.Manifest{manifestOf(resource.KindFirewallZone, "DMZ", map[string]any{"networkIds": []any{"wan-only-the-controller-knows", "id-3"}})},
			wantActions: "create DMZ",
		},
		{
			name:    "a list with an unknown reference",
			desired: []api.Manifest{manifestOf(resource.KindFirewallZone, "DMZ", map[string]any{"networkIds": []any{"id-3", "network-of-another-site"}})},
			wantErr: `refers to the network "network-of-another-site" in "networkIds"`,
		},
		{
			name: "pruning spares what the controller needs",
			desired: []api.Manifest{
				manifestOf(resource.KindNetwork, "Lab", map[string]any{"vlanId": 70}),
				manifestOf(resource.KindPortProfile, "New", map[string]any{"forward": "native"}),
			},
			options: manifest.PlanOptions{Prune: true}, wantActions: "create Lab, create New, delete Mine, delete IoT",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			plan, planErr := manifest.MakePlan(context.Background(), seeded(), site, registry, tc.desired, tc.options)
			if tc.wantErr != "" {
				assertAdvised(t, planErr, tc.wantErr)

				if !strings.Contains(strings.Join(planErr.Advice(), "\n"), tc.wantAdvice) {
					t.Errorf("the advice lacks %q: %v", tc.wantAdvice, planErr.Advice())
				}

				return
			}

			if planErr != nil {
				t.Fatal(planErr)
			}

			actions := []string{}
			for _, step := range plan.Steps {
				actions = append(actions, string(step.Action)+" "+step.Name)
			}

			if got := strings.Join(actions, ", "); got != tc.wantActions {
				t.Errorf("planned %q, want %q", got, tc.wantActions)
			}
		})
	}
}

func TestCreateStepsListTheirFields(t *testing.T) {
	t.Parallel()

	desired := []api.Manifest{{
		APIVersion: api.APIVersion, Kind: resource.KindNetwork, Metadata: api.Metadata{Name: "Lab"},
		Spec: map[string]any{"vlanId": 70, "x_passphrase": "hunter2", "ipv4Configuration": map[string]any{"prefixLength": 24}},
	}}

	plan, planErr := manifest.MakePlan(context.Background(), newFakeClient(), api.Site{ID: "1", Name: "Default"}, resource.Builtin(), desired, manifest.PlanOptions{})
	if planErr != nil {
		t.Fatal(planErr)
	}

	paths := make([]string, 0, len(plan.Steps[0].Changes))

	for _, change := range plan.Steps[0].Changes {
		paths = append(paths, change.Path)

		if change.Old != nil || change.New == "hunter2" {
			t.Errorf("the change %+v must add a field and show no secret", change)
		}
	}

	if got := strings.Join(paths, " "); got != "ipv4Configuration.prefixLength vlanId x_passphrase" {
		t.Errorf("the create step lists %q", got)
	}

	if plan.Steps[0].Manifest.Spec["x_passphrase"] != "hunter2" {
		t.Errorf("the create step would not send the secret")
	}
}
