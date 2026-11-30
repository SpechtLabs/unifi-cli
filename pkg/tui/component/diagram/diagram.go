// Package diagram renders network topology as a box-and-line diagram: a
// box per device with its status mark, title, kind and detail lines, and
// orthogonal connectors with proper junctions between them. Edge labels
// sit on the lines and wireless links are drawn dashed.
//
// Two layouts exist: top-down, with every subtree centered under its
// parent, and indented, which stacks the nodes downward. The default picks
// top-down when it fits the width and falls back to indented otherwise.
//
//	diagram.go   the Diagram, its nodes and the choice of layout
//	topdown.go   the top-down layout
//	indented.go  the indented layout
//	box.go       measuring and drawing a node's box and edge label
//	canvas.go    the drawing surface that turns crossing lines into junctions
//	options.go   the functional options and the layouts
package diagram

import (
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Edge describes the link between a node and its parent.
type Edge struct {
	// Label is set onto the connector, such as "1 GbE · port 5" or a
	// signal strength.
	Label string

	// Wireless marks a wireless link: its connector is drawn dashed and
	// its label is led by the wireless mark.
	Wireless bool

	// Detail is a second line set onto the connector under the label,
	// such as the traffic currently flowing over the link.
	Detail string

	// DetailTone colors the detail. The zero value renders it muted.
	DetailTone theme.Tone
}

// Node is one node of a diagram: a device and, through Children, the
// devices behind it.
type Node struct {
	// Title is the node's name. It must not contain styling.
	Title string

	// Subtitle holds the detail lines under the title, such as an address
	// and a client count.
	Subtitle []string

	// Icon is a short text naming the node's kind, such as "GW", "SW" or
	// "AP". It is set at the right of the title line.
	Icon string

	// Tone is the node's state. It selects the status mark before the
	// title; warning and danger also color the box. The zero value draws
	// no mark.
	Tone theme.Tone

	// Edge describes the link to the node's parent. It is ignored on the
	// root.
	Edge Edge

	// Children are the nodes linked beneath this node.
	Children []Node
}

// Diagram is a diagram ready to render.
type Diagram struct {
	theme   theme.Theme
	options options
}

// New returns a diagram styled by a theme.
func New(diagramTheme theme.Theme, optionFunctions ...Option) Diagram {
	return Diagram{theme: diagramTheme, options: resolveOptions(optionFunctions)}
}

// Render draws the diagram within the given width. A width of zero or
// less means unlimited, which always draws top-down under LayoutAuto. A
// diagram that even indented is wider than the width is cut at the edge.
func (diagram Diagram) Render(width int) string {
	if diagram.options.root == nil {
		return format.Clamp(diagram.theme.Style(theme.ToneMuted).Render(diagram.options.empty), width, diagram.theme.Glyphs.Ellipsis)
	}

	surface := newCanvas(diagram.theme)

	switch diagram.Layout(width) {
	case LayoutIndented:
		diagram.drawIndented(surface, *diagram.options.root, 0, 0, width)
	case LayoutTopDown, LayoutAuto:
		diagram.drawTopDown(surface, *diagram.options.root)
	}

	return format.Clamp(surface.String(), width, "")
}

// Layout returns the layout Render uses at a width: the configured one,
// or under LayoutAuto top-down when the diagram fits and indented when it
// does not.
func (diagram Diagram) Layout(width int) Layout {
	if diagram.options.layout == LayoutTopDown || diagram.options.layout == LayoutIndented {
		return diagram.options.layout
	}

	if diagram.options.root == nil || width <= 0 || diagram.measure(*diagram.options.root, 0).width <= width {
		return LayoutTopDown
	}

	return LayoutIndented
}
