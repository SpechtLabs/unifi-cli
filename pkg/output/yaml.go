package output

import (
	"io"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.yaml.in/yaml/v4"
)

// yamlIndent is the indentation of one nesting level in YAML output.
const yamlIndent = 2

// yamlUnlimitedWidth turns off line folding: a long value stays on one line,
// so output is stable under grep and diff.
const yamlUnlimitedWidth = -1

// WriteYAML writes value as one YAML document indented by two spaces. Field
// names follow the `yaml` struct tags, and time.Duration values are written
// in their readable form ("1h30m0s") rather than as nanoseconds.
func WriteYAML(w io.Writer, value any) humane.Error {
	return writeYAMLStream(w, []any{value})
}

// writeYAMLStream writes each value as one document of a YAML stream. The
// encoder separates consecutive documents with `---`.
func writeYAMLStream(w io.Writer, values []any) humane.Error {
	if len(values) == 0 {
		return nil
	}

	encoder, encoderErr := yaml.NewDumper(w, yaml.WithV3Defaults(), yaml.WithIndent(yamlIndent), yaml.WithLineWidth(yamlUnlimitedWidth))
	if encoderErr != nil {
		return yamlError(encoderErr)
	}

	for _, value := range values {
		if encodeErr := encodeYAML(encoder, value); encodeErr != nil {
			return encodeErr
		}
	}

	if closeErr := encoder.Close(); closeErr != nil {
		return yamlError(closeErr)
	}

	return nil
}

// encodeYAML converts one value to a node tree and writes it as a document.
func encodeYAML(encoder *yaml.Dumper, value any) humane.Error {
	node, nodeErr := toNode(value)
	if nodeErr != nil {
		return yamlError(nodeErr)
	}

	if encodeErr := encoder.Dump(node); encodeErr != nil {
		return yamlError(encodeErr)
	}

	return nil
}

// yamlError wraps an encoding failure with advice for the user.
func yamlError(cause error) humane.Error {
	return humane.Wrap(
		cause,
		"The output could not be written as YAML.",
		"Check that the output stream is writable, for example that the disk is not full and the pipe is still open.",
		"Try `--output json` or `--output text` to see whether the problem is specific to YAML.",
	)
}
