package diagram

import "github.com/spechtlabs/unifi-cli/pkg/tui/theme"

// The geometry of the indented layout, in cells: the trunk runs down from
// under a box at trunkOffset, and children are indented by childIndent.
const (
	trunkOffset = 2
	childIndent = 5
)

// drawIndented draws a node with its top-left corner at x, y and its
// descendants beneath it, indented to the right, and returns the row after
// the last one drawn. A trunk runs down from the node's box; a branch,
// dashed for wireless links, leads from the trunk into the title row of
// every child, with the edge's label on the row above the child.
func (diagram Diagram) drawIndented(surface *canvas, node Node, x, y, width int) int {
	if surface == nil {
		return y
	}

	boxWidth, boxHeight := diagram.boxSize(node)
	if width > 0 {
		boxWidth = max(minBoxWidth, min(boxWidth, width-x))
	}

	diagram.drawBox(surface, node, x, y, boxWidth)

	trunk := x + trunkOffset
	next := y + boxHeight
	branch := 0

	for index := range node.Children {
		child := node.Children[index]

		if label := diagram.edgeLabel(child); label != "" {
			surface.text(trunk+trunkOffset, next, diagram.theme.Style(theme.ToneMuted).Render(label))

			next++
		}

		if detail := diagram.edgeDetail(child); detail != "" {
			surface.text(trunk+trunkOffset, next, detail)

			next++
		}

		branch = next + 1
		surface.horizontal(branch, trunk, x+childIndent, 0, child.Edge.Wireless)

		next = diagram.drawIndented(surface, child, x+childIndent, next, width)
	}

	if branch > 0 {
		surface.vertical(trunk, y+boxHeight-1, branch, 0, false)
	}

	return next
}
