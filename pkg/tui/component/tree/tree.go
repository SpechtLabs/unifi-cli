// Package tree renders an indented tree with guide lines: every node has a
// toned label, an optional toned suffix and children.
//
//	tree.go     the Tree and its rendering
//	options.go  the functional options
package tree

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// suffixGap is the number of spaces between a label and its suffix.
const suffixGap = 2

// Node is one node of a tree.
type Node struct {
	// Label is the node's text. It must not contain styling.
	Label string

	// Tone colors the label. The zero value renders as plain text.
	Tone theme.Tone

	// Suffix is secondary text after the label, such as an address or a
	// state.
	Suffix string

	// SuffixTone colors the suffix. The zero value renders it muted.
	SuffixTone theme.Tone

	// Children are the node's child nodes.
	Children []Node
}

// Tree is a tree ready to render.
type Tree struct {
	theme   theme.Theme
	options options
}

// New returns a tree styled by a theme.
func New(treeTheme theme.Theme, optionFunctions ...Option) Tree {
	return Tree{theme: treeTheme, options: resolveOptions(optionFunctions)}
}

// Render draws the tree within the given width, truncating labels. A width
// of zero or less means unlimited.
func (tree Tree) Render(width int) string {
	if len(tree.options.roots) == 0 {
		return format.Clamp(tree.theme.Style(theme.ToneMuted).Render(tree.options.empty), width, tree.theme.Glyphs.Ellipsis)
	}

	lines := []string{}
	for _, root := range tree.options.roots {
		lines = append(lines, tree.line("", root, width))
		lines = tree.children(lines, root.Children, "", width)
	}

	return strings.Join(lines, "\n")
}

// children appends the lines of nodes and their descendants. Guides is the
// prefix inherited from the ancestors.
func (tree Tree) children(lines []string, nodes []Node, guides string, width int) []string {
	glyphs := tree.theme.Glyphs

	for index, node := range nodes {
		branch, descent := glyphs.TreeBranch, glyphs.TreePipe
		if index == len(nodes)-1 {
			branch, descent = glyphs.TreeLast, glyphs.TreeSpace
		}

		lines = append(lines, tree.line(guides+branch, node, width))
		lines = tree.children(lines, node.Children, guides+descent, width)
	}

	return lines
}

// line renders one node behind its guides, truncating the label first and
// dropping the suffix when there is no room for it.
func (tree Tree) line(guides string, node Node, width int) string {
	label, suffix := node.Label, node.Suffix

	if width > 0 {
		room := width - ansi.StringWidth(guides)
		if suffix != "" && ansi.StringWidth(label)+suffixGap+ansi.StringWidth(suffix) > room {
			suffix = format.Truncate(suffix, room-ansi.StringWidth(label)-suffixGap, tree.theme.Glyphs.Ellipsis)
		}

		label = format.Truncate(label, room, tree.theme.Glyphs.Ellipsis)
	}

	rendered := tree.theme.Style(theme.ToneSubtle).Render(guides) + tree.theme.Style(node.Tone).Render(label)

	if suffix != "" {
		suffixTone := node.SuffixTone
		if suffixTone == "" {
			suffixTone = theme.ToneMuted
		}

		rendered += strings.Repeat(" ", suffixGap) + tree.theme.Style(suffixTone).Render(suffix)
	}

	return format.Clamp(rendered, width, "")
}
