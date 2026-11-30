package widget

import (
	"fmt"
	"strconv"
	"strings"
)

// Options holds the settings of one configured widget, as decoded from the
// `options` map of the dashboard configuration.
type Options map[string]any

// Int reads a whole-number option. Numbers arrive from YAML and JSON in
// several types, and from the command line as text; anything else, and a
// missing option, yields the fallback.
func (options Options) Int(name string, fallback int) int {
	switch value := options[name].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case uint64:
		return int(value) //nolint:gosec // G115: option values are small
	case float64:
		return int(value)
	case string:
		if parsed, parseErr := strconv.Atoi(strings.TrimSpace(value)); parseErr == nil {
			return parsed
		}
	}

	return fallback
}

// String reads a text option. A missing or empty option yields the
// fallback; other scalar values are formatted.
func (options Options) String(name string, fallback string) string {
	switch value := options[name].(type) {
	case nil:
		return fallback
	case string:
		if strings.TrimSpace(value) == "" {
			return fallback
		}

		return value
	default:
		return fmt.Sprint(value)
	}
}

// Bool reads a yes/no option. A missing or malformed option yields the
// fallback.
func (options Options) Bool(name string, fallback bool) bool {
	switch value := options[name].(type) {
	case bool:
		return value
	case string:
		if parsed, parseErr := strconv.ParseBool(strings.TrimSpace(value)); parseErr == nil {
			return parsed
		}
	}

	return fallback
}
