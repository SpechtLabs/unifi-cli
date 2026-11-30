// Package header renders the application header line: the product mark and
// application name, the active context and site, and right-aligned status
// items.
//
//	header.go   the Header and its rendering
//	options.go  the functional options
package header

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// gap is the number of spaces between two groups of the header.
const gap = 2

// Item is one right-aligned status item, such as a state or a version.
type Item struct {
	// Text is the item's text. It must not contain styling.
	Text string

	// Tone colors the item. The zero value renders it muted.
	Tone theme.Tone
}

// Header is a header ready to render.
type Header struct {
	theme   theme.Theme
	options options
}

// New returns a header styled by a theme.
func New(headerTheme theme.Theme, optionFunctions ...Option) Header {
	return Header{theme: headerTheme, options: resolveOptions(optionFunctions)}
}

// segment is a piece of text in a style.
type segment struct {
	text  string
	style lipgloss.Style
}

// Render draws the header exactly width cells wide. A width of zero or
// less draws it at its natural width.
func (header Header) Render(width int) string {
	left := header.left()
	right := header.right()

	if width > 0 {
		for len(right) > 0 && measure(left)+gap+measure(right) > header.room(width) {
			right = dropFirst(right)
		}
	}

	spacer := gap
	if width > 0 {
		spacer = max(gap, header.room(width)-measure(left)-measure(right))
	}

	if len(right) == 0 {
		spacer = 0
	}

	segments := make([]segment, 0, len(left)+len(right)+3)
	segments = append(segments, left...)
	segments = append(segments, segment{text: strings.Repeat(" ", spacer), style: lipgloss.NewStyle()})
	segments = append(segments, right...)

	if header.options.fill {
		segments = append([]segment{{text: " ", style: lipgloss.NewStyle()}}, segments...)
		segments = append(segments, segment{text: strings.Repeat(" ", max(1, width-measure(segments))), style: lipgloss.NewStyle()})
	}

	return header.paint(segments, width)
}

// room returns the width left for content: all of it, less the margins of
// a filled bar.
func (header Header) room(width int) int {
	if header.options.fill {
		return width - 2
	}

	return width
}

// left returns the product mark, the application, the context and the
// site.
func (header Header) left() []segment {
	plain := lipgloss.NewStyle()
	muted := header.theme.Style(theme.ToneMuted)
	separator := " " + header.theme.Glyphs.Separator + " "

	groups := [][]segment{}

	brand := []segment{}
	if header.options.product != "" {
		brand = append(brand, segment{text: header.options.product, style: header.theme.Title()})
	}

	if header.options.application != "" {
		if len(brand) > 0 {
			brand = append(brand, segment{text: " ", style: plain})
		}

		brand = append(brand, segment{text: header.options.application, style: header.theme.Strong()})
	}

	if len(brand) > 0 {
		groups = append(groups, brand)
	}

	location := []segment{}
	if header.options.context != "" {
		location = append(location, segment{text: header.options.context, style: header.theme.Style(theme.ToneText)})
	}

	if header.options.site != "" {
		if len(location) > 0 {
			location = append(location, segment{text: separator, style: header.theme.Style(theme.ToneSubtle)})
		}

		location = append(location, segment{text: header.options.site, style: muted})
	}

	if len(location) > 0 {
		groups = append(groups, location)
	}

	return join(groups)
}

// right returns the status items.
func (header Header) right() []segment {
	groups := make([][]segment, 0, len(header.options.items))

	for _, item := range header.options.items {
		if item.Text == "" {
			continue
		}

		tone := item.Tone
		if tone == "" {
			tone = theme.ToneMuted
		}

		groups = append(groups, []segment{{text: item.Text, style: header.theme.Style(tone)}})
	}

	return join(groups)
}

// paint renders the segments, on the surface color for a filled bar, and
// truncates the line to the width.
func (header Header) paint(segments []segment, width int) string {
	var line strings.Builder

	for _, part := range segments {
		style := part.style
		if header.options.fill {
			style = style.Background(header.theme.Colors.Surface)
		}

		line.WriteString(style.Render(part.text))
	}

	if width <= 0 {
		return line.String()
	}

	return format.Truncate(line.String(), width, header.theme.Glyphs.Ellipsis)
}

// join flattens groups of segments, separated by the gap.
func join(groups [][]segment) []segment {
	joined := []segment{}

	for index, group := range groups {
		if index > 0 {
			joined = append(joined, segment{text: strings.Repeat(" ", gap), style: lipgloss.NewStyle()})
		}

		joined = append(joined, group...)
	}

	return joined
}

// dropFirst removes the first item and the gap after it from joined items.
func dropFirst(segments []segment) []segment {
	if len(segments) <= 2 {
		return nil
	}

	return segments[2:]
}

// measure returns the width of the segments.
func measure(segments []segment) int {
	width := 0
	for _, part := range segments {
		width += ansi.StringWidth(part.text)
	}

	return width
}
