package manifest_test

import (
	"context"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

func TestSummariesSuffice(t *testing.T) {
	t.Parallel()

	descriptorOf := func(kind api.Kind) resource.Descriptor {
		descriptor, _ := resource.Builtin().Lookup(string(kind))
		return descriptor
	}

	networkSummary := document(resource.KindNetwork, "IoT", "", map[string]any{"vlanId": 20, "management": "GATEWAY", "enabled": true})
	networkDetail := document(resource.KindNetwork, "IoT", "", map[string]any{
		"vlanId": 20, "management": "GATEWAY", "enabled": true,
		"ipv4Configuration": map[string]any{"hostIpAddress": "192.168.20.1", "prefixLength": 24},
	})
	policy := document(resource.KindFirewallPolicy, "Block IoT", "", map[string]any{
		"enabled": true, "action": map[string]any{"type": "BLOCK"},
		"source": map[string]any{"zoneId": "a"}, "destination": map[string]any{"zoneId": "b"},
	})
	portProfile := document(resource.KindPortProfile, "All", "", map[string]any{"forward": "all"})

	cases := []struct {
		name      string
		kind      api.Kind
		summaries []api.Manifest
		paths     []string
		want      bool
	}{
		{name: "a column only the detail has", kind: resource.KindNetwork, summaries: []api.Manifest{networkSummary}, want: false},
		{name: "full objects always do", kind: resource.KindNetwork, summaries: []api.Manifest{networkDetail}, want: true},
		{name: "one object with the field is enough", kind: resource.KindNetwork, summaries: []api.Manifest{networkSummary, networkDetail}, want: true},
		{name: "every column in the summary", kind: resource.KindFirewallPolicy, summaries: []api.Manifest{policy}, want: true},
		{name: "a further path the summary has", kind: resource.KindFirewallPolicy, summaries: []api.Manifest{policy}, paths: []string{"action.type", ""}, want: true},
		{name: "a further path the summary lacks", kind: resource.KindFirewallPolicy, summaries: []api.Manifest{policy}, paths: []string{"loggingEnabled"}, want: false},
		{name: "an empty list", kind: resource.KindNetwork, want: true},
		{name: "internal kinds list full objects", kind: resource.KindPortProfile, summaries: []api.Manifest{portProfile}, paths: []string{"anything"}, want: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := manifest.SummariesSuffice(descriptorOf(tc.kind), tc.summaries, tc.paths...); got != tc.want {
				t.Errorf("SummariesSuffice = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestListForTable(t *testing.T) {
	t.Parallel()

	site := api.Site{ID: "1", Name: "Default"}
	network, _ := resource.Builtin().Lookup("Network")
	policy, _ := resource.Builtin().Lookup("FirewallPolicy")

	seeded := func() *countingClient {
		client := newFakeClient()
		// The fake's summaries equal its full objects, so what decides is
		// whether they hold the table's columns.
		client.seed(resource.KindNetwork, "IoT", map[string]any{"name": "IoT", "vlanId": 20, "management": "GATEWAY", "enabled": true})
		client.seed(resource.KindFirewallPolicy, "Block IoT", map[string]any{
			"name": "Block IoT", "enabled": true, "action": map[string]any{"type": "BLOCK"},
			"source": map[string]any{"zoneId": "a"}, "destination": map[string]any{"zoneId": "b"},
		})

		return newCountingClient(client)
	}

	cases := []struct {
		name       string
		descriptor resource.Descriptor
		wide       bool
		paths      []string
		want       string
	}{
		{name: "summaries hold the table", descriptor: policy, want: "summary FirewallPolicy=1"},
		{name: "a column needs the full objects", descriptor: network, want: "full Network=1, summary Network=1"},
		{name: "a further path needs the full objects", descriptor: policy, paths: []string{"loggingEnabled"}, want: "full FirewallPolicy=1, summary FirewallPolicy=1"},
		{name: "wide asks for everything", descriptor: policy, wide: true, want: "full FirewallPolicy=1"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := seeded()

			listed, listErr := manifest.ListForTable(context.Background(), client, site, tc.descriptor, tc.wide, tc.paths...)
			if listErr != nil || len(listed) != 1 {
				t.Fatalf("listed %d objects, %v", len(listed), listErr)
			}

			if got := client.counted(); got != tc.want {
				t.Errorf("listed %q, want %q", got, tc.want)
			}
		})
	}
}
