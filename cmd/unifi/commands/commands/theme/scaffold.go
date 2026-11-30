package theme

import (
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
	tuitheme "github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// paletteReference is the prefix of a token value that names a palette
// entry.
const paletteReference = "p:"

// fallbackAccent is the accent color scaffolded when the extended theme
// defines no primary color.
const fallbackAccent = "#4797FF"

// scaffold renders the file of a new theme that extends base. Every token is
// listed with the inherited value as a comment; only the accent color is
// active, so the file shows how palette references work.
func scaffold(name, extends string, base tuitheme.Definition) string {
	var document strings.Builder

	document.WriteString("# yaml-language-server: $schema=" + appconfig.ThemeSchemaURL + "\n")
	document.WriteString(`# A unifi-cli theme. Everything this file leaves out is inherited from the
# theme it extends, so uncomment only what you want to change.
#   preview:  unifi theme preview ` + name + `
#   select:   unifi theme use ` + name + `
apiVersion: ` + api.ConfigAPIVersion + `
kind: ` + tuitheme.KindTheme + `
name: ` + name + `
description: My own theme, based on ` + extends + `
extends: ` + extends + `

# Border style: rounded, square, thick, double or ascii.
` + commented("border", orDefault(base.Border, "rounded"), 0) + `
# Glyph set: unicode, or ascii for terminals and fonts without the symbols.
` + commented("glyphs", orDefault(base.Glyphs, "unicode"), 0) + `
# Named colors (#RRGGBB) that tokens reference as p:<name>. The palette of
# ` + extends + ` is inherited too, so its names keep working.
palette:
  accent: ` + quoted(accent(base)) + `

# Tokens for dark terminals.
dark:
  primary: p:accent
` + tokens(base.Dark, true) + `
# Tokens for light terminals.
light:
` + tokens(base.Light, false))

	return document.String()
}

// tokens lists every token of a scheme as a comment carrying the inherited
// value. The primary token is left out when the scaffold sets it.
func tokens(definition tuitheme.TokenDefinition, primarySet bool) string {
	entries := []struct {
		name  string
		value string
		note  string
	}{
		{"background", definition.Background, "the terminal background the scheme is designed for"},
		{"surface", definition.Surface, "fill of raised elements such as badges"},
		{"border", definition.Border, "borders and rules"},
		{"text", definition.Text, "primary text"},
		{"muted", definition.Muted, "secondary text"},
		{"subtle", definition.Subtle, "the least important marks"},
		{"primary", definition.Primary, "the brand color"},
		{"secondary", definition.Secondary, "the second accent"},
		{"success", definition.Success, "healthy state"},
		{"warning", definition.Warning, "degraded state"},
		{"danger", definition.Danger, "failed state"},
		{"info", definition.Info, "neutral highlights"},
	}

	var lines strings.Builder

	for _, entry := range entries {
		if entry.name == "primary" && primarySet {
			continue
		}

		line := "  # " + entry.name + ": " + quoted(entry.value)
		lines.WriteString(line + strings.Repeat(" ", max(1, tokenColumn-len(line))) + "# " + entry.note + "\n")
	}

	series := make([]string, 0, len(definition.Series))
	for _, color := range definition.Series {
		series = append(series, quoted(color))
	}

	lines.WriteString("  # series: [" + strings.Join(series, ", ") + "]\n")

	return lines.String()
}

// tokenColumn is the column the notes of the token comments align at.
const tokenColumn = 30

// commented renders `# key: value` indented by margin cells.
func commented(key, value string, margin int) string {
	return strings.Repeat(" ", margin) + "# " + key + ": " + value + "\n"
}

// accent returns the extended theme's dark primary color as #RRGGBB,
// following a palette reference.
func accent(base tuitheme.Definition) string {
	primary := base.Dark.Primary

	if name, isReference := strings.CutPrefix(primary, paletteReference); isReference {
		primary = base.Palette[name]
	}

	if primary == "" {
		return fallbackAccent
	}

	return primary
}

// quoted renders a color or palette reference as a YAML scalar. Colors start
// with `#`, which YAML would read as a comment, so they are quoted.
func quoted(value string) string {
	if strings.HasPrefix(value, paletteReference) {
		return value
	}

	return `"` + value + `"`
}

// orDefault returns value, or fallback when it is empty.
func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}

	return value
}
