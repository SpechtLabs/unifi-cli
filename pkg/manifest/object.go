package manifest

import (
	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// PlanObject plans the step for one desired manifest against the existing
// objects of its kind, with the checks of MakePlan but for references to
// other objects: a caller that resolves those itself, such as a driver that
// creates what they point to in an earlier step, plans one object at a time.
// The step is unchanged, a create or an update; pruning is the caller's.
func PlanObject(descriptor resource.Descriptor, wanted api.Manifest, existing []api.Manifest) (Step, humane.Error) {
	indexes := Candidates(descriptor, wanted, existing)
	if len(indexes) > 1 {
		return Step{}, ambiguousError(descriptor, wanted, existing, indexes)
	}

	index := -1
	if len(indexes) == 1 {
		index = indexes[0]
	}

	return planOne(descriptor, wanted, existing, index)
}

// ReferenceKind returns the kind of object a field of this name refers to by
// its identifier, such as the network of "networkId", wherever it occurs in
// a spec.
func ReferenceKind(key string) (api.Kind, bool) {
	kind, isReference := referenceKeys[key]

	return kind, isReference
}
