package output

import (
	"encoding/json"
	"io"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// jsonIndent is the indentation of one nesting level in JSON output.
const jsonIndent = "  "

// WriteJSON writes value as JSON indented by two spaces and terminated by a
// newline. Characters such as <, > and & are written literally, not as
// \u escapes, so URLs and names stay readable.
func WriteJSON(w io.Writer, value any) humane.Error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", jsonIndent)
	encoder.SetEscapeHTML(false)

	if encodeErr := encoder.Encode(value); encodeErr != nil {
		return humane.Wrap(
			encodeErr,
			"The output could not be written as JSON.",
			"Check that the output stream is writable, for example that the disk is not full and the pipe is still open.",
			"Try `--output yaml` or `--output text` to see whether the problem is specific to JSON.",
		)
	}

	return nil
}
