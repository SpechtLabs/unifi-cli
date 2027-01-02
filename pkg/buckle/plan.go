package buckle

import (
	"context"
	"fmt"
	"slices"

	sdk "github.com/SierraSoftworks/buckle/sdk/go"
	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
)

// plan says what has to be done for the site to hold the unit's objects as
// the unit has them, in the unit's order, and changes nothing. Of a removed
// unit, it deletes the objects in the reverse order.
func (driver *Driver) plan(ctx context.Context, unit *sdk.Unit) ([]sdk.Step, humane.Error) {
	site, connectErr := driver.connect(ctx, unit.Target)
	if connectErr != nil {
		return nil, humane.Wrap(connectErr, fmt.Sprintf("The unit %s can't be planned.", unit.Path),
			"Planning changes nothing; it is tried again.")
	}

	objects, objectsErr := driver.objects(unit, site.site)
	if objectsErr != nil {
		return nil, humane.Wrap(objectsErr, fmt.Sprintf("The unit %s can't be planned.", unit.Path),
			"Correct the unit, and commit it again.")
	}

	look := newLookup(site, driver.options.registry)

	if unit.Removed {
		return driver.removal(ctx, look, objects)
	}

	dropped, droppedErr := driver.dropped(ctx, unit, site.site, objects)
	if droppedErr != nil {
		return nil, humane.Wrap(droppedErr, fmt.Sprintf("The unit %s can't be planned.", unit.Path),
			"Planning changes nothing; it is tried again.")
	}

	steps := []sdk.Step{}

	for _, wanted := range objects {
		step, changed, stepErr := driver.planObject(ctx, look, wanted)
		if stepErr != nil {
			return nil, humane.Wrap(stepErr, fmt.Sprintf("The unit %s can't be planned.", unit.Path),
				"Correct "+wanted.label()+" in the unit, or the controller's object.")
		}

		if changed {
			steps = append(steps, step)
		}
	}

	deletions, removalErr := driver.removal(ctx, look, dropped)
	if removalErr != nil {
		return nil, humane.Wrap(removalErr, fmt.Sprintf("The unit %s can't be planned.", unit.Path),
			"Correct the unit, or the controller's objects.")
	}

	return append(steps, deletions...), nil
}

// dropped returns the objects that the unit had when it was applied last and
// has no more, in the order it had them. A renamed object is one of them.
// They are deleted after the unit's other steps, so that an object that now
// refers to another one has moved off it first.
func (driver *Driver) dropped(ctx context.Context, unit *sdk.Unit, site api.Site, objects []object) ([]object, humane.Error) {
	applied, appliedErr := unit.Applied(ctx)
	if appliedErr != nil {
		return nil, humane.Wrap(appliedErr, "Buckle did not say what the unit held when it was applied last.",
			"Check that the Buckle server answers.")
	}

	if applied == nil {
		return nil, nil
	}

	before, beforeErr := driver.objects(applied, site)
	if beforeErr != nil {
		return nil, humane.Wrap(beforeErr, "The unit as it was applied last can't be read, so what it dropped is not known.",
			"Delete what it dropped with unifi-cli.")
	}

	kept := map[string]bool{}
	for _, wanted := range objects {
		kept[wanted.stepID()] = true
	}

	gone := []object{}

	for _, had := range before {
		if !kept[had.stepID()] {
			gone = append(gone, had)
		}
	}

	return gone, nil
}

// planObject plans the step that creates or updates one object, if it
// needs one.
func (driver *Driver) planObject(ctx context.Context, look *lookup, wanted object) (sdk.Step, bool, humane.Error) {
	existing, existingErr := driver.existing(ctx, look, wanted)
	if existingErr != nil {
		return sdk.Step{}, false, humane.Wrap(existingErr, capitalize(wanted.label())+" can't be compared with the site.",
			"Check that the controller answers.")
	}

	resolved := wanted.manifest
	resolved.Spec, _ = look.resolve(ctx, resolved.Spec)

	planned, planErr := manifest.PlanObject(wanted.descriptor, resolved, existing)
	if planErr != nil {
		return sdk.Step{}, false, planErr
	}

	step := sdk.Step{ID: wanted.stepID(), Do: driver.write(look.connection, wanted, planned)}

	switch planned.Action {
	case manifest.ActionCreate:
		step.Kind, step.Summary = sdk.Create, "Create "+wanted.label()
		step.Diff = look.diff(ctx, nil, planned.Manifest.Spec)
	case manifest.ActionUpdate:
		step.Kind, step.Summary = sdk.Update, "Change "+wanted.label()
		step.Diff = look.diff(ctx, existing[0].Spec, planned.Manifest.Spec)
	case manifest.ActionDelete, manifest.ActionUnchanged:
		return sdk.Step{}, false, nil
	}

	return step, true, nil
}

// existing returns the object the manifest means, complete, or nothing when
// the site has none yet. It is found by name in one list, and only it is
// read in full.
func (driver *Driver) existing(ctx context.Context, look *lookup, wanted object) ([]api.Manifest, humane.Error) {
	summaries, listErr := look.summaries(ctx, wanted.descriptor)
	if listErr != nil {
		return nil, controllerFailure(listErr)
	}

	candidates := manifest.Candidates(wanted.descriptor, wanted.manifest, summaries)

	switch len(candidates) {
	case 0:
		return nil, nil
	case 1:
		complete, getErr := look.connection.client.GetResource(ctx, look.connection.site, wanted.descriptor, summaries[candidates[0]].Metadata.ID)
		if getErr != nil {
			return nil, controllerFailure(getErr)
		}

		return []api.Manifest{complete}, nil
	}

	// Planning explains which objects the manifest could mean.
	return summaries, nil
}

// write is the Do of a create or an update. References to objects that an
// earlier step made are resolved now, when their IDs are known.
func (driver *Driver) write(site connection, wanted object, planned manifest.Step) func(context.Context) error {
	return func(ctx context.Context) error {
		sent := planned.Manifest

		spec, resolveErr := newLookup(site, driver.options.registry).resolveNow(ctx, wanted, sent.Spec)
		if resolveErr != nil {
			return forSDK(resolveErr)
		}

		sent.Spec = spec

		var writeErr humane.Error
		if planned.Action == manifest.ActionCreate {
			_, writeErr = site.client.CreateResource(ctx, site.site, wanted.descriptor, sent)
		} else {
			_, writeErr = site.client.UpdateResource(ctx, site.site, wanted.descriptor, sent)
		}

		if writeErr != nil {
			return forSDK(controllerFailure(writeErr))
		}

		return nil
	}
}

// removal plans the deletion of a removed unit's objects, the last one
// first, so that an object goes before the objects it refers to. Objects the
// site no longer has need nothing, and objects the controller defines itself
// are left.
func (driver *Driver) removal(ctx context.Context, look *lookup, objects []object) ([]sdk.Step, humane.Error) {
	steps := []sdk.Step{}

	for _, removed := range slices.Backward(objects) {
		summaries, listErr := look.summaries(ctx, removed.descriptor)
		if listErr != nil {
			return nil, controllerFailure(listErr)
		}

		candidates := manifest.Candidates(removed.descriptor, removed.manifest, summaries)
		if len(candidates) > 1 {
			return nil, humane.New(
				fmt.Sprintf("The site has %d objects that could be %s, so none of them is deleted.", len(candidates), removed.label()),
				"Delete the one that the unit made with `unifi "+removed.descriptor.Command+" delete`.")
		}

		if len(candidates) == 0 {
			continue
		}

		existing := summaries[candidates[0]]
		if manifest.IsSystem(existing) || manifest.IsUndeletable(existing) {
			continue
		}

		steps = append(steps, sdk.Step{
			ID: removed.stepID(), Kind: sdk.Delete,
			Summary: "Delete " + removed.label(),
			Do:      driver.delete(look.connection, removed, existing.Metadata.ID),
		})
	}

	return steps, nil
}

// delete is the Do of a deletion.
func (driver *Driver) delete(site connection, removed object, id string) func(context.Context) error {
	return func(ctx context.Context) error {
		if deleteErr := site.client.DeleteResource(ctx, site.site, removed.descriptor, id); deleteErr != nil {
			return forSDK(controllerFailure(deleteErr))
		}

		return nil
	}
}
