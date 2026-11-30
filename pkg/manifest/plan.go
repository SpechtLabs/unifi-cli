package manifest

import (
	"context"
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// Action is what applying does to one object.
type Action string

// The actions of a plan.
const (
	ActionCreate    Action = "create"
	ActionUpdate    Action = "update"
	ActionDelete    Action = "delete"
	ActionUnchanged Action = "unchanged"
)

// Step is the planned action for one object.
type Step struct {
	// Action is what will happen to the object.
	Action Action `json:"action" yaml:"action"`

	// Kind is the object's kind.
	Kind api.Kind `json:"kind" yaml:"kind"`

	// Name is the object's name.
	Name string `json:"name" yaml:"name"`

	// Changes lists the differing fields of an update and every field of a
	// create.
	Changes []Change `json:"changes,omitempty" yaml:"changes,omitempty"`

	// Manifest is what will be sent to the controller: the desired manifest
	// for a create, the merged one for an update, the existing one for a
	// delete.
	Manifest api.Manifest `json:"-" yaml:"-"`

	// Descriptor describes the object's kind.
	Descriptor resource.Descriptor `json:"-" yaml:"-"`
}

// Plan is the ordered list of steps that make a site match a set of
// manifests.
type Plan struct {
	// Site is the site the plan was made for.
	Site api.Site `json:"site" yaml:"site"`

	// Steps lists the steps in execution order.
	Steps []Step `json:"steps" yaml:"steps"`

	// Warnings lists what looks wrong but does not stop the plan, such as
	// a nested field no existing object has.
	Warnings []string `json:"warnings,omitempty" yaml:"warnings,omitempty"`
}

// Count returns the number of steps with the given action.
func (plan Plan) Count(action Action) int {
	count := 0

	for _, step := range plan.Steps {
		if step.Action == action {
			count++
		}
	}

	return count
}

// Changed reports whether applying the plan would change anything.
func (plan Plan) Changed() bool {
	return plan.Count(ActionUnchanged) != len(plan.Steps)
}

// PlanOptions tunes planning.
type PlanOptions struct {
	// Prune deletes objects that exist on the site but are missing from the
	// manifests. It only considers kinds that appear in the manifests, and
	// never singleton, read-only or ephemeral kinds or objects the system
	// defines.
	Prune bool

	// Force sends top-level fields that no existing object of a kind has.
	// Without it such a field fails the plan: it is far more often a typo
	// than a field the controller knows and no object uses.
	Force bool

	// KnownFields names further top-level fields per kind that are not to
	// be taken for typos, such as the ones a command has typed flags for.
	KnownFields map[api.Kind][]string
}

// MakePlan compares the manifests with the site and returns the steps that
// reconcile the two. It only reads from the controller.
func MakePlan(ctx context.Context, client unifi.Client, site api.Site, registry resource.Registry, desired []api.Manifest, options PlanOptions) (Plan, humane.Error) {
	plan := Plan{Site: site, Steps: []Step{}}
	deletes := []Step{}

	if strayErr := checkKinds(desired, registry); strayErr != nil {
		return Plan{}, strayErr
	}

	planned := slices.DeleteFunc(registry.All(), func(descriptor resource.Descriptor) bool {
		return len(ofKind(desired, descriptor.Kind)) == 0
	})

	// Every kind the manifests touch is listed once, a few kinds at a time;
	// planning, type checks and reference checks all work from that.
	listing := newSiteListing(ctx, client, site, registry, planned)
	references := newReferenceIndex(listing)

	for _, descriptor := range planned {
		steps, pruned, warnings, kindErr := planListedKind(ctx, descriptor, ofKind(desired, descriptor.Kind), listing, references, options)
		if kindErr != nil {
			return Plan{}, kindErr
		}

		plan.Steps = append(plan.Steps, steps...)
		plan.Warnings = append(plan.Warnings, warnings...)
		deletes = append(deletes, pruned...)
	}

	// Deletes run last and in reverse catalog order, so that objects are
	// removed before the objects they reference.
	slices.Reverse(deletes)
	plan.Steps = append(plan.Steps, deletes...)

	return plan, nil
}

// planListedKind plans one kind from its listing: the steps for the wanted
// manifests, the deletions pruning adds, and the warnings.
func planListedKind(ctx context.Context, descriptor resource.Descriptor, wanted []api.Manifest, listing *siteListing, references *referenceIndex, options PlanOptions) (steps, pruned []Step, warnings []string, failure humane.Error) {
	existing, listErr := listing.existing(descriptor.Kind)
	if listErr != nil {
		return nil, nil, nil, humane.Wrap(listErr, fmt.Sprintf("The existing %s could not be listed.", descriptor.HumanPlural()),
			"Check the connection with `unifi sites get`.",
			"Run the command again; planning changes nothing on the controller.")
	}

	steps, matched, kindErr := planKind(descriptor, wanted, existing)
	if kindErr != nil {
		return nil, nil, nil, kindErr
	}

	warnings, fieldErr := checkKindFields(descriptor, wanted, existing, options)
	if fieldErr != nil {
		return nil, nil, nil, fieldErr
	}

	held := heldReferences(existing)

	for _, step := range steps {
		if referenceErr := checkReferences(ctx, references, step, held); referenceErr != nil {
			return nil, nil, nil, referenceErr
		}
	}

	if options.Prune && prunable(descriptor) {
		pruned = pruneSteps(descriptor, existing, matched)
	}

	return steps, pruned, warnings, nil
}

// checkReferences fails a step that would write a reference to an object
// the site does not have. For an update only the fields that change are
// looked at: what the object already holds is the controller's business.
func checkReferences(ctx context.Context, references *referenceIndex, step Step, held map[string]bool) humane.Error {
	switch step.Action {
	case ActionCreate:
		return references.check(ctx, step.Descriptor, step.Name, step.Manifest.Spec, held)
	case ActionUpdate:
		changed := map[string]any{}

		for _, change := range step.Changes {
			if value, present := Lookup(step.Manifest.Spec, change.Path); present {
				changed[change.Path] = value
			}
		}

		return references.checkPaths(ctx, step.Descriptor, step.Name, changed, held)
	case ActionDelete, ActionUnchanged:
	}

	return nil
}

// checkKindFields refuses manifests with top-level fields no existing object
// of the kind has, unless forced, and returns warnings for unknown nested
// fields.
func checkKindFields(descriptor resource.Descriptor, wanted, existing []api.Manifest, options PlanOptions) ([]string, humane.Error) {
	known := KnownFields(descriptor, existing, options.KnownFields[descriptor.Kind])
	warnings := []string{}

	for _, manifest := range wanted {
		label := fmt.Sprintf("%s %q", descriptor.Singular, manifest.Metadata.Name)
		check := CheckFields(manifest.Spec, known)

		if fieldErr := check.Error(label, "--force"); fieldErr != nil && !options.Force {
			return nil, fieldErr
		}

		warnings = append(warnings, check.Warnings(label)...)
	}

	return warnings, nil
}

// checkKinds fails when a manifest's kind is not one planning will look at.
// Decoded manifests always carry a catalog kind; one built otherwise must
// not be dropped in silence and reported as "nothing to change".
func checkKinds(desired []api.Manifest, registry resource.Registry) humane.Error {
	for _, document := range desired {
		descriptor, known := registry.Lookup(string(document.Kind))
		if known && descriptor.Kind == document.Kind {
			continue
		}

		advice := []string{fmt.Sprintf("Use one of: %s.", strings.Join(registry.Kinds(), ", "))}
		if known {
			advice = append([]string{fmt.Sprintf("Did you mean `kind: %s`?", descriptor.Kind)}, advice...)
		}

		return humane.New(
			fmt.Sprintf("The manifest %q has the kind %q, which cannot be planned.", document.Metadata.Name, document.Kind),
			advice...)
	}

	return nil
}

// prunable reports whether pruning may delete objects of a kind.
func prunable(descriptor resource.Descriptor) bool {
	return !descriptor.Singleton && !descriptor.ReadOnly && !descriptor.Ephemeral
}

// planKind plans the steps for the manifests of one kind. It returns which
// existing objects the manifests matched, by index.
func planKind(descriptor resource.Descriptor, wanted, existing []api.Manifest) ([]Step, map[int]bool, humane.Error) {
	steps := make([]Step, 0, len(wanted))
	matched := map[int]bool{}
	created := map[string]bool{}

	for _, manifest := range wanted {
		indexes := Candidates(descriptor, manifest, existing)
		if len(indexes) > 1 {
			return nil, nil, ambiguousError(descriptor, manifest, existing, indexes)
		}

		index := -1
		if len(indexes) == 1 {
			index = indexes[0]
		}

		identity := Identity(descriptor, manifest) + "\x1f" + manifest.Metadata.ID
		if matched[index] || (index < 0 && created[identity]) {
			return nil, nil, humane.New(
				fmt.Sprintf("The manifests define the %s %q more than once.", descriptor.Singular, manifest.Metadata.Name),
				"Remove the duplicate so that each object is defined exactly once.",
				"For objects that share a name, set metadata.id or the fields that tell them apart; `unifi export --keep-ids` writes them.")
		}

		if index >= 0 {
			matched[index] = true
		} else {
			created[identity] = true
		}

		step, stepErr := planOne(descriptor, manifest, existing, index)
		if stepErr != nil {
			return nil, nil, stepErr
		}

		steps = append(steps, step)
	}

	return steps, matched, nil
}

// planOne plans the step for one desired manifest. index is the existing
// object it matched, or negative when there is none.
func planOne(descriptor resource.Descriptor, manifest api.Manifest, existing []api.Manifest, index int) (Step, humane.Error) {
	step := Step{Kind: descriptor.Kind, Name: manifest.Metadata.Name, Descriptor: descriptor}
	label := fmt.Sprintf("%s %q", descriptor.Singular, manifest.Metadata.Name)

	if index < 0 {
		return planCreate(descriptor, manifest, step, label, existing)
	}

	actual := existing[index]
	actualSpec := withName(descriptor, actual)

	wantedSpec, secretErr := Unredact(withName(descriptor, manifest), actualSpec, label)
	if secretErr != nil {
		return Step{}, secretErr
	}

	changes := diff("", wantedSpec, actualSpec)
	if len(changes) == 0 {
		step.Action, step.Manifest = ActionUnchanged, actual
		return step, nil
	}

	if typeErr := CheckTypes(wantedSpec, actualSpec, label); typeErr != nil {
		return Step{}, typeErr
	}

	if descriptor.ReadOnly {
		return Step{}, readOnlyError(descriptor)
	}

	if IsSystem(actual) {
		return Step{}, humane.New(
			fmt.Sprintf("The %s is defined by the system and cannot be changed.", label),
			"Remove its manifest from the input, or make it equal to what the controller has.",
			"Exports leave system-defined objects out unless `--include-system` is passed.")
	}

	merged := actual
	merged.Spec = merge(actualSpec, wantedSpec)

	// An object the controller already runs is only held to its kind's
	// requirements where this plan touches them: not every controller
	// hands a stored secret back, and its absence from a read is no proof
	// that it is missing.
	if touchesRequired(descriptor, changes) {
		if requiredErr := CheckRequired(descriptor, merged.Spec, label); requiredErr != nil {
			return Step{}, requiredErr
		}
	}
	step.Action, step.Manifest, step.Changes = ActionUpdate, merged, RedactChanges(changes)

	return step, nil
}

// touchesRequired reports whether changes concern a field one of the kind's
// requirements is about.
func touchesRequired(descriptor resource.Descriptor, changes []Change) bool {
	for _, requirement := range descriptor.Required {
		for _, change := range changes {
			if change.Path == requirement.Path || change.Path == requirement.WhenPath {
				return true
			}
		}
	}

	return false
}

// planCreate plans the creation of an object that does not exist yet.
func planCreate(descriptor resource.Descriptor, manifest api.Manifest, step Step, label string, existing []api.Manifest) (Step, humane.Error) {
	if descriptor.Singleton {
		return Step{}, humane.New(
			fmt.Sprintf("The %s does not exist on the controller and cannot be created.", label),
			fmt.Sprintf("List the existing ones with `unifi %s get`.", commandOf(descriptor)),
			"Remove the manifest, or correct its metadata.name.")
	}

	if descriptor.ReadOnly {
		return Step{}, readOnlyError(descriptor)
	}

	spec, secretErr := Unredact(withName(descriptor, manifest), nil, "new "+label)
	if secretErr != nil {
		return Step{}, secretErr
	}

	if requiredErr := CheckRequired(descriptor, spec, "new "+label); requiredErr != nil {
		return Step{}, requiredErr
	}

	// Without a schema, an object the controller already has is the best
	// reference for what its fields hold.
	if len(existing) > 0 {
		if typeErr := CheckTypes(spec, existing[0].Spec, "new "+label); typeErr != nil {
			return Step{}, typeErr
		}
	}

	desired := manifest
	desired.Metadata.ID = ""
	desired.Spec = spec
	step.Action, step.Manifest = ActionCreate, desired

	fields := normalizeMap(spec)
	delete(fields, descriptor.NameField)
	step.Changes = RedactChanges(Compare(nil, fields))

	return step, nil
}

// pruneSteps plans the deletion of the existing objects no manifest matched.
// Objects the system defines are never deleted.
func pruneSteps(descriptor resource.Descriptor, existing []api.Manifest, matched map[int]bool) []Step {
	steps := []Step{}

	for index, actual := range existing {
		if matched[index] || IsSystem(actual) || IsUndeletable(actual) {
			continue
		}

		steps = append(steps, Step{
			Action: ActionDelete, Kind: descriptor.Kind, Name: actual.Metadata.Name,
			Manifest: actual, Descriptor: descriptor,
		})
	}

	return steps
}

// withName returns a manifest's spec with the kind's name field set from
// metadata.name, so that the name in the envelope is authoritative.
func withName(descriptor resource.Descriptor, manifest api.Manifest) map[string]any {
	spec := normalizeMap(manifest.Spec)
	if spec == nil {
		spec = map[string]any{}
	}

	if descriptor.NameField != "" {
		spec[descriptor.NameField] = manifest.Metadata.Name
	}

	return spec
}

// ofKind returns the manifests of one kind in their given order.
func ofKind(manifests []api.Manifest, kind api.Kind) []api.Manifest {
	matching := []api.Manifest{}

	for _, manifest := range manifests {
		if manifest.Kind == kind {
			matching = append(matching, manifest)
		}
	}

	return matching
}

// sameName compares two object names the way the controller treats them.
func sameName(left, right string) bool {
	return strings.EqualFold(strings.TrimSpace(left), strings.TrimSpace(right))
}

// readOnlyError explains that a kind cannot be changed.
func readOnlyError(descriptor resource.Descriptor) humane.Error {
	return humane.New(fmt.Sprintf("The controller does not let unifi-cli change %s.", descriptor.HumanPlural()),
		"Remove the manifests of this kind from the input.")
}

// commandOf returns the subject that manages a kind, falling back to the
// plural for descriptors that name none.
func commandOf(descriptor resource.Descriptor) string {
	if descriptor.Command != "" {
		return descriptor.Command
	}

	return descriptor.Plural
}
