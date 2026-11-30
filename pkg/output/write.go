package output

import (
	"fmt"
	"io"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// WriteDocuments writes several values in a structured format: as one JSON
// array, or as a YAML stream with one document per value separated by `---`.
// No values produce `[]` in JSON and no output in YAML. A format that is not
// structured fails with a cause of UnstructuredFormatError.
func WriteDocuments(w io.Writer, format Format, values []any) humane.Error {
	switch format {
	case JSON:
		return writeJSONArray(w, values)
	case YAML:
		return writeYAMLStream(w, values)
	}

	return humane.Wrap(
		UnstructuredFormatError{Format: format},
		fmt.Sprintf("The output format %q cannot hold a list of documents.", string(format)),
		"Use `--output json` for a JSON array or `--output yaml` for a multi-document YAML stream.",
	)
}

// writeJSONArray writes the values as one JSON array, `[]` when there are
// none.
func writeJSONArray(w io.Writer, values []any) humane.Error {
	if values == nil {
		values = []any{}
	}

	return WriteJSON(w, values)
}
