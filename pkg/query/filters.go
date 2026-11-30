package query

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/filter"
)

// parseFilterFor parses and validates a filter expression for a listing.
// The example fits the listed objects and goes into the advice.
func parseFilterFor(expression string, fields []string, command, example string) (filter.Filter, humane.Error) {
	parsed, parseErr := filter.Parse(expression)
	if parseErr != nil {
		// The parser's message says what is wrong with the filter; this
		// layer only knows an example for the listing at hand. It repeats
		// the message instead of adding a second one above it, and puts
		// filt-rs's advice, which is about the mistake, first.
		syntax, isSyntax := errors.AsType[filter.SyntaxError](parseErr)
		if !isSyntax {
			return filter.Filter{}, parseErr
		}

		advice := append(slices.Clone(syntax.Advice),
			fmt.Sprintf("Write a filter such as `%s --filter '%s'`.", command, example),
			fmt.Sprintf("Fields: %s.", strings.Join(fields, ", ")),
			"See "+filter.ReferenceURL+" for the filter language.")

		return filter.Filter{}, humane.Wrap(syntax, parseErr.Error(), advice...)
	}

	if validateErr := filter.Validate(parsed, fields); validateErr != nil {
		return filter.Filter{}, validateErr
	}

	return parsed, nil
}

// matches reports whether a listed object satisfies a filter.
func matches(parsed filter.Filter, value any) (bool, humane.Error) {
	record, recordErr := recordOf(value)
	if recordErr != nil {
		return false, recordErr
	}

	return parsed.Match(record)
}

// recordOf converts a listed object into the record a filter matches. A
// device gets its uptime as a duration next to the uptimeSeconds of its JSON
// form, so that `uptime > 1d` works.
func recordOf(value any) (map[string]any, humane.Error) {
	record, recordErr := filter.Record(value)
	if recordErr != nil {
		return nil, recordErr
	}

	if device, isDevice := value.(api.Device); isDevice {
		record[fieldUptime] = device.Uptime
	}

	return record, nil
}
