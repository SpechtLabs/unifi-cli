package buckle_test

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/SierraSoftworks/buckle/sdk/go"
	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/buckle"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	unifiimpl "github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// fixture is a mock controller and a driver connected to it.
type fixture struct {
	t        *testing.T
	driver   sdk.Driver
	client   unifi.Client
	site     api.Site
	target   *sdk.Target
	connects *atomic.Int32
}

// newFixture starts a mock controller with its demo data.
func newFixture(t *testing.T) *fixture {
	t.Helper()

	server := httptest.NewServer(mockcontroller.New(mockcontroller.WithDeterministic()))
	t.Cleanup(server.Close)

	connect := func(connection buckle.Connection) unifi.Client {
		return unifiimpl.New(connection.Address+mockcontroller.PathPrefix,
			unifiimpl.WithAPIKey(connection.APIKey), unifiimpl.WithCacheTTL(0))
	}

	connects := &atomic.Int32{}
	driver := buckle.New(buckle.WithConnector(func(connection buckle.Connection) (unifi.Client, humane.Error) {
		connects.Add(1)
		return connect(connection), nil
	}))

	client := connect(buckle.Connection{Address: server.URL, APIKey: mockcontroller.DefaultAPIKey})

	sites, sitesErr := client.Sites(t.Context())
	if sitesErr != nil || len(sites) == 0 {
		t.Fatalf("the mock lists no sites: %v", sitesErr)
	}

	return &fixture{
		t: t, driver: driver.Definition(), client: client, site: sites[0], connects: connects,
		target: targetOf(map[string]any{"url": server.URL, "api_key": mockcontroller.DefaultAPIKey}),
	}
}

// targetOf is a target with the given spec.
func targetOf(spec map[string]any) *sdk.Target {
	data, _ := json.Marshal(spec)

	return &sdk.Target{Name: "home", Spec: data}
}

// unit is a unit of the fixture's target with the given spec and files.
func (fixture *fixture) unit(name string, spec map[string]any, files map[string]string) *sdk.Unit {
	data, _ := json.Marshal(spec)
	unit := &sdk.Unit{Target: fixture.target, Name: name, Path: "unifi/" + name, Spec: data, Files: map[string][]byte{}}

	for path, text := range files {
		unit.Files[path] = []byte(text)
	}

	return unit
}

// plan plans a unit and fails the test on an error.
func (fixture *fixture) plan(unit *sdk.Unit) []sdk.Step {
	fixture.t.Helper()

	steps, planErr := fixture.driver.Plan(fixture.t.Context(), unit)
	if planErr != nil {
		fixture.t.Fatalf("planning %s failed: %v", unit.Path, planErr)
	}

	return steps
}

// apply plans a unit, does its steps, and returns them.
func (fixture *fixture) apply(unit *sdk.Unit) []sdk.Step {
	fixture.t.Helper()

	steps := fixture.plan(unit)
	for _, step := range steps {
		if doErr := step.Do(fixture.t.Context()); doErr != nil {
			fixture.t.Fatalf("the step %s failed: %v", step.ID, doErr)
		}
	}

	return steps
}

// find returns the object of a kind with the given name, complete.
func (fixture *fixture) find(kind api.Kind, name string) (api.Manifest, bool) {
	fixture.t.Helper()

	descriptor, _ := resource.Builtin().Reference(kind)

	summaries, listErr := fixture.client.ListResourceSummaries(fixture.t.Context(), fixture.site, descriptor)
	if listErr != nil {
		fixture.t.Fatalf("listing %s failed: %v", kind, listErr)
	}

	for _, summary := range summaries {
		if summary.Metadata.Name == name {
			complete, getErr := fixture.client.GetResource(fixture.t.Context(), fixture.site, descriptor, summary.Metadata.ID)
			if getErr != nil {
				fixture.t.Fatalf("reading %s %q failed: %v", kind, name, getErr)
			}

			return complete, true
		}
	}

	return api.Manifest{}, false
}

// ids lists the IDs of steps.
func ids(steps []sdk.Step) []string {
	listed := make([]string, 0, len(steps))
	for _, step := range steps {
		listed = append(listed, step.ID)
	}

	return listed
}

const labNetwork = `apiVersion: network.unifi.specht-labs.de/v1alpha1
kind: Network
metadata:
  name: Lab
spec:
  enabled: true
  management: GATEWAY
  vlanId: 50
  ipv4Configuration:
    hostIpAddress: 192.168.50.1
    prefixLength: 24
`

const labWifi = `apiVersion: network.unifi.specht-labs.de/v1alpha1
kind: WifiBroadcast
metadata:
  name: Lab WiFi
spec:
  type: STANDARD
  enabled: true
  network: { type: SPECIFIC, networkId: Lab }
  securityConfiguration: { type: WPA2_PERSONAL, passphrase: lab-passphrase-1 }
  broadcastingFrequenciesGHz: [2.4, 5]
`

func labUnit(fixture *fixture) *sdk.Unit {
	return fixture.unit("lab", map[string]any{"resources": []any{"network.yaml", "wifi.yaml"}},
		map[string]string{"network.yaml": labNetwork, "wifi.yaml": labWifi})
}

func TestCreateThenNothingToDo(t *testing.T) {
	fixture := newFixture(t)
	unit := labUnit(fixture)

	steps := fixture.apply(unit)
	if got := ids(steps); strings.Join(got, ",") != "network[Lab],wifi[Lab WiFi]" {
		t.Fatalf("the steps are %v, and the network has to be created before the WiFi network that uses it", got)
	}

	for _, step := range steps {
		for line := range strings.SplitSeq(step.Diff, "\n") {
			if strings.HasPrefix(line, "-") {
				t.Errorf("the create %s has a line for what was before: %q", step.ID, line)
			}
		}
	}

	network, hasNetwork := fixture.find(resource.KindNetwork, "Lab")
	wifi, hasWifi := fixture.find(resource.KindWifiBroadcast, "Lab WiFi")

	if !hasNetwork || !hasWifi {
		t.Fatalf("the site lacks the network (%t) or the WiFi network (%t)", hasNetwork, hasWifi)
	}

	if got := wifi.Spec["network"].(map[string]any)["networkId"]; got != network.Metadata.ID {
		t.Errorf("the WiFi network refers to %v, not to the network's ID %s", got, network.Metadata.ID)
	}

	if again := fixture.plan(unit); len(again) != 0 {
		t.Errorf("a plan after the apply has the steps %v", ids(again))
	}
}

func TestChanges(t *testing.T) {
	cases := []struct {
		name string
		// change edits the Lab unit's files after it was applied.
		change     func(files map[string]string)
		step       string
		kind       sdk.Kind
		diffHas    []string
		diffHasNot []string
	}{
		{
			name: "a field of a network",
			change: func(files map[string]string) {
				files["network.yaml"] = strings.Replace(labNetwork, "vlanId: 50", "vlanId: 51", 1)
			},
			step:    "network[Lab]",
			kind:    sdk.Update,
			diffHas: []string{"-vlanId: 50", "+vlanId: 51"},
		},
		{
			name: "a passphrase",
			change: func(files map[string]string) {
				files["wifi.yaml"] = strings.Replace(labWifi, "lab-passphrase-1", "lab-passphrase-2", 1)
			},
			step:       "wifi[Lab WiFi]",
			kind:       sdk.Update,
			diffHas:    []string{"lab-passphrase-2"},
			diffHasNot: []string{"lab-passphrase-1"},
		},
		{
			name: "a field beside the passphrase",
			change: func(files map[string]string) {
				files["wifi.yaml"] = strings.Replace(labWifi, "enabled: true", "enabled: false", 1)
			},
			step:       "wifi[Lab WiFi]",
			kind:       sdk.Update,
			diffHas:    []string{"+enabled: false", "networkId: Lab"},
			diffHasNot: []string{"lab-passphrase-1"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newFixture(t)
			fixture.apply(labUnit(fixture))

			files := map[string]string{"network.yaml": labNetwork, "wifi.yaml": labWifi}
			tc.change(files)
			changed := fixture.unit("lab", map[string]any{"resources": []any{"network.yaml", "wifi.yaml"}}, files)

			steps := fixture.apply(changed)
			if len(steps) != 1 || steps[0].ID != tc.step || steps[0].Kind != tc.kind {
				t.Fatalf("the plan is %v, and should change %s alone", ids(steps), tc.step)
			}

			t.Logf("%s\n%s", steps[0].Summary, steps[0].Diff)

			for _, text := range tc.diffHas {
				if !strings.Contains(steps[0].Diff, text) {
					t.Errorf("the diff lacks %q:\n%s", text, steps[0].Diff)
				}
			}

			for _, text := range tc.diffHasNot {
				if strings.Contains(steps[0].Diff+steps[0].Summary, text) {
					t.Errorf("the step shows %q:\n%s", text, steps[0].Diff)
				}
			}

			if again := fixture.plan(changed); len(again) != 0 {
				t.Errorf("a plan after the apply has the steps %v", ids(again))
			}
		})
	}
}

func TestPlanReadsTheSameWhileNothingChanges(t *testing.T) {
	fixture := newFixture(t)
	unit := labUnit(fixture)

	first, second := fixture.plan(unit), fixture.plan(unit)
	if len(first) != len(second) {
		t.Fatalf("the plans have %d and %d steps", len(first), len(second))
	}

	for index := range first {
		if first[index].ID != second[index].ID || first[index].Summary != second[index].Summary || first[index].Diff != second[index].Diff {
			t.Errorf("step %d differs between two plans:\n%s\n%s", index, first[index].Diff, second[index].Diff)
		}
	}
}

func TestRemoval(t *testing.T) {
	fixture := newFixture(t)
	unit := labUnit(fixture)
	fixture.apply(unit)

	unit.Removed = true

	steps := fixture.apply(unit)
	if got := strings.Join(ids(steps), ","); got != "wifi[Lab WiFi],network[Lab]" {
		t.Fatalf("the removal is %s, and has to delete the WiFi network before the network it uses", got)
	}

	for _, step := range steps {
		if step.Kind != sdk.Delete {
			t.Errorf("the removal's step %s is not a delete", step.ID)
		}
	}

	if _, present := fixture.find(resource.KindNetwork, "Lab"); present {
		t.Error("the network is still on the site")
	}

	if again := fixture.plan(unit); len(again) != 0 {
		t.Errorf("a removal of what is gone has the steps %v", ids(again))
	}
}

func TestDroppedObjects(t *testing.T) {
	renamed := strings.Replace(labWifi, "name: Lab WiFi", "name: Lab Guests", 1)
	other := strings.NewReplacer("name: Lab", "name: Other", "50", "60").Replace(labNetwork)

	cases := []struct {
		name      string
		resources []any
		files     map[string]string
		steps     string
		gone      []string
	}{
		{
			name:      "an object leaves the unit",
			resources: []any{"network.yaml"},
			files:     map[string]string{"network.yaml": labNetwork},
			steps:     "wifi[Lab WiFi]",
			gone:      []string{"Lab WiFi"},
		},
		{
			name:      "an object is renamed",
			resources: []any{"network.yaml", "wifi.yaml"},
			files:     map[string]string{"network.yaml": labNetwork, "wifi.yaml": renamed},
			steps:     "wifi[Lab Guests],wifi[Lab WiFi]",
			gone:      []string{"Lab WiFi"},
		},
		{
			name:      "the unit's objects are replaced",
			resources: []any{"other.yaml"},
			files:     map[string]string{"other.yaml": other},
			steps:     "network[Other],wifi[Lab WiFi],network[Lab]",
			gone:      []string{"Lab WiFi", "Lab"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newFixture(t)
			applied := labUnit(fixture)
			fixture.apply(applied)

			changed := fixture.unit("lab", map[string]any{"resources": tc.resources}, tc.files)
			changed.SetApplied(applied)

			steps := fixture.apply(changed)
			if got := strings.Join(ids(steps), ","); got != tc.steps {
				t.Fatalf("the plan is %s, not %s", got, tc.steps)
			}

			if last := steps[len(steps)-1]; last.Kind != sdk.Delete {
				t.Errorf("the dropped object's step %s is not a delete", last.ID)
			}

			for _, name := range tc.gone {
				_, isNetwork := fixture.find(resource.KindNetwork, name)
				_, isWifi := fixture.find(resource.KindWifiBroadcast, name)

				if isNetwork || isWifi {
					t.Errorf("%q is still on the site", name)
				}
			}

			if again := fixture.plan(changed); len(again) != 0 {
				t.Errorf("a plan after the apply has the steps %v", ids(again))
			}
		})
	}
}

func TestRemovalLeavesWhatTheSystemDefines(t *testing.T) {
	fixture := newFixture(t)
	unit := fixture.unit("default", map[string]any{"resources": []any{
		map[string]any{"kind": "Network", "metadata": map[string]any{"name": "Default"}, "spec": map[string]any{}},
	}}, nil)
	unit.Removed = true

	if steps := fixture.plan(unit); len(steps) != 0 {
		t.Errorf("the removal deletes the site's default network: %v", ids(steps))
	}
}

func TestExistingObjectsAreFoundByName(t *testing.T) {
	fixture := newFixture(t)
	iot, _ := fixture.find(resource.KindNetwork, "IoT")

	unit := fixture.unit("iot", map[string]any{"resources": []any{
		map[string]any{"kind": "Network", "metadata": map[string]any{"name": "IoT"}, "spec": map[string]any{"vlanId": iot.Spec["vlanId"]}},
	}}, nil)

	if steps := fixture.plan(unit); len(steps) != 0 {
		t.Errorf("a unit that matches the site plans %v", ids(steps))
	}
}

func TestAReferenceToNothingFailsWhenItIsApplied(t *testing.T) {
	fixture := newFixture(t)
	unit := fixture.unit("lab", map[string]any{"resources": []any{"wifi.yaml"}}, map[string]string{"wifi.yaml": labWifi})

	steps := fixture.plan(unit)
	if len(steps) != 1 {
		t.Fatalf("the plan is %v", ids(steps))
	}

	var user *sdk.UserError
	if doErr := steps[0].Do(t.Context()); !errors.As(doErr, &user) || !strings.Contains(user.Message, `"Lab"`) {
		t.Errorf("creating a WiFi network for a missing network gave %v", doErr)
	}
}

func TestRefusals(t *testing.T) {
	cases := []struct {
		name  string
		spec  map[string]any
		files map[string]string
		// target replaces the fixture's target spec.
		target map[string]any
		says   string
	}{
		{name: "no resources", spec: map[string]any{}, says: "lists no resources"},
		{name: "a missing file", spec: map[string]any{"resources": []any{"gone.yaml"}}, says: "gone.yaml"},
		{
			name: "a kind it does not manage",
			spec: map[string]any{"resources": []any{map[string]any{"kind": "PortForward", "metadata": map[string]any{"name": "ssh"}, "spec": map[string]any{}}}},
			says: "does not manage",
		},
		{
			name:  "an object listed twice",
			spec:  map[string]any{"resources": []any{"network.yaml", "network.yaml"}},
			files: map[string]string{"network.yaml": labNetwork},
			says:  "twice",
		},
		{
			name:  "another site",
			spec:  map[string]any{"resources": []any{"network.yaml"}},
			files: map[string]string{"network.yaml": strings.Replace(labNetwork, "name: Lab", "name: Lab\n  site: Lake House", 1)},
			says:  "Lake House",
		},
		{
			name:   "a site the controller lacks",
			spec:   map[string]any{"resources": []any{"network.yaml"}},
			files:  map[string]string{"network.yaml": labNetwork},
			target: map[string]any{"site": "Moon Base"},
			says:   "Moon Base",
		},
		{
			name:   "a target without a key",
			spec:   map[string]any{"resources": []any{"network.yaml"}},
			files:  map[string]string{"network.yaml": labNetwork},
			target: map[string]any{"api_key": ""},
			says:   "api_key",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newFixture(t)

			if tc.target != nil {
				var spec map[string]any
				_ = json.Unmarshal(fixture.target.Spec, &spec)

				maps.Copy(spec, tc.target)

				fixture.target = targetOf(spec)
			}

			_, planErr := fixture.driver.Plan(t.Context(), fixture.unit("bad", tc.spec, tc.files))

			var user *sdk.UserError
			if !errors.As(planErr, &user) || !strings.Contains(user.Message, tc.says) {
				t.Errorf("the plan gave %v, which should say %q to its user", planErr, tc.says)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	fixture := newFixture(t)
	unit := labUnit(fixture)

	readings, checkErr := fixture.driver.Check(t.Context(), unit)
	if checkErr != nil || len(readings) != 2 || readings[0].Passed {
		t.Fatalf("before the apply the readings are %+v (%v), and should fail", readings, checkErr)
	}

	fixture.apply(unit)

	readings, checkErr = fixture.driver.Check(t.Context(), unit)
	if checkErr != nil {
		t.Fatal(checkErr)
	}

	for _, reading := range readings {
		if !reading.Passed {
			t.Errorf("the reading %s failed: %s", reading.Check, reading.Reason)
		}
	}
}

func TestCheckFollowsWhatTheUnitEnables(t *testing.T) {
	cases := []struct {
		name    string
		enabled string
		passes  bool
	}{
		{name: "disabled on purpose", enabled: "enabled: false", passes: true},
		{name: "disabled against the unit", enabled: "enabled: true", passes: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newFixture(t)
			disabled := strings.Replace(labNetwork, "enabled: true", "enabled: false", 1)
			fixture.apply(fixture.unit("lab", map[string]any{"resources": []any{"network.yaml"}}, map[string]string{"network.yaml": disabled}))

			wanted := strings.Replace(labNetwork, "enabled: true", tc.enabled, 1)
			unit := fixture.unit("lab", map[string]any{"resources": []any{"network.yaml"}}, map[string]string{"network.yaml": wanted})

			readings, checkErr := fixture.driver.Check(t.Context(), unit)
			if checkErr != nil || len(readings) != 1 {
				t.Fatalf("the readings are %+v (%v)", readings, checkErr)
			}

			if readings[0].Passed != tc.passes {
				t.Errorf("the reading passed: %t, and should have: %t (%s)", readings[0].Passed, tc.passes, readings[0].Reason)
			}
		})
	}
}

func TestReady(t *testing.T) {
	fixture := newFixture(t)

	if readyErr := fixture.driver.Ready(t.Context(), fixture.target); readyErr != nil {
		t.Errorf("the target is not ready: %v", readyErr)
	}

	var spec map[string]any
	_ = json.Unmarshal(fixture.target.Spec, &spec)
	spec["api_key"] = "wrong"

	readyErr := fixture.driver.Ready(t.Context(), targetOf(spec))
	if readyErr == nil {
		t.Fatal("a target with a wrong key is ready")
	}

	var user *sdk.UserError
	if errors.As(readyErr, &user) || !strings.Contains(readyErr.Error(), "controller") {
		t.Errorf("a refusal of the controller reads as the configuration's: %v", readyErr)
	}
}

func TestOneClientPerTarget(t *testing.T) {
	fixture := newFixture(t)
	unit := labUnit(fixture)

	for range 3 {
		fixture.plan(unit)
	}

	if got := fixture.connects.Load(); got != 1 {
		t.Errorf("three plans built %d clients", got)
	}

	var spec map[string]any
	_ = json.Unmarshal(fixture.target.Spec, &spec)
	spec["insecure_skip_tls_verify"] = true
	unit.Target = targetOf(spec)
	fixture.plan(unit)

	if got := fixture.connects.Load(); got != 2 {
		t.Errorf("a changed target spec left %d clients built, and needs a new one", got)
	}
}

func TestPluginOffersTheDriver(t *testing.T) {
	plugin := buckle.New(buckle.WithVersion("1.2.3")).Plugin()

	if plugin.Version != "1.2.3" || len(plugin.Drivers) != 1 || plugin.Drivers[0].Name != buckle.DriverName {
		t.Fatalf("the plugin is %+v", plugin)
	}

	for _, schema := range []string{plugin.Drivers[0].UnitSchema, plugin.Drivers[0].TargetSchema} {
		if !json.Valid([]byte(schema)) {
			t.Errorf("a schema is not JSON: %s", schema)
		}
	}
}
