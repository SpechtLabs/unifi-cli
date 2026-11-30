// Package topology renders a site's topology: the internet on top, the
// gateway below it, and every switch, access point and (optionally) client
// under the device it is attached to, with the link speed, the port and the
// traffic currently flowing set onto the connectors.
//
//	topology.go  the options, the choice of layout and the legend
//	diagram.go   the box-and-line rendering with the diagram component
//	tree.go      the indented-tree rendering with the tree component
//	labels.go    what both say about devices, clients and links
//	model.go     the interactive full-screen program of `unifi topology --watch`
package topology

import (
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/topology"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Layout selects how the topology is drawn.
type Layout string

// The layouts of the topology view.
const (
	// LayoutAuto draws the diagram, and the tree on terminals too narrow
	// for boxes.
	LayoutAuto Layout = "auto"

	// LayoutDiagram draws boxes and connectors: top-down when that fits the
	// width, indented otherwise.
	LayoutDiagram Layout = "diagram"

	// LayoutTree draws an indented tree with guide lines.
	LayoutTree Layout = "tree"
)

// Layouts lists the layouts in the order `l` cycles through them.
func Layouts() []Layout {
	return []Layout{LayoutAuto, LayoutDiagram, LayoutTree}
}

// DefaultMaxClients is the number of clients named below a device before
// the rest collapse into "+ N more".
const DefaultMaxClients = 3

// treeWidth is the width below which LayoutAuto draws the tree: boxes need
// more room than that to stay readable.
const treeWidth = 56

// Site is what the view draws.
type Site struct {
	// Tree is the site's topology. Clients appear when the tree was built
	// with them.
	Tree topology.Tree

	// WANs lists the gateway's internet connections, drawn above it.
	WANs []api.WAN
}

// Options tunes the rendering.
type Options struct {
	// Layout selects the layout. Empty means LayoutAuto.
	Layout Layout

	// MaxClients is the number of clients named below one device; the rest
	// collapse into a summary. Zero means DefaultMaxClients.
	MaxClients int
}

// Render draws the topology within the given width. A width of zero or
// less means unlimited.
func Render(topologyTheme theme.Theme, site Site, width int, options Options) string {
	if len(site.Tree.Roots) == 0 {
		return topologyTheme.Style(theme.ToneMuted).Render(format.Truncate("The site has no devices to draw.", width, topologyTheme.Glyphs.Ellipsis))
	}

	if options.MaxClients <= 0 {
		options.MaxClients = DefaultMaxClients
	}

	body := ""
	resolved := resolveLayout(options.Layout, width)

	switch resolved {
	case LayoutTree:
		body = renderTree(topologyTheme, site, width, options)
	case LayoutDiagram, LayoutAuto:
		body = renderDiagram(topologyTheme, site, width, options)
	}

	return format.Clamp(layout.Rows(1, body, legend(topologyTheme, site, width, resolved)), width, "")
}

// resolveLayout settles LayoutAuto for a width.
func resolveLayout(wanted Layout, width int) Layout {
	switch wanted {
	case LayoutTree, LayoutDiagram:
		return wanted
	case LayoutAuto:
	}

	if width > 0 && width < treeWidth {
		return LayoutTree
	}

	return LayoutDiagram
}

// legend renders the lines under the topology: the device and client
// counts and what the marks of the drawn layout mean. Entries that do not
// fit one line wrap onto the next.
func legend(topologyTheme theme.Theme, site Site, width int, drawn Layout) string {
	deviceCount, clientCount := 0, 0

	for _, root := range site.Tree.Roots {
		devices, clients := count(root)
		deviceCount += devices
		clientCount += clients
	}

	glyphs := topologyTheme.Glyphs
	parts := []string{plural(deviceCount, "device", "devices")}

	if clientCount > 0 {
		parts = append(parts, plural(clientCount, "client", "clients"))
	}

	if drawn != LayoutTree {
		parts = append(parts,
			strings.Repeat(topologyTheme.Border.Top, 2)+" wired",
			strings.Repeat(glyphs.DashHorizontal, 2)+" wireless",
		)
	}

	parts = append(parts, glyphs.ArrowDown+glyphs.ArrowUp+" current traffic")

	separator := "  " + glyphs.Separator + "  "
	muted := topologyTheme.Style(theme.ToneMuted)
	lines, line := []string{}, ""

	for _, part := range parts {
		switch {
		case line == "":
			line = part
		case width > 0 && format.Width(line)+format.Width(separator)+format.Width(part) > width:
			lines = append(lines, muted.Render(line))
			line = part
		default:
			line += separator + part
		}
	}

	return strings.Join(append(lines, muted.Render(format.Truncate(line, width, glyphs.Ellipsis))), "\n")
}

// count returns the number of devices and clients in a subtree.
func count(node *topology.Node) (devices, clients int) {
	if node.Device != nil {
		devices++
	}

	if node.Client != nil {
		clients++
	}

	for _, child := range node.Children {
		childDevices, childClients := count(child)
		devices += childDevices
		clients += childClients
	}

	return devices, clients
}
