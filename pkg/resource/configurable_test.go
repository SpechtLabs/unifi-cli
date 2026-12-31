package resource_test

import (
	"slices"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// A kind that names its configuration only works when everything else it
// declares refers to a field that ends up in its manifests.
func TestConfigurableKindsAreConsistent(t *testing.T) {
	t.Parallel()

	for _, descriptor := range resource.Builtin().All() {
		if len(descriptor.Configurable) == 0 {
			if len(descriptor.KeyedLists) > 0 {
				t.Errorf("%s has keyed lists, which only kinds with Configurable fields support", descriptor.Kind)
			}

			continue
		}

		if !slices.Contains(descriptor.Configurable, descriptor.NameField) {
			t.Errorf("%s does not list its name field %q as configurable", descriptor.Kind, descriptor.NameField)
		}

		for field := range descriptor.KeyedLists {
			if !slices.Contains(descriptor.Configurable, field) {
				t.Errorf("%s keys the list %q, which is not configurable", descriptor.Kind, field)
			}
		}

		for _, field := range descriptor.Fields {
			if !slices.Contains(descriptor.Configurable, field) {
				t.Errorf("%s declares the field %q, which is not configurable", descriptor.Kind, field)
			}
		}
	}
}

func TestDevicesAreFixedAndReadElsewhere(t *testing.T) {
	t.Parallel()

	device, _ := resource.Builtin().Lookup(string(resource.KindDevice))
	if !device.Fixed() || device.ReadPath() != "stat/device" || device.Path != "rest/device" {
		t.Errorf("device: fixed = %t, read path = %q, path = %q", device.Fixed(), device.ReadPath(), device.Path)
	}

	network, _ := resource.Builtin().Lookup(string(resource.KindNetwork))
	if network.Fixed() || network.ReadPath() != network.Path {
		t.Errorf("network: fixed = %t, read path = %q", network.Fixed(), network.ReadPath())
	}
}
