package plan_test

import (
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/plan"
)

func step(action manifest.Action, kind api.Kind, name string, spec map[string]any, changes ...manifest.Change) manifest.Step {
	descriptor, _ := resource.Builtin().Lookup(string(kind))

	return manifest.Step{
		Action: action, Kind: kind, Name: name, Changes: changes, Descriptor: descriptor,
		Manifest: api.Manifest{APIVersion: api.APIVersion, Kind: kind, Metadata: api.Metadata{Name: name}, Spec: spec},
	}
}

func changedPlans() []manifest.Plan {
	home := manifest.Plan{Site: api.Site{ID: "1", Name: "Default"}, Steps: []manifest.Step{
		step(manifest.ActionCreate, resource.KindNetwork, "Cameras", map[string]any{
			"name": "Cameras", "vlanId": int64(50), "enabled": true, "x_api_token": "hunter2",
			"ipv4Configuration": map[string]any{"subnet": "192.168.50.0/24", "hostIpAddress": "192.168.50.1"},
		}),
		step(manifest.ActionUpdate, resource.KindNetwork, "IoT", nil,
			manifest.Change{Path: "ipv4Configuration.dhcpConfiguration.leaseTimeSeconds", Old: int64(43200), New: int64(3600)},
			manifest.Change{Path: "vlanId", Old: int64(20), New: int64(21)},
		),
		step(manifest.ActionUnchanged, resource.KindNetwork, "Guest", nil),
		step(manifest.ActionUnchanged, resource.KindNetwork, "Trusted", nil),
		step(manifest.ActionUpdate, resource.KindWifiBroadcast, "Nordlicht Guest", nil,
			manifest.Change{Path: "hideName", Old: false, New: true},
			manifest.Change{Path: "broadcastingFrequenciesGHz", Old: []any{2.4, int64(5)}, New: []any{2.4, int64(5), int64(6)}},
			manifest.Change{Path: "hotspotConfiguration", Old: nil, New: map[string]any{"type": "CAPTIVE_PORTAL"}},
			manifest.Change{Path: "description", Old: "", New: "Guests of the house"},
		),
		step(manifest.ActionDelete, resource.KindPortForward, "Minecraft", nil),
	}}
	lake := manifest.Plan{Site: api.Site{ID: "2", Name: "Lake House"}, Steps: []manifest.Step{
		step(manifest.ActionUnchanged, resource.KindNetwork, "Default", nil),
	}}

	return []manifest.Plan{home, lake}
}

func inSyncPlans() []manifest.Plan {
	return []manifest.Plan{{Site: api.Site{ID: "1", Name: "Default"}, Steps: []manifest.Step{
		step(manifest.ActionUnchanged, resource.KindNetwork, "Guest", nil),
		step(manifest.ActionUnchanged, resource.KindNetwork, "Trusted", nil),
	}}}
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		plans   []manifest.Plan
		width   int
		options plan.Options
	}{
		{name: "plan", theme: tuitest.Theme(), plans: changedPlans()},
		{name: "diff", theme: tuitest.Theme(), plans: changedPlans(), options: plan.Options{Fields: true}},
		{name: "diff-unchanged", theme: tuitest.Theme(), plans: changedPlans(), options: plan.Options{Fields: true, Unchanged: true}},
		{name: "diff-narrow", theme: tuitest.Theme(), plans: changedPlans(), width: 48, options: plan.Options{Fields: true}},
		{name: "diff-ascii", theme: tuitest.ASCIITheme(), plans: changedPlans(), width: 48, options: plan.Options{Fields: true}},
		{name: "diff-in-sync", theme: tuitest.Theme(), plans: inSyncPlans()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tuitest.Golden(t, tc.name, plan.Render(tc.theme, tc.plans, tc.width, tc.options))
		})
	}
}

func outcomes() []plan.Outcome {
	plans := changedPlans()

	rejected := humane.Wrap(
		humane.New("The controller rejected the request (400 Bad Request): VLAN 21 is already in use.", "Pick a free VLAN ID."),
		`The network "IoT" cannot be updated.`,
		"Compare the manifest with the current object from `unifi export networks`.",
		"Check that the API key belongs to an administrator with write access.",
	)

	home := plan.Outcome{Site: plans[0].Site}
	for _, planned := range plans[0].Steps {
		result := manifest.Result{Step: planned}
		if planned.Name == "IoT" {
			result.Error = rejected
		}

		home.Results = append(home.Results, result)
	}

	return []plan.Outcome{home, {Site: plans[1].Site, Results: []manifest.Result{{Step: plans[1].Steps[0]}}}}
}

func succeeded() []plan.Outcome {
	all := outcomes()
	for index := range all[0].Results {
		all[0].Results[index].Error = nil
	}

	return all
}

func unchanged() []plan.Outcome {
	steps := inSyncPlans()[0].Steps
	results := make([]manifest.Result, 0, len(steps))

	for _, planned := range steps {
		results = append(results, manifest.Result{Step: planned})
	}

	return []plan.Outcome{{Site: api.Site{ID: "1", Name: "Default"}, Results: results}}
}

func TestResults(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		theme    theme.Theme
		outcomes []plan.Outcome
		width    int
		options  plan.Options
	}{
		{name: "results", theme: tuitest.Theme(), outcomes: succeeded()},
		{name: "results-failed", theme: tuitest.Theme(), outcomes: outcomes()},
		{name: "results-unchanged-listed", theme: tuitest.Theme(), outcomes: succeeded(), options: plan.Options{Unchanged: true}},
		{name: "results-narrow", theme: tuitest.Theme(), outcomes: outcomes(), width: 48},
		{name: "results-ascii", theme: tuitest.ASCIITheme(), outcomes: outcomes(), width: 48},
		{name: "results-nothing-to-change", theme: tuitest.Theme(), outcomes: unchanged()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tuitest.Golden(t, tc.name, plan.Results(tc.theme, tc.outcomes, tc.width, tc.options))
		})
	}
}

func TestChanges(t *testing.T) {
	t.Parallel()

	changes := []manifest.Change{
		{Path: "vlanId", Old: int64(20), New: int64(21)},
		{Path: "ipv4Configuration.subnet", Old: "192.168.20.0/24", New: "192.168.21.0/24"},
		{Path: "description", Old: nil, New: "Smart home devices"},
		{Path: "mdnsForwardingEnabled", Old: false, New: nil},
		{Path: "note", Old: "temporary", New: ""},
		{Path: "group_members", Old: []any{"80", "443"}, New: []any{"80", "443", "8443"}},
		{Path: "x_passphrase", Old: manifest.Redacted, New: manifest.Redacted, Secret: true},
	}

	cases := []struct {
		name   string
		render func() string
	}{
		{name: "changes", render: func() string { return plan.Changes(tuitest.Theme(), changes, 0) }},
		{name: "changes-narrow", render: func() string { return plan.Changes(tuitest.Theme(), changes, 40) }},
		{name: "changes-ascii", render: func() string { return plan.Changes(tuitest.ASCIITheme(), changes, 40) }},
		{name: "applied", render: func() string {
			return plan.Applied(tuitest.Theme(), `Updated the network "IoT".`, changes[:2], 0)
		}},
		{name: "pending", render: func() string {
			return plan.Pending(tuitest.Theme(), `Would update the network "IoT" (dry run):`, changes[:2], 0)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tuitest.Golden(t, tc.name, tc.render())
		})
	}
}

func TestSummaries(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		summary    manifest.Summary
		wantPlan   string
		wantResult string
	}{
		{
			name: "mixed", summary: manifest.Summary{Created: 3, Updated: 1, Unchanged: 12},
			wantPlan: "3 to create, 1 to update, 12 unchanged", wantResult: "3 created, 1 updated, 12 unchanged",
		},
		{
			name: "in sync", summary: manifest.Summary{Unchanged: 1},
			wantPlan: "No differences: 1 object in sync.", wantResult: "Nothing to change: 1 object unchanged.",
		},
		{
			name: "deletes and failures", summary: manifest.Summary{Deleted: 2, Failed: 1},
			wantPlan: "2 to delete", wantResult: "2 deleted, 1 failed",
		},
		{
			name: "only failures", summary: manifest.Summary{Failed: 2, Unchanged: 4},
			wantPlan: "No differences: 4 objects in sync.", wantResult: "4 unchanged, 2 failed",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := plan.Summary(tc.summary); got != tc.wantPlan {
				t.Errorf("Summary = %q, want %q", got, tc.wantPlan)
			}

			if got := plan.ResultSummary(tc.summary); got != tc.wantResult {
				t.Errorf("ResultSummary = %q, want %q", got, tc.wantResult)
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
