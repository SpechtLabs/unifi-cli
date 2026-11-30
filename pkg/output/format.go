// Package output implements the `--output` contract of unifi-cli: the set of
// output formats a command accepts and the encoders behind the structured
// ones.
//
// Text and Wide are human-readable and rendered by the TUI components; this
// package only names them. JSON and YAML are machine-readable: the writers
// here emit the value and nothing else, so stdout can be piped into `jq`,
// `yq` or `unifi apply` unchanged.
//
//	format.go  the Format enum and its parser
//	errors.go  the typed errors callers match on
//	json.go    the JSON writer
//	yaml.go    the YAML writer
//	write.go   the multi-document writer
package output

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// Format is one value of the `--output` flag.
type Format string

// The output formats.
const (
	// Text is the default human-readable rendering.
	Text Format = "text"

	// Wide is the human-readable rendering with additional columns.
	Wide Format = "wide"

	// JSON is machine-readable JSON.
	JSON Format = "json"

	// YAML is machine-readable YAML.
	YAML Format = "yaml"
)

// tableAlias is accepted by ParseFormat as another spelling of Text.
const tableAlias = "table"

// Formats returns the canonical values of the `--output` flag in the order
// they are documented, for help texts and shell completion.
func Formats() []string {
	return []string{string(Text), string(Wide), string(JSON), string(YAML)}
}

// ParseFormat turns the value of the `--output` flag into a Format. It
// ignores case and surrounding space, treats an empty value as Text, and
// accepts "table" as an alias of Text. An unknown value fails with a cause of
// UnknownFormatError.
func ParseFormat(value string) (Format, humane.Error) {
	normalized := strings.ToLower(strings.TrimSpace(value))

	switch normalized {
	case "", string(Text), tableAlias:
		return Text, nil
	case string(Wide):
		return Wide, nil
	case string(JSON):
		return JSON, nil
	case string(YAML), "yml":
		return YAML, nil
	}

	return "", humane.Wrap(
		UnknownFormatError{Value: value},
		fmt.Sprintf("The output format %q is not supported.", value),
		fmt.Sprintf("Use one of the valid output formats: %s.", strings.Join(Formats(), ", ")),
		"Pass the format with `--output`, for example `--output json`.",
	)
}

// Structured reports whether the format is machine-readable, which means the
// command must write the bare value without decoration, hints or color.
func (format Format) Structured() bool {
	return format == JSON || format == YAML
}

// String returns the format as it is spelled on the command line.
func (format Format) String() string {
	return string(format)
}
