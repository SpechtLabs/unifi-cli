package buckle

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	sdk "github.com/SierraSoftworks/buckle/sdk/go"
	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// supported are the kinds a unit may hold, with the word of a step's ID. It
// is an immutable table.
var supported = map[api.Kind]string{
	resource.KindNetwork:       "network",
	resource.KindWifiBroadcast: "wifi",
	resource.KindPortProfile:   "port-profile",
}

// unitSpec is the `spec` of a unit.
type unitSpec struct {
	// Resources are the unit's objects, applied in this order and removed in
	// the reverse one. Each is the name of a file beside unit.yaml that holds
	// manifests, or a manifest of its own.
	Resources []json.RawMessage `json:"resources"`
}

// object is one manifest of a unit, with the descriptor of its kind.
type object struct {
	manifest   api.Manifest
	descriptor resource.Descriptor
}

// label names the object in a sentence: `the network "IoT"`.
func (object object) label() string {
	return fmt.Sprintf("the %s %q", object.descriptor.Singular, object.manifest.Metadata.Name)
}

// stepID names the object in a plan: `network[IoT]`.
func (object object) stepID() string {
	return supported[object.descriptor.Kind] + "[" + object.manifest.Metadata.Name + "]"
}

// objects reads the manifests a unit lists, in their order, and refuses what
// the driver does not manage.
func (driver *Driver) objects(unit *sdk.Unit, site api.Site) ([]object, humane.Error) {
	var spec unitSpec
	if decodeErr := decodeSpec(unit.Spec, &spec, unit.Path); decodeErr != nil {
		return nil, decodeErr
	}

	if len(spec.Resources) == 0 {
		return nil, humane.New(
			fmt.Sprintf("The unit %s lists no resources.", unit.Path),
			"List the files of its manifests, such as `resources: [iot.yaml]`, or the manifests themselves.")
	}

	manifests := []api.Manifest{}

	for index, entry := range spec.Resources {
		read, readErr := driver.entry(unit, index, entry)
		if readErr != nil {
			return nil, humane.Wrap(readErr, fmt.Sprintf("The resources of the unit %s can't be read.", unit.Path),
				"Each entry of `resources` is a file beside unit.yaml or a manifest.")
		}

		manifests = append(manifests, read...)
	}

	return driver.checkObjects(unit, site, manifests)
}

// entry reads one entry of `resources`: a file, or a manifest of its own.
func (driver *Driver) entry(unit *sdk.Unit, index int, entry json.RawMessage) ([]api.Manifest, humane.Error) {
	var file string
	if json.Unmarshal(entry, &file) == nil {
		data, found := unit.Files[file]
		if !found {
			data, found = unit.Files[strings.TrimSuffix(file, ".j2")]
		}

		if !found {
			return nil, humane.New(
				fmt.Sprintf("The unit %s lists %s, which is not beside its unit.yaml.", unit.Path, file),
				"Put the file in the unit's folder, or correct its name in `resources`.")
		}

		return driver.decode(data, unit.Path+"/"+file)
	}

	var inline map[string]any
	if unmarshalErr := json.Unmarshal(entry, &inline); unmarshalErr != nil {
		return nil, humane.New(
			fmt.Sprintf("Resource %d of the unit %s is neither a file name nor a manifest.", index+1, unit.Path),
			"Give the name of a file beside unit.yaml, or a manifest with `kind`, `metadata.name` and `spec`.")
	}

	if _, present := inline["apiVersion"]; !present {
		inline["apiVersion"] = api.APIVersion
	}

	data, _ := json.Marshal(inline)

	return driver.decode(data, fmt.Sprintf("resource %d of %s", index+1, unit.Path))
}

// decode reads the manifests of one source.
func (driver *Driver) decode(data []byte, source string) ([]api.Manifest, humane.Error) {
	return manifest.Decode(bytes.NewReader(data), source, driver.options.registry)
}

// checkObjects refuses kinds the driver does not manage, manifests for
// another site and objects that are listed twice.
func (driver *Driver) checkObjects(unit *sdk.Unit, site api.Site, manifests []api.Manifest) ([]object, humane.Error) {
	objects := make([]object, 0, len(manifests))
	seen := map[string]bool{}

	for _, document := range manifests {
		descriptor, known := driver.options.registry.Lookup(string(document.Kind))
		if _, managed := supported[document.Kind]; !known || !managed {
			return nil, humane.New(
				fmt.Sprintf("The unit %s holds the %s %q, a kind the UniFi driver does not manage.", unit.Path, document.Kind, document.Metadata.Name),
				"Keep to "+kindList()+".")
		}

		if document.Metadata.Site != "" && !strings.EqualFold(document.Metadata.Site, site.Name) && !strings.EqualFold(document.Metadata.Site, site.InternalReference) {
			return nil, humane.New(
				fmt.Sprintf("The %s %q of the unit %s is for the site %q, and its target is the site %q.", descriptor.Singular, document.Metadata.Name, unit.Path, document.Metadata.Site, site.Name),
				"Leave metadata.site out: the target says which site a unit is for.")
		}

		key := string(document.Kind) + "\x00" + strings.ToLower(strings.TrimSpace(document.Metadata.Name))
		if seen[key] {
			return nil, humane.New(
				fmt.Sprintf("The unit %s lists the %s %q twice.", unit.Path, descriptor.Singular, document.Metadata.Name),
				"Keep one of them.")
		}

		seen[key] = true

		objects = append(objects, object{manifest: document, descriptor: descriptor})
	}

	return objects, nil
}

// kindList names the kinds the driver manages.
func kindList() string {
	kinds := make([]string, 0, len(supported))
	for kind := range supported {
		kinds = append(kinds, "`"+string(kind)+"`")
	}

	slices.Sort(kinds)

	return strings.Join(kinds, ", ")
}
