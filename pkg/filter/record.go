package filter

import (
	"encoding/json"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// Record converts a value into the generic record a Filter matches against
// by encoding it to JSON and decoding it into a map. The record's field
// names are therefore the value's JSON field names, and numbers are float64.
// The value must encode to a JSON object.
func Record(value any) (map[string]any, humane.Error) {
	encoded, encodeErr := json.Marshal(value)
	if encodeErr != nil {
		return nil, humane.Wrap(
			encodeErr,
			"The value could not be converted into a record for filtering.",
			"Run the command without `--filter` to see whether the data itself is intact.",
			"Report this at https://github.com/spechtlabs/unifi-cli/issues if it persists; the data type cannot be encoded as JSON.",
		)
	}

	record := map[string]any{}
	if decodeErr := json.Unmarshal(encoded, &record); decodeErr != nil {
		return nil, humane.Wrap(
			decodeErr,
			"The value is not an object and cannot be filtered by field.",
			"Run the command without `--filter`.",
			"Report this at https://github.com/spechtlabs/unifi-cli/issues if it persists; only objects with named fields can be filtered.",
		)
	}

	return record, nil
}
