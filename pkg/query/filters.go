package query

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/filter"
)

// parseFilterFor parses and validates a filter expression for a listing.
// The example fits the listed objects and goes into the advice; the sample
// is a zero value of the listed type (api.Client{}, api.Device{}, ...),
// whose fields tell which comparisons make sense.
func parseFilterFor(expression string, fields []string, command, example string, sample any) (filter.Filter, humane.Error) {
	parsed, parseErr := filter.Parse(expression)
	if parseErr != nil {
		// The parser's message says what is wrong with the filter; this
		// layer only knows better advice, for the listing at hand. It
		// repeats the message instead of adding a second one above it.
		return filter.Filter{}, humane.Wrap(parseErr, parseErr.Error(),
			fmt.Sprintf("Write terms as field=value, separated by commas, for example `%s --filter '%s'`.", command, example),
			fmt.Sprintf("Fields: %s.", strings.Join(fields, ", ")))
	}

	if validateErr := filter.Validate(parsed, fields); validateErr != nil {
		return filter.Filter{}, validateErr
	}

	record, recordErr := recordOf(populated(sample))
	if recordErr != nil {
		return filter.Filter{}, recordErr
	}

	if checkErr := filter.Check(parsed, record); checkErr != nil {
		return filter.Filter{}, checkErr
	}

	return parsed, nil
}

// recordOf converts a listed object into the record a filter matches. A
// device gets its uptime as a duration next to the uptimeSeconds of its JSON
// form, so that `uptime>1d` works.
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

// populated returns a copy of a zero api value with every field set to a
// non-zero value of its type, nested structs, pointers and slices included.
// Its record then holds every field, also the ones that are omitted when
// empty, each with a value of the right type.
func populated(sample any) any {
	filled := reflect.New(reflect.TypeOf(sample)).Elem()
	fill(filled)

	return filled.Interface()
}

// fill sets a settable value, and everything below it, to something that
// is not the zero value. Times are left alone: they are structs to
// reflection but text in a record.
func fill(value reflect.Value) {
	if value.Type() == reflect.TypeFor[time.Time]() {
		return
	}

	switch value.Kind() { //nolint:exhaustive // kinds the api types do not use stay zero
	case reflect.String:
		value.SetString("sample")
	case reflect.Bool:
		value.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		value.SetInt(1)
	case reflect.Float32, reflect.Float64:
		value.SetFloat(1)
	case reflect.Pointer:
		value.Set(reflect.New(value.Type().Elem()))
		fill(value.Elem())
	case reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		fill(value.Index(0))
	case reflect.Struct:
		for _, field := range value.Fields() {
			if field.CanSet() {
				fill(field)
			}
		}
	}
}
