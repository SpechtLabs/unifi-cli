package manifest_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

func policySpec(name, from, to, action string) map[string]any {
	return map[string]any{
		"name": name, "action": map[string]any{"type": action},
		"source": map[string]any{"zoneId": from}, "destination": map[string]any{"zoneId": to},
	}
}

func systemStatus() map[string]any {
	return map[string]any{"metadata": map[string]any{"origin": "SYSTEM_DEFINED", "configurable": false}}
}

// realisticClient holds what a real controller has: policies and records
// that share names, system-defined objects and vouchers.
func realisticClient() *fakeClient {
	client := newFakeClient()

	client.seed(resource.KindFirewallPolicy, "Allow All Traffic", policySpec("Allow All Traffic", "internal", "external", "ALLOW")) // id-1
	client.seed(resource.KindFirewallPolicy, "Allow All Traffic", policySpec("Allow All Traffic", "internal", "gateway", "ALLOW"))  // id-2
	client.seed(resource.KindFirewallPolicy, "Block IoT", policySpec("Block IoT", "iot", "internal", "BLOCK"))                      // id-3
	client.seed(resource.KindFirewallPolicy, "Block All Traffic", policySpec("Block All Traffic", "external", "internal", "BLOCK")) // id-4
	client.objects[resource.KindFirewallPolicy][3].Status = systemStatus()

	client.seed(resource.KindDNSPolicy, "nas.home.arpa", map[string]any{"domain": "nas.home.arpa", "type": "A_RECORD", "ipv4Address": "192.168.40.10"})  // id-5
	client.seed(resource.KindDNSPolicy, "nas.home.arpa", map[string]any{"domain": "nas.home.arpa", "type": "AAAA_RECORD", "ipv6Address": "fd00:40::10"}) // id-6

	client.seed(resource.KindVoucher, "Guests", map[string]any{"name": "Guests", "timeLimitMinutes": int64(60)}) // id-7
	client.seed(resource.KindVoucher, "Guests", map[string]any{"name": "Guests", "timeLimitMinutes": int64(60)}) // id-8

	client.seed(resource.KindPortProfile, "Twin", map[string]any{"name": "Twin", "forward": "all"})    // id-9
	client.seed(resource.KindPortProfile, "Twin", map[string]any{"name": "Twin", "forward": "native"}) // id-10
	client.seed(resource.KindPortProfile, "Solo", map[string]any{"name": "Solo", "forward": "all"})    // id-11

	return client
}

func exportedIDs(manifests []api.Manifest) []string {
	labels := make([]string, 0, len(manifests))
	for _, document := range manifests {
		labels = append(labels, string(document.Kind)+"/"+document.Metadata.Name+"/"+document.Metadata.ID)
	}

	return labels
}

func TestExportOfObjectsThatShareNames(t *testing.T) {
	t.Parallel()

	site := api.Site{ID: "1", Name: "Default"}

	cases := []struct {
		name    string
		options manifest.ExportOptions
		want    []string
	}{
		{
			name: "IDs only where nothing else tells objects apart; no system objects, no vouchers",
			want: []string{
				"FirewallPolicy/Allow All Traffic/", "FirewallPolicy/Allow All Traffic/", "FirewallPolicy/Block IoT/",
				"DNSPolicy/nas.home.arpa/", "DNSPolicy/nas.home.arpa/",
				"PortProfile/Solo/", "PortProfile/Twin/id-10", "PortProfile/Twin/id-9",
			},
		},
		{
			name: "system objects on request", options: manifest.ExportOptions{IncludeSystem: true, Kinds: []string{"FirewallPolicy"}},
			want: []string{"FirewallPolicy/Allow All Traffic/", "FirewallPolicy/Allow All Traffic/", "FirewallPolicy/Block All Traffic/", "FirewallPolicy/Block IoT/"},
		},
		{
			name: "vouchers when named", options: manifest.ExportOptions{Kinds: []string{"vouchers"}},
			want: []string{"Voucher/Guests/id-7", "Voucher/Guests/id-8"},
		},
		{
			name: "all IDs on request", options: manifest.ExportOptions{KeepIDs: true, Kinds: []string{"dns-policies"}},
			want: []string{"DNSPolicy/nas.home.arpa/id-6", "DNSPolicy/nas.home.arpa/id-5"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			exported, _, exportErr := manifest.Export(context.Background(), realisticClient(), site, resource.Builtin(), tc.options)
			if exportErr != nil {
				t.Fatal(exportErr)
			}

			if got := exportedIDs(exported); !slices.Equal(got, tc.want) {
				t.Errorf("exported %v\nwant     %v", got, tc.want)
			}
		})
	}
}

func TestPlanOfObjectsThatShareNames(t *testing.T) {
	t.Parallel()

	site := api.Site{ID: "1", Name: "Default"}
	registry := resource.Builtin()

	exportOf := func(options manifest.ExportOptions) []api.Manifest {
		exported, _, _ := manifest.Export(context.Background(), realisticClient(), site, registry, options)
		return exported
	}

	manifestOf := func(kind api.Kind, name, id string, spec map[string]any) api.Manifest {
		return api.Manifest{APIVersion: api.APIVersion, Kind: kind, Metadata: api.Metadata{Name: name, ID: id}, Spec: spec}
	}

	cases := []struct {
		name        string
		desired     []api.Manifest
		options     manifest.PlanOptions
		wantActions []string
		wantErr     string
		wantAdvice  string
	}{
		{name: "an export plans nothing", desired: exportOf(manifest.ExportOptions{}), wantActions: []string{}},
		{name: "an export with system objects plans nothing", desired: exportOf(manifest.ExportOptions{IncludeSystem: true}), wantActions: []string{}},
		{name: "pruning an export deletes nothing", desired: exportOf(manifest.ExportOptions{}), options: manifest.PlanOptions{Prune: true}, wantActions: []string{}},
		{
			name: "key fields pick the object",
			desired: []api.Manifest{manifestOf(resource.KindFirewallPolicy, "Allow All Traffic", "", map[string]any{
				"source": map[string]any{"zoneId": "internal"}, "destination": map[string]any{"zoneId": "gateway"}, "action": map[string]any{"type": "BLOCK"},
			})},
			wantActions: []string{"update FirewallPolicy/Allow All Traffic/id-2"},
		},
		{
			name:        "new key fields make a new object",
			desired:     []api.Manifest{manifestOf(resource.KindDNSPolicy, "nas.home.arpa", "", map[string]any{"type": "CNAME_RECORD", "targetDomain": "x"})},
			wantActions: []string{"create DNSPolicy/nas.home.arpa/"},
		},
		{
			name: "an ID picks the object", desired: []api.Manifest{manifestOf(resource.KindPortProfile, "Twin", "id-10", map[string]any{"forward": "disabled"})},
			wantActions: []string{"update PortProfile/Twin/id-10"},
		},
		{
			name: "an ID the controller does not have falls back to the name", desired: []api.Manifest{manifestOf(resource.KindPortProfile, "Solo", "elsewhere", map[string]any{"forward": "native"})},
			wantActions: []string{"update PortProfile/Solo/id-11"},
		},
		{
			name: "an ambiguous manifest lists the candidates", desired: []api.Manifest{manifestOf(resource.KindPortProfile, "Twin", "", map[string]any{"forward": "disabled"})},
			wantErr: `The manifest of the port profile "Twin" matches 2 objects on the controller.`, wantAdvice: `Candidate: "Twin" (id=id-9).`,
		},
		{
			name: "an ambiguous policy lists its zones", desired: []api.Manifest{manifestOf(resource.KindFirewallPolicy, "Allow All Traffic", "", map[string]any{"loggingEnabled": true})},
			wantErr: "matches 2 objects", wantAdvice: `Candidate: "Allow All Traffic" (source.zoneId=internal, destination.zoneId=gateway, id=id-2).`,
		},
		{
			name: "two manifests for one object are a duplicate",
			desired: []api.Manifest{
				manifestOf(resource.KindPortProfile, "Solo", "", map[string]any{"forward": "native"}),
				manifestOf(resource.KindPortProfile, "solo", "", map[string]any{"forward": "all"}),
			},
			wantErr: `The manifests define the port profile "solo" more than once.`,
		},
		{
			name: "two manifests for one new object are a duplicate",
			desired: []api.Manifest{
				manifestOf(resource.KindPortProfile, "New", "", map[string]any{"forward": "native"}),
				manifestOf(resource.KindPortProfile, "New", "", map[string]any{"forward": "all"}),
			},
			wantErr: `The manifests define the port profile "New" more than once.`,
		},
		{
			name:    "a system object cannot be changed",
			desired: []api.Manifest{manifestOf(resource.KindFirewallPolicy, "Block All Traffic", "", map[string]any{"action": map[string]any{"type": "ALLOW"}})},
			wantErr: `The firewall policy "Block All Traffic" is defined by the system and cannot be changed.`, wantAdvice: "--include-system",
		},
		{
			name:        "pruning spares system objects and deletes the rest",
			desired:     []api.Manifest{manifestOf(resource.KindFirewallPolicy, "Block IoT", "", map[string]any{})},
			options:     manifest.PlanOptions{Prune: true},
			wantActions: []string{"delete FirewallPolicy/Allow All Traffic/id-1", "delete FirewallPolicy/Allow All Traffic/id-2"},
		},
		{
			name:    "pruning never deletes vouchers",
			desired: []api.Manifest{manifestOf(resource.KindVoucher, "Guests", "id-7", map[string]any{})},
			options: manifest.PlanOptions{Prune: true}, wantActions: []string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			plan, planErr := manifest.MakePlan(context.Background(), realisticClient(), site, registry, tc.desired, tc.options)
			if tc.wantErr != "" {
				assertAdvised(t, planErr, tc.wantErr)

				if !strings.Contains(strings.Join(planErr.Advice(), "\n"), tc.wantAdvice) {
					t.Errorf("the advice lacks %q:\n%s", tc.wantAdvice, strings.Join(planErr.Advice(), "\n"))
				}

				return
			}

			if planErr != nil {
				t.Fatal(planErr)
			}

			actions := []string{}
			for _, step := range plan.Steps {
				if step.Action != manifest.ActionUnchanged {
					actions = append(actions, string(step.Action)+" "+string(step.Kind)+"/"+step.Name+"/"+step.Manifest.Metadata.ID)
				}
			}

			slices.Sort(actions)

			if !slices.Equal(actions, tc.wantActions) {
				t.Errorf("planned %v\nwant    %v", actions, tc.wantActions)
			}
		})
	}
}

func TestIsSystem(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		status map[string]any
		want   bool
	}{
		{name: "no status", want: false},
		{name: "configurable", status: map[string]any{"metadata": map[string]any{"origin": "SYSTEM_DEFINED", "configurable": true}}, want: false},
		{name: "not configurable", status: systemStatus(), want: true},
		{name: "origin alone does not lock", status: map[string]any{"metadata": map[string]any{"origin": "SYSTEM_DEFINED"}}, want: false},
		{name: "internal API lock", status: map[string]any{"attr_no_edit": true}, want: true},
		{name: "internal API delete lock only", status: map[string]any{"attr_no_delete": true}, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := manifest.IsSystem(api.Manifest{Status: tc.status}); got != tc.want {
				t.Errorf("IsSystem = %t, want %t", got, tc.want)
			}
		})
	}
}
