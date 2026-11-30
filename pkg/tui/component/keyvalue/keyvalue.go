// Package keyvalue renders description lists: aligned "Label  value" lines
// with muted labels and toned values, optionally grouped into titled
// sections. The describe commands are built from it.
//
//	keyvalue.go  the List and its rendering
//	options.go   the functional options
package keyvalue

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// gap is the number of spaces between the label and the value column.
const gap = 2

// minValueWidth is the narrowest the value column may get before the label
// column gives up room.
const minValueWidth = 8

// Pair is one line of a list: a label and its value.
type Pair struct {
	// Label names the value. It is rendered muted.
	Label string

	// Value is the value's text. It must not contain styling. An empty
	// value renders as a placeholder; line breaks continue the value on
	// further lines.
	Value string

	// Tone colors the value. The zero value renders as plain text.
	Tone theme.Tone
}

// Section is a titled group of pairs.
type Section struct {
	// Title is the section heading. An empty title renders no heading.
	Title string

	// Pairs are the section's lines.
	Pairs []Pair
}

// Item returns a pair with a plain value.
func Item(label, value string) Pair {
	return Pair{Label: label, Value: value, Tone: theme.ToneText}
}

// Toned returns a pair with a value in a tone.
func Toned(label, value string, tone theme.Tone) Pair {
	return Pair{Label: label, Value: value, Tone: tone}
}

// List is a description list ready to render.
type List struct {
	theme   theme.Theme
	options options
}

// New returns a description list styled by a theme.
func New(listTheme theme.Theme, optionFunctions ...Option) List {
	return List{theme: listTheme, options: resolveOptions(optionFunctions)}
}

// Render lays the list out for the given width. A width of zero or less
// means unlimited.
func (list List) Render(width int) string {
	sections := list.sections()
	labelWidth := list.labelWidth(sections, width)
	lines := []string{}

	for index, section := range sections {
		if index > 0 {
			lines = append(lines, "")
		}

		if section.Title != "" {
			lines = append(lines, list.theme.Heading().Render(list.cut(section.Title, width)))
		}

		for _, pair := range section.Pairs {
			lines = append(lines, list.pair(pair, labelWidth, width)...)
		}
	}

	return format.Clamp(strings.Join(lines, "\n"), width, "")
}

// sections returns the loose pairs as a leading untitled section, followed
// by the titled sections. Empty sections are dropped.
func (list List) sections() []Section {
	sections := make([]Section, 0, len(list.options.sections)+1)
	if len(list.options.pairs) > 0 {
		sections = append(sections, Section{Pairs: list.options.pairs})
	}

	for _, section := range list.options.sections {
		if len(section.Pairs) > 0 {
			sections = append(sections, section)
		}
	}

	return sections
}

// labelWidth returns the width of the label column: the widest label,
// shrunk so the value column keeps a readable width.
func (list List) labelWidth(sections []Section, width int) int {
	labelWidth := list.options.labelWidth

	if labelWidth <= 0 {
		for _, section := range sections {
			for _, pair := range section.Pairs {
				labelWidth = max(labelWidth, ansi.StringWidth(pair.Label))
			}
		}
	}

	if width > 0 {
		labelWidth = max(1, min(labelWidth, width-gap-minValueWidth))
	}

	return labelWidth
}

// pair renders one pair as one or more lines.
func (list List) pair(pair Pair, labelWidth, width int) []string {
	label := list.theme.Style(theme.ToneMuted).Render(format.Fit(pair.Label, labelWidth, list.theme.Glyphs.Ellipsis))
	indent := strings.Repeat(" ", labelWidth+gap)
	valueWidth := 0

	if width > 0 {
		valueWidth = max(1, width-labelWidth-gap)
	}

	style := list.theme.Style(pair.Tone)
	if pair.Value == "" {
		pair.Value, style = format.Placeholder, list.theme.Style(theme.ToneSubtle)
	}

	valueLines := list.valueLines(pair.Value, valueWidth)
	lines := make([]string, 0, len(valueLines))

	for index, valueLine := range valueLines {
		prefix := indent
		if index == 0 {
			prefix = label + strings.Repeat(" ", gap)
		}

		lines = append(lines, prefix+style.Render(valueLine))
	}

	return lines
}

// valueLines splits a value into its display lines: wrapped or truncated to
// the value column.
func (list List) valueLines(value string, valueWidth int) []string {
	if valueWidth <= 0 {
		return strings.Split(value, "\n")
	}

	if list.options.wrap {
		return format.Wrap(value, valueWidth)
	}

	lines := strings.Split(value, "\n")
	for index, line := range lines {
		lines[index] = list.cut(line, valueWidth)
	}

	return lines
}

// cut truncates text to width; a width of zero or less means unlimited.
func (list List) cut(text string, width int) string {
	if width <= 0 {
		return text
	}

	return format.Truncate(text, width, list.theme.Glyphs.Ellipsis)
}
