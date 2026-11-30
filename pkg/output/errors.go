package output

import "fmt"

// UnknownFormatError reports a value of `--output` that names no format.
type UnknownFormatError struct {
	// Value is the rejected value as the user typed it.
	Value string
}

// Error implements error.
func (unknownFormatError UnknownFormatError) Error() string {
	return fmt.Sprintf("Unknown output format %q.", unknownFormatError.Value)
}

// UnstructuredFormatError reports that a structured writer was asked to
// render a human-readable format.
type UnstructuredFormatError struct {
	// Format is the format that has no structured encoding.
	Format Format
}

// Error implements error.
func (unstructuredFormatError UnstructuredFormatError) Error() string {
	return fmt.Sprintf("The output format %q has no structured encoding.", string(unstructuredFormatError.Format))
}
