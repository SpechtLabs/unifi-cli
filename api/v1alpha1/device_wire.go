package v1alpha1

import (
	"encoding/json"
	"reflect"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// uptimeField is the Go name of the one Device field whose machine-readable
// form differs from its Go form.
const uptimeField = "Uptime"

// MarshalJSON writes the device with its uptime as whole seconds, so that
// JSON and YAML agree on one unit that is named in the field: uptimeSeconds.
// Without it JSON would carry nanoseconds and YAML a string like "989h0m0s".
func (device Device) MarshalJSON() ([]byte, error) {
	return json.Marshal(device.wire())
}

// MarshalYAML writes the device the way MarshalJSON does. It never fails;
// the error is part of the YAML library's Marshaler signature.
func (device Device) MarshalYAML() (any, error) {
	return device.wire(), nil
}

// UnmarshalJSON reads what MarshalJSON writes.
func (device *Device) UnmarshalJSON(data []byte) error {
	// plain has the fields of Device without its methods, which keeps the
	// decoder from calling this function again. It reads the count of
	// seconds into the duration field, which is then scaled.
	type plain Device

	decoded := plain{}
	if decodeErr := json.Unmarshal(data, &decoded); decodeErr != nil {
		return humane.Wrap(decodeErr, "A device could not be read from JSON.",
			"Check that the document is what `unifi devices get --output json` prints: the uptime is `uptimeSeconds`, a whole number of seconds.")
	}

	decoded.Uptime *= time.Second
	*device = Device(decoded)

	return nil
}

// wire returns the device as a value of a struct type that has the fields
// and tags of Device, except that the uptime is an integer count of seconds.
// The type is derived from Device, so a field added there cannot be
// forgotten here.
func (device Device) wire() any {
	source := reflect.ValueOf(device)
	fields := reflect.VisibleFields(source.Type())

	for index := range fields {
		if fields[index].Name == uptimeField {
			fields[index].Type = reflect.TypeFor[int64]()
		}
	}

	converted := reflect.New(reflect.StructOf(fields)).Elem()

	for index, field := range fields {
		if field.Name == uptimeField {
			converted.Field(index).SetInt(int64(device.Uptime / time.Second))

			continue
		}

		converted.Field(index).Set(source.Field(index))
	}

	return converted.Interface()
}
