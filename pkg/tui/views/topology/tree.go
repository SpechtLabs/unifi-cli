package topology

import (
	"fmt"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/topology"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/tree"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// renderTree draws the site as an indented tree: the internet as the first
// root with the gateways beneath it, then the devices without an uplink.
func renderTree(topologyTheme theme.Theme, site Site, width int, options Options) string {
	connected, loose := gateways(site.Tree.Roots)
	roots := []tree.Node{}

	if len(connected) > 0 || len(site.WANs) > 0 {
		roots = append(roots, internetBranch(topologyTheme, site, connected, options))
	}

	for _, root := range loose {
		roots = append(roots, deviceBranch(topologyTheme, root, options))
	}

	return tree.New(topologyTheme, tree.WithRoots(roots...)).Render(width)
}

// internetBranch builds the tree's first root: the internet with the
// gateways beneath it.
func internetBranch(topologyTheme theme.Theme, site Site, connected []*topology.Node, options Options) tree.Node {
	root := tree.Node{Label: "Internet", Tone: internetTone(site.WANs)}
	facts := make([]string, 0, len(site.WANs))

	for _, wan := range site.WANs {
		facts = append(facts, fmt.Sprintf("%s %s %s (%s)", wan.Name, wan.ISP, wan.IP, wanState(wan)))
	}

	root.Suffix = strings.Join(facts, topologyTheme.Glyphs.Between())

	for _, gateway := range connected {
		root.Children = append(root.Children, deviceBranch(topologyTheme, gateway, options))
	}

	return root
}

// deviceBranch builds the branch of a device with its devices and clients.
func deviceBranch(topologyTheme theme.Theme, node *topology.Node, options Options) tree.Node {
	device := node.Device

	suffix := joinFacts(topologyTheme.Glyphs, linkLabel(topologyTheme.Glyphs, node.Link), nodeFlow(topologyTheme.Glyphs, node), device.Model, joinFacts(topologyTheme.Glyphs, deviceFacts(device)...))

	branch := tree.Node{Label: device.Name, Tone: deviceTone(device.State), Suffix: suffix}
	devices, clients := split(node)

	for _, child := range devices {
		branch.Children = append(branch.Children, deviceBranch(topologyTheme, child, options))
	}

	for index, client := range clients {
		if len(clients) > options.MaxClients && index == options.MaxClients {
			branch.Children = append(branch.Children, tree.Node{
				Label: fmt.Sprintf("+ %s", plural(len(clients)-options.MaxClients, "more client", "more clients")),
				Tone:  theme.ToneMuted,
			})

			break
		}

		branch.Children = append(branch.Children, tree.Node{
			Label:  client.Client.Name,
			Suffix: joinFacts(topologyTheme.Glyphs, linkLabel(topologyTheme.Glyphs, client.Link), nodeFlow(topologyTheme.Glyphs, client), client.Client.IP),
		})
	}

	return branch
}

// joinFacts joins the facts that are not empty.
func joinFacts(glyphs theme.Glyphs, facts ...string) string {
	kept := make([]string, 0, len(facts))

	for _, fact := range facts {
		if fact != "" {
			kept = append(kept, fact)
		}
	}

	return strings.Join(kept, glyphs.Between())
}
