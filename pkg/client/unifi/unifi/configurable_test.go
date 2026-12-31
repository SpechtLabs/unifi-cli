package unifi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// switchManifest returns the manifest of the core switch and the descriptor of its kind.
func (fixture *fixture) switchManifest() (api.Manifest, resource.Descriptor) {
	fixture.t.Helper()

	descriptor, _ := resource.Builtin().Lookup(string(resource.KindDevice))

	manifests, err := fixture.client.ListResources(fixture.t.Context(), fixture.site, descriptor)
	if err != nil {
		fixture.t.Fatalf("ListResources() error = %v", err)
	}

	index := slices.IndexFunc(manifests, func(candidate api.Manifest) bool { return candidate.Metadata.Name == "Core Switch" })
	if index < 0 {
		fixture.t.Fatal("the fixture has no core switch")
	}

	return manifests[index], descriptor
}

// entries reads a keyed list of a manifest.
func entries(t *testing.T, manifest api.Manifest, field string) map[string]any {
	t.Helper()

	found, isMap := manifest.Spec[field].(map[string]any)
	if !isMap {
		t.Fatalf("%s = %#v, want a map", field, manifest.Spec[field])
	}

	return found
}

func TestDeviceManifestsHoldOnlyConfiguration(t *testing.T) {
	t.Parallel()

	manifest, descriptor := newFixture(t).switchManifest()

	for field := range manifest.Spec {
		if !slices.Contains(descriptor.Configurable, field) {
			t.Errorf("the spec holds the observed field %q", field)
		}
	}

	for name, value := range entries(t, manifest, "port_overrides") {
		override, isObject := value.(map[string]any)
		if _, repeated := override["port_idx"]; !isObject || repeated {
			t.Errorf("port %s = %#v, want an object without port_idx", name, value)
		}
	}
}

func TestUpdateDeviceKeepsTheOtherPorts(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	manifest, descriptor := fixture.switchManifest()
	before := maps.Clone(entries(t, manifest, "port_overrides"))

	if len(before) < 2 {
		t.Fatalf("the fixture has %d overrides, want several", len(before))
	}

	changed := slices.Sorted(maps.Keys(before))[0]
	override := maps.Clone(before[changed].(map[string]any))
	override["name"] = "Renamed"
	entries(t, manifest, "port_overrides")[changed] = override

	if _, err := fixture.client.UpdateResource(t.Context(), fixture.site, descriptor, manifest); err != nil {
		t.Fatalf("UpdateResource() error = %v", err)
	}

	stored, _ := fixture.switchManifest()
	after := entries(t, stored, "port_overrides")

	if len(after) != len(before) {
		t.Fatalf("%d overrides after the update, want %d", len(after), len(before))
	}

	for name, want := range before {
		got := after[name].(map[string]any)
		if name == changed {
			want = override
		}

		if !maps.EqualFunc(got, want.(map[string]any), func(left, right any) bool { return left == right }) {
			t.Errorf("port %s = %v, want %v", name, got, want)
		}
	}
}

func TestUpdateDeviceAddsAndRemovesPortOverrides(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	manifest, descriptor := fixture.switchManifest()
	ports := entries(t, manifest, "port_overrides")
	removed := slices.Sorted(maps.Keys(ports))[0]

	added := ""
	for _, candidate := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"} {
		if _, taken := ports[candidate]; !taken {
			added = candidate

			break
		}
	}

	if added == "" {
		t.Fatal("the fixture has an override for every port")
	}

	delete(ports, removed)
	ports[added] = map[string]any{"name": "New"}

	if _, err := fixture.client.UpdateResource(t.Context(), fixture.site, descriptor, manifest); err != nil {
		t.Fatalf("UpdateResource() error = %v", err)
	}

	stored, _ := fixture.switchManifest()
	after := entries(t, stored, "port_overrides")

	if _, present := after[removed]; present {
		t.Errorf("port %s still has its override", removed)
	}

	if override, _ := after[added].(map[string]any); override["name"] != "New" {
		t.Errorf("port %s = %v, want the new override", added, after[added])
	}
}

func TestUpdateDeviceSetsAStaticAddress(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	manifest, descriptor := fixture.switchManifest()
	manifest.Spec["config_network"] = map[string]any{
		"type": "static", "ip": "192.168.99.5", "netmask": "255.255.255.0", "gateway": "192.168.99.1", "bonding_enabled": false,
	}

	if _, err := fixture.client.UpdateResource(t.Context(), fixture.site, descriptor, manifest); err != nil {
		t.Fatalf("UpdateResource() error = %v", err)
	}

	stored, _ := fixture.switchManifest()
	if network, _ := stored.Spec["config_network"].(map[string]any); network["ip"] != "192.168.99.5" {
		t.Errorf("config_network = %v", network)
	}
}

func TestUpdateDeviceRefusals(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		change func(spec map[string]any)
		want   string
	}{
		{name: "removed field", change: func(spec map[string]any) { delete(spec, "led_override") }, want: "led_override"},
		{name: "port the device lacks", change: func(spec map[string]any) {
			spec["port_overrides"].(map[string]any)["999"] = map[string]any{"name": "Nowhere"}
		}, want: "999"},
		{name: "list instead of a map", change: func(spec map[string]any) { spec["port_overrides"] = []any{} }, want: "not a map"},
		{name: "port that is no object", change: func(spec map[string]any) {
			spec["port_overrides"].(map[string]any)["1"] = "NAS"
		}, want: "not an object"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t)
			manifest, descriptor := fixture.switchManifest()
			test.change(manifest.Spec)

			_, err := fixture.client.UpdateResource(t.Context(), fixture.site, descriptor, manifest)
			if err == nil {
				t.Fatal("UpdateResource() succeeded, want an error")
			}

			if text := err.Display(); !strings.Contains(text, test.want) {
				t.Errorf("error = %s, want it to name %q", text, test.want)
			}
		})
	}
}

func TestUpdateDeviceKeepsTheSetOfRadios(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	descriptor, _ := resource.Builtin().Lookup(string(resource.KindDevice))

	manifests, err := fixture.client.ListResources(t.Context(), fixture.site, descriptor)
	if err != nil {
		t.Fatalf("ListResources() error = %v", err)
	}

	index := slices.IndexFunc(manifests, func(candidate api.Manifest) bool { return candidate.Spec["radio_table"] != nil })
	if index < 0 {
		t.Fatal("the fixture has no access point")
	}

	manifest := manifests[index]
	radios := entries(t, manifest, "radio_table")
	name := slices.Sorted(maps.Keys(radios))[0]
	radios[name].(map[string]any)["channel"] = int64(11)

	updated, updateErr := fixture.client.UpdateResource(t.Context(), fixture.site, descriptor, manifest)
	if updateErr != nil {
		t.Fatalf("UpdateResource() error = %v", updateErr)
	}

	if radio, _ := entries(t, updated, "radio_table")[name].(map[string]any); radio["channel"] != int64(11) {
		t.Errorf("radio %s = %v, want channel 11", name, radio)
	}

	delete(entries(t, updated, "radio_table"), name)

	if _, removeErr := fixture.client.UpdateResource(t.Context(), fixture.site, descriptor, updated); removeErr == nil {
		t.Error("removing a radio succeeded, want an error")
	}
}

func TestDevicesAreNeverCreatedOrDeleted(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	manifest, descriptor := fixture.switchManifest()

	if _, err := fixture.client.CreateResource(t.Context(), fixture.site, descriptor, manifest); err == nil {
		t.Error("CreateResource() succeeded, want an error")
	}

	if err := fixture.client.DeleteResource(t.Context(), fixture.site, descriptor, manifest.Metadata.ID); err == nil {
		t.Error("DeleteResource() succeeded, want an error")
	}
}

func TestUpdateDeviceWithoutChangesWritesNothing(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	manifest, descriptor := fixture.switchManifest()

	// A read-only key fails every write, so success means none was made.
	reader := fixture.newClient(mockcontroller.DefaultReadOnlyAPIKey)

	if _, err := reader.UpdateResource(t.Context(), fixture.site, descriptor, manifest); err != nil {
		t.Errorf("UpdateResource() without changes: error = %v", err)
	}

	manifest.Spec["led_override"] = "off"

	if _, err := reader.UpdateResource(t.Context(), fixture.site, descriptor, manifest); err == nil {
		t.Error("UpdateResource() with a read-only key succeeded, want an error")
	}
}

func TestUpdateDeviceThatIsGone(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	manifest, descriptor := fixture.switchManifest()
	manifest.Metadata.ID = "000000000000000000000000"

	if _, err := fixture.client.UpdateResource(t.Context(), fixture.site, descriptor, manifest); err == nil {
		t.Error("UpdateResource() of a missing device succeeded, want an error")
	}
}

func TestUpdateDeviceReplacesThePortOverrides(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	manifest, descriptor := fixture.switchManifest()
	manifest.Spec["port_overrides"] = map[string]any{
		"10": map[string]any{"name": "Ten"}, "9": map[string]any{"name": "Nine"}, "2": map[string]any{"name": "Two"},
	}

	if _, err := fixture.client.UpdateResource(t.Context(), fixture.site, descriptor, manifest); err != nil {
		t.Fatalf("UpdateResource() error = %v", err)
	}

	stored, _ := fixture.switchManifest()
	if got := slices.Sorted(maps.Keys(entries(t, stored, "port_overrides"))); !slices.Equal(got, []string{"10", "2", "9"}) {
		t.Errorf("ports with overrides = %v, want 2, 9 and 10", got)
	}
}
