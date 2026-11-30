package diagram

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// siblingGap is the number of blank cells between two sibling subtrees.
const siblingGap = 2

// subtree is a node measured for the top-down layout. Offsets are relative
// to the subtree's left edge.
type subtree struct {
	node      Node
	depth     int
	width     int
	boxX      int
	boxWidth  int
	boxHeight int
	label     string
	detail    string
	children  []subtree
	childX    []int
}

// anchor returns the column, relative to the subtree's left edge, where
// connectors meet the node's box: its center.
func (measured subtree) anchor() int {
	return measured.boxX + measured.boxWidth/2
}

// measure sizes a node and its descendants: children side by side, the
// node's box centered over the anchors of its first and last child, and
// the subtree at least as wide as the label of the edge above it.
func (diagram Diagram) measure(node Node, depth int) subtree {
	measured := subtree{node: node, depth: depth}
	measured.boxWidth, measured.boxHeight = diagram.boxSize(node)

	if depth > 0 {
		measured.label = diagram.edgeLabel(node)
		measured.detail = node.Edge.Detail
	}

	childrenWidth := 0

	for index := range node.Children {
		child := diagram.measure(node.Children[index], depth+1)

		if index > 0 {
			childrenWidth += siblingGap
		}

		measured.children = append(measured.children, child)
		measured.childX = append(measured.childX, childrenWidth)
		childrenWidth += child.width
	}

	measured.width = measured.boxWidth

	if len(measured.children) > 0 {
		last := len(measured.children) - 1
		middle := (measured.childX[0] + measured.children[0].anchor() + measured.childX[last] + measured.children[last].anchor()) / 2
		measured.boxX = middle - measured.boxWidth/2
		measured.width = max(childrenWidth, measured.boxX+measured.boxWidth)
	}

	// A box wider than its children hangs over their left edge, and a
	// label wider than everything needs room on both sides: shift right.
	shift := max(0, -measured.boxX)
	measured.width += shift

	if labelWidth := max(ansi.StringWidth(measured.label), ansi.StringWidth(measured.detail)); labelWidth > measured.width {
		shift += (labelWidth - measured.width) / 2
		measured.width = labelWidth
	}

	measured.boxX += shift
	for index := range measured.childX {
		measured.childX[index] += shift
	}

	return measured
}

// level describes one depth of the top-down layout.
type level struct {
	y        int
	height   int
	labeled  bool
	detailed bool
}

// levels walks a measured tree and returns, per depth, the height of its
// tallest box and whether any edge leading to it carries a label; then
// assigns each depth its row.
func levels(root subtree) []level {
	collected := collect(nil, root)
	y := 0

	for depth := range collected {
		if depth > 0 {
			y += connectorRows(collected[depth].labeled, collected[depth].detailed)
		}

		collected[depth].y = y
		y += collected[depth].height
	}

	return collected
}

// collect gathers the height and labeling of every depth.
func collect(collected []level, measured subtree) []level {
	for len(collected) <= measured.depth {
		collected = append(collected, level{})
	}

	collected[measured.depth].height = max(collected[measured.depth].height, measured.boxHeight)
	collected[measured.depth].labeled = collected[measured.depth].labeled || measured.label != ""
	collected[measured.depth].detailed = collected[measured.depth].detailed || measured.detail != ""

	for _, child := range measured.children {
		collected = collect(collected, child)
	}

	return collected
}

// connectorRows returns the number of rows between two depths: the bus,
// the row of edge labels and the row of edge details when the depth has
// any, and the drop into the child.
func connectorRows(labeled, detailed bool) int {
	rows := 2

	if labeled {
		rows++
	}

	if detailed {
		rows++
	}

	return rows
}

// drawTopDown draws the tree top-down onto the surface.
func (diagram Diagram) drawTopDown(surface *canvas, root Node) {
	measured := diagram.measure(root, 0)
	diagram.drawSubtree(surface, measured, 0, levels(measured))
}

// drawSubtree draws a measured node at a left edge, then its connectors
// and children: a stem from the box down to the bus, the bus across the
// children's anchors, and a drop from the bus into each child, dashed for
// wireless links and interrupted by the edge's label.
func (diagram Diagram) drawSubtree(surface *canvas, measured subtree, left int, rows []level) {
	if surface == nil {
		return
	}

	current := rows[measured.depth]
	diagram.drawBox(surface, measured.node, left+measured.boxX, current.y, measured.boxWidth)

	if len(measured.children) == 0 {
		return
	}

	below := rows[measured.depth+1]
	anchor := left + measured.anchor()
	bus := current.y + current.height
	last := len(measured.children) - 1
	first := left + measured.childX[0] + measured.children[0].anchor()
	final := left + measured.childX[last] + measured.children[last].anchor()

	surface.vertical(anchor, current.y+measured.boxHeight-1, bus, 0, false)
	surface.horizontal(bus, min(anchor, first), max(anchor, final), 0, false)

	for index, child := range measured.children {
		childLeft := left + measured.childX[index]
		childAnchor := childLeft + child.anchor()

		surface.vertical(childAnchor, bus, bus+1, 0, false)
		surface.vertical(childAnchor, bus+1, below.y, 0, child.node.Edge.Wireless)

		if child.label != "" {
			surface.text(labelX(child, childLeft, child.label), bus+1, diagram.theme.Style(theme.ToneMuted).Render(child.label))
		}

		if child.detail != "" {
			detailRow := bus + 1
			if below.labeled {
				detailRow++
			}

			surface.text(labelX(child, childLeft, child.detail), detailRow, diagram.edgeDetail(child.node))
		}

		diagram.drawSubtree(surface, child, childLeft, rows)
	}
}

// labelX returns the column a line of text set onto a child's connector
// starts at: centered on the connector, kept inside the child's subtree.
func labelX(child subtree, childLeft int, text string) int {
	textWidth := ansi.StringWidth(text)

	return max(childLeft, min(childLeft+child.anchor()-textWidth/2, childLeft+child.width-textWidth))
}
