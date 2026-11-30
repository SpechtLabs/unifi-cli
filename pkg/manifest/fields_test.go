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

func routeClient() *fakeClient {
	client := newFakeClient()
	client.seed(resource.KindStaticRoute, "Lab", map[string]any{
		"name": "Lab", "enabled": true, "static-route_network": "10.99.0.0/24", "static-route_distance": int64(1),
		"options": map[string]any{"metric": int64(5), "nested": map[string]any{"deep": true}},
	})

	return client
}

func TestPlanRefusesUnknownFields(t *testing.T) {
	t.Parallel()

	manifestOf := func(name string, spec map[string]any) []api.Manifest {
		return []api.Manifest{{APIVersion: api.APIVersion, Kind: resource.KindStaticRoute, Metadata: api.Metadata{Name: name}, Spec: spec}}
	}

	cases := []struct {
		name         string
		client       *fakeClient
		desired      []api.Manifest
		options      manifest.PlanOptions
		wantErr      string
		wantAdvice   string
		wantWarnings []string
	}{
		{
			name: "a field under another name", client: routeClient(), desired: manifestOf("Lab", map[string]any{"distance": 5}),
			wantErr: `The static route "Lab" has the field "distance", which no object of its kind on this site has.`, wantAdvice: `Did you mean "static-route_distance" instead of "distance"?`,
		},
		{
			name: "a typo", client: routeClient(), desired: manifestOf("New", map[string]any{"enabeld": true, "bogus": 1}),
			wantErr: `has the fields "bogus", "enabeld"`, wantAdvice: `Did you mean "enabled" instead of "enabeld"?`,
		},
		{name: "known fields", client: routeClient(), desired: manifestOf("Lab", map[string]any{"enabled": false, "static-route_distance": 2})},
		{name: "forced", client: routeClient(), desired: manifestOf("Lab", map[string]any{"distance": 5}), options: manifest.PlanOptions{Force: true}},
		{name: "secrets are exempt", client: routeClient(), desired: manifestOf("Lab", map[string]any{"x_password": "hunter2"})},
		{
			name: "fields a caller vouches for", client: routeClient(), desired: manifestOf("Lab", map[string]any{"static-route_nexthop": "10.0.0.1"}),
			options: manifest.PlanOptions{KnownFields: map[api.Kind][]string{resource.KindStaticRoute: {"static-route_nexthop"}}},
		},
		{name: "fields the descriptor names", client: routeClient(), desired: manifestOf("Lab", map[string]any{"static-route_nexthop": "10.0.0.1"})},
		{name: "the first object of a kind cannot be checked", client: newFakeClient(), desired: manifestOf("Lab", map[string]any{"anything": 1})},
		{
			name: "nested unknown fields only warn", client: routeClient(),
			desired:      manifestOf("Lab", map[string]any{"options": map[string]any{"metric": 6, "metrik": 7, "nested": map[string]any{"deep": false, "deeper": 1}}}),
			wantWarnings: []string{`"options.metrik"`, `"options.nested.deeper"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			plan, planErr := manifest.MakePlan(context.Background(), tc.client, api.Site{ID: "1", Name: "Default"}, resource.Builtin(), tc.desired, tc.options)
			if tc.wantErr != "" {
				assertAdvised(t, planErr, tc.wantErr)

				advice := strings.Join(planErr.Advice(), "\n")
				if !strings.Contains(advice, tc.wantAdvice) || !strings.Contains(advice, "--force") {
					t.Errorf("the advice lacks %q or `--force`:\n%s", tc.wantAdvice, advice)
				}

				return
			}

			if planErr != nil {
				t.Fatal(planErr)
			}

			if len(plan.Warnings) != len(tc.wantWarnings) {
				t.Fatalf("warnings = %v, want %d", plan.Warnings, len(tc.wantWarnings))
			}

			for _, want := range tc.wantWarnings {
				if !slices.ContainsFunc(plan.Warnings, func(warning string) bool { return strings.Contains(warning, want) }) {
					t.Errorf("no warning mentions %s: %v", want, plan.Warnings)
				}
			}
		})
	}
}

func TestPaths(t *testing.T) {
	t.Parallel()

	spec := map[string]any{"b": 1, "a": map[string]any{"y": []any{1}, "x": map[string]any{"deep": true}, "empty": map[string]any{}}}

	cases := []struct {
		name string
		run  func(t *testing.T)
	}{
		{name: "paths are the sorted leaves", run: func(t *testing.T) {
			if got := manifest.Paths(spec); !slices.Equal(got, []string{"a.empty", "a.x.deep", "a.y", "b"}) {
				t.Errorf("Paths = %v", got)
			}
		}},
		{name: "lookup", run: func(t *testing.T) {
			if value, present := manifest.Lookup(spec, "a.x.deep"); !present || value != true {
				t.Errorf("Lookup(a.x.deep) = %v, %t", value, present)
			}

			for _, path := range []string{"", "a.nope", "b.inner", "nope"} {
				if _, present := manifest.Lookup(spec, path); present {
					t.Errorf("Lookup(%q) reports a value", path)
				}
			}
		}},
		{name: "set and unset", run: func(t *testing.T) {
			tree := map[string]any{"leaf": 1}

			if setErr := manifest.Set(tree, "new.deep.value", 2); setErr != nil {
				t.Fatal(setErr)
			}

			if value, _ := manifest.Lookup(tree, "new.deep.value"); value != 2 {
				t.Errorf("the value was not set: %v", tree)
			}

			assertAdvised(t, manifest.Set(tree, "leaf.inner", 3), `The field "leaf" holds a value, not an object`)
			assertAdvised(t, manifest.Set(tree, "a..b", 3), `"a..b" is not a field path.`)

			if !manifest.Unset(tree, "new.deep.value") || manifest.Unset(tree, "new.deep.value") || manifest.Unset(tree, "leaf.inner") {
				t.Errorf("Unset reports the wrong outcome: %v", tree)
			}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.run(t)
		})
	}
}
