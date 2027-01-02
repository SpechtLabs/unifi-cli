package buckle

import (
	"context"
	"fmt"

	sdk "github.com/SierraSoftworks/buckle/sdk/go"
	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/manifest"
)

// check reads whether each object of the unit is on the site, and enabled
// where the unit enables it. What else differs is drift, not ill health.
func (driver *Driver) check(ctx context.Context, unit *sdk.Unit) ([]sdk.Reading, humane.Error) {
	site, connectErr := driver.connect(ctx, unit.Target)
	if connectErr != nil {
		return nil, humane.Wrap(connectErr, fmt.Sprintf("The unit %s can't be checked.", unit.Path),
			"It is checked again later.")
	}

	objects, objectsErr := driver.objects(unit, site.site)
	if objectsErr != nil {
		return nil, humane.Wrap(objectsErr, fmt.Sprintf("The unit %s can't be checked.", unit.Path),
			"Correct the unit, and commit it again.")
	}

	look := newLookup(site, driver.options.registry)
	readings := make([]sdk.Reading, 0, len(objects))

	for _, wanted := range objects {
		began := driver.options.clock()
		reading := sdk.Reading{Check: wanted.stepID()}

		summaries, listErr := look.summaries(ctx, wanted.descriptor)
		candidates := manifest.Candidates(wanted.descriptor, wanted.manifest, summaries)

		switch {
		case listErr != nil:
			reading.Unknown, reading.Reason = true, fmt.Sprintf("The %s could not be listed: %s", wanted.descriptor.HumanPlural(), listErr.Error())
		case len(candidates) != 1:
			reading.Reason = fmt.Sprintf("The site has %d objects that are %s.", len(candidates), wanted.label())
		case wanted.manifest.Spec["enabled"] == true && summaries[candidates[0]].Spec["enabled"] == false:
			reading.Reason = capitalize(wanted.label()) + " is on the site, and disabled."
		default:
			reading.Passed, reading.Reason = true, capitalize(wanted.label())+" is on the site."
		}

		reading.Took = driver.options.clock().Sub(began)
		readings = append(readings, reading)
	}

	return readings, nil
}

// ready says whether the target's controller answers and has its site.
func (driver *Driver) ready(ctx context.Context, target *sdk.Target) humane.Error {
	site, connectErr := driver.connect(ctx, target)
	if connectErr != nil {
		return humane.Wrap(connectErr, fmt.Sprintf("The target %s can't take work.", target.Name),
			"It is asked again later.")
	}

	if _, infoErr := site.client.Info(ctx); infoErr != nil {
		return controllerFailure(infoErr)
	}

	return nil
}
