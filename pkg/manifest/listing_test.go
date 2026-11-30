package manifest_test

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// countingClient records how often each kind is listed, and how many
// listings run at once.
type countingClient struct {
	*fakeClient

	mutex   sync.Mutex
	lists   map[string]int
	running atomic.Int32
	peak    atomic.Int32
}

func newCountingClient(client *fakeClient) *countingClient {
	return &countingClient{fakeClient: client, lists: map[string]int{}}
}

func (client *countingClient) count(method string, descriptor resource.Descriptor) {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	client.lists[method+" "+string(descriptor.Kind)]++
}

func (client *countingClient) ListResources(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	client.count("full", descriptor)

	running := client.running.Add(1)
	defer client.running.Add(-1)

	for peak := client.peak.Load(); running > peak && !client.peak.CompareAndSwap(peak, running); peak = client.peak.Load() {
	}

	// Long enough for the other workers to start, so the peak is seen.
	time.Sleep(2 * time.Millisecond)

	return client.fakeClient.ListResources(ctx, site, descriptor)
}

func (client *countingClient) ListResourceSummaries(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	client.count("summary", descriptor)

	return client.fakeClient.ListResources(ctx, site, descriptor)
}

func (client *countingClient) counted() string {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	entries := make([]string, 0, len(client.lists))
	for _, key := range slices.Sorted(maps.Keys(client.lists)) {
		entries = append(entries, fmt.Sprintf("%s=%d", key, client.lists[key]))
	}

	return strings.Join(entries, ", ")
}

func TestPlanListsEveryKindOnce(t *testing.T) {
	t.Parallel()

	site := api.Site{ID: "1", Name: "Default"}
	registry := resource.Builtin()

	seeded := func() *countingClient {
		client := newFakeClient()
		client.seed(resource.KindFirewallZone, "Internal", map[string]any{"name": "Internal"})          // id-1
		client.seed(resource.KindNetwork, "IoT", map[string]any{"name": "IoT", "vlanId": int64(20)})    // id-2
		client.seed(resource.KindPortProfile, "Mine", map[string]any{"name": "Mine", "forward": "all"}) // id-3

		return newCountingClient(client)
	}

	manifestOf := func(kind api.Kind, name string, spec map[string]any) api.Manifest {
		return api.Manifest{APIVersion: api.APIVersion, Kind: kind, Metadata: api.Metadata{Name: name}, Spec: spec}
	}

	cases := []struct {
		name    string
		desired []api.Manifest
		want    string
	}{
		{
			name:    "only the kinds the manifests touch",
			desired: []api.Manifest{manifestOf(resource.KindPortProfile, "Mine", map[string]any{"forward": "native"})},
			want:    "full PortProfile=1",
		},
		{
			name: "a referenced kind that is planned anyway is not listed again",
			desired: []api.Manifest{
				manifestOf(resource.KindFirewallZone, "Internal", map[string]any{}),
				manifestOf(resource.KindNetwork, "Lab", map[string]any{"vlanId": 70, "zoneId": "id-1"}),
				manifestOf(resource.KindNetwork, "Lab2", map[string]any{"vlanId": 71, "zoneId": "id-1"}),
			},
			want: "full FirewallZone=1, full Network=1",
		},
		{
			name: "a referenced kind that is not planned is listed once, as summaries",
			desired: []api.Manifest{
				manifestOf(resource.KindNetwork, "Lab", map[string]any{"vlanId": 70, "zoneId": "id-1"}),
				manifestOf(resource.KindNetwork, "Lab2", map[string]any{"vlanId": 71, "zoneId": "id-1"}),
				manifestOf(resource.KindPortProfile, "New", map[string]any{"forward": "native", "native_networkconf_id": "nope"}),
			},
			want: "full Network=1, full PortProfile=1, summary FirewallZone=1, summary NetworkConf=1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := seeded()

			// The last case ends in a reference error; what was listed
			// until then is what counts.
			_, _ = manifest.MakePlan(context.Background(), client, site, registry, tc.desired, manifest.PlanOptions{Prune: true})

			if got := client.counted(); got != tc.want {
				t.Errorf("listed %q, want %q", got, tc.want)
			}
		})
	}
}

func TestExportListsKindsConcurrentlyInCatalogOrder(t *testing.T) {
	t.Parallel()

	site := api.Site{ID: "1", Name: "Default"}
	registry := resource.Builtin()

	sequential, _, sequentialErr := manifest.Export(context.Background(), realisticClient(), site, registry, manifest.ExportOptions{IncludeSystem: true})
	if sequentialErr != nil {
		t.Fatal(sequentialErr)
	}

	client := newCountingClient(realisticClient())

	concurrent, _, concurrentErr := manifest.Export(context.Background(), client, site, registry, manifest.ExportOptions{IncludeSystem: true})
	if concurrentErr != nil {
		t.Fatal(concurrentErr)
	}

	if !slices.Equal(exportedIDs(concurrent), exportedIDs(sequential)) {
		t.Errorf("the order of the export depends on timing:\n%v\n%v", exportedIDs(concurrent), exportedIDs(sequential))
	}

	if peak := client.peak.Load(); peak < 2 || peak > 4 {
		t.Errorf("%d kinds were listed at once, want between 2 and 4", peak)
	}

	for key, count := range client.lists {
		if count != 1 || strings.HasPrefix(key, "summary") {
			t.Errorf("%s was listed %d times, want each kind once and in full", key, count)
		}
	}
}

func TestExportReportsTheFirstFailingKindInCatalogOrder(t *testing.T) {
	t.Parallel()

	client := newCountingClient(realisticClient())
	failing := &failingLists{countingClient: client, kinds: []api.Kind{resource.KindTrafficRule, resource.KindPortProfile}}

	_, _, exportErr := manifest.Export(context.Background(), failing, api.Site{ID: "1", Name: "Default"}, resource.Builtin(), manifest.ExportOptions{})
	assertAdvised(t, exportErr, "The port profiles could not be exported.")

	_, skipped, skipErr := manifest.Export(context.Background(), failing, api.Site{ID: "1", Name: "Default"}, resource.Builtin(), manifest.ExportOptions{SkipUnavailable: true})
	if skipErr != nil || len(skipped) != 2 || skipped[0].Kind != resource.KindPortProfile || skipped[1].Kind != resource.KindTrafficRule {
		t.Errorf("skipped %v, %v; want PortProfile then TrafficRule", skipped, skipErr)
	}
}

// failingLists fails the listing of some kinds.
type failingLists struct {
	*countingClient

	kinds []api.Kind
}

func (client *failingLists) ListResources(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	if slices.Contains(client.kinds, descriptor.Kind) {
		return nil, humane.New("The controller does not know this kind.", "Update the controller.")
	}

	return client.countingClient.ListResources(ctx, site, descriptor)
}
