package topology

import (
	"fmt"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/topology"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/diagram"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// flowGap is the number of cells between two diagrams of devices without
// an uplink.
const flowGap = 4

// maxBoxWidth is the widest a box is drawn: room for an address and a
// client count on one line.
const maxBoxWidth = 38

// renderDiagram draws the site as boxes and connectors: the internet with
// the gateways below it, then the devices without an uplink side by side.
func renderDiagram(topologyTheme theme.Theme, site Site, width int, options Options) string {
	connected, loose := gateways(site.Tree.Roots)
	sections := []string{}

	if len(connected) > 0 || len(site.WANs) > 0 {
		drawing := diagram.New(topologyTheme, diagram.WithRoot(internetNode(topologyTheme, site, connected, options)), diagram.WithMaxBoxWidth(maxBoxWidth))
		rendered := drawing.Render(width)

		if width > 0 && drawing.Layout(width) == diagram.LayoutTopDown {
			rendered = layout.Center(rendered, width)
		}

		sections = append(sections, rendered)
	}

	if len(loose) > 0 {
		blocks := make([]string, 0, len(loose))

		for _, root := range loose {
			node := deviceNode(topologyTheme, root, options)
			blocks = append(blocks, diagram.New(topologyTheme, diagram.WithRoot(node), diagram.WithMaxBoxWidth(maxBoxWidth)).Render(width))
		}

		heading := topologyTheme.Style(theme.ToneMuted).Render("Not connected to the gateway")
		sections = append(sections, layout.Rows(0, heading, layout.Flow(width, flowGap, blocks...)))
	}

	return layout.Rows(1, sections...)
}

// internetNode builds the root of the diagram: the internet, described by
// the gateway's connections, with the gateways as children.
func internetNode(topologyTheme theme.Theme, site Site, connected []*topology.Node, options Options) diagram.Node {
	root := diagram.Node{Title: "Internet", Icon: "WAN", Tone: internetTone(site.WANs)}
	active, found := activeWAN(site.WANs)

	if found && active.ISP != "" {
		root.Title = active.ISP
	}

	for _, wan := range site.WANs {
		root.Subtitle = append(root.Subtitle, wan.Name+" "+wan.IP+topologyTheme.Glyphs.Between()+wanState(wan))
	}

	for _, gateway := range connected {
		node := deviceNode(topologyTheme, gateway, options)

		if found {
			node.Edge = diagram.Edge{
				Label:      active.Name,
				Detail:     flow(topologyTheme.Glyphs, active.RxRateBps, active.TxRateBps),
				DetailTone: theme.ToneInfo,
			}
		}

		root.Children = append(root.Children, node)
	}

	return root
}

// deviceNode builds the box of a device and, beneath it, its devices and
// clients.
func deviceNode(topologyTheme theme.Theme, node *topology.Node, options Options) diagram.Node {
	device := node.Device

	box := diagram.Node{
		Title:    device.Name,
		Icon:     deviceIcon(device.Type),
		Tone:     deviceTone(device.State),
		Subtitle: []string{device.Model},
		Edge: diagram.Edge{
			Label:      linkLabel(topologyTheme.Glyphs, node.Link),
			Wireless:   node.Link.Wireless,
			Detail:     nodeFlow(topologyTheme.Glyphs, node),
			DetailTone: theme.ToneInfo,
		},
	}

	if facts := deviceFacts(device); len(facts) > 0 {
		box.Subtitle = append(box.Subtitle, strings.Join(facts, topologyTheme.Glyphs.Between()))
	}

	devices, clients := split(node)

	for _, child := range devices {
		box.Children = append(box.Children, deviceNode(topologyTheme, child, options))
	}

	return appendClients(topologyTheme, box, clients, options)
}

// appendClients hangs a device's clients beneath its box: a lone client as
// a leaf of its own, several as one summary box naming the busiest, which
// keeps the diagram readable.
func appendClients(topologyTheme theme.Theme, box diagram.Node, clients []*topology.Node, options Options) diagram.Node {
	if len(clients) == 0 {
		return box
	}

	if len(clients) == 1 {
		client := clients[0]
		box.Children = append(box.Children, diagram.Node{
			Title:    client.Client.Name,
			Subtitle: []string{client.Client.IP},
			Edge: diagram.Edge{
				Label:      linkLabel(topologyTheme.Glyphs, client.Link),
				Wireless:   client.Link.Wireless,
				Detail:     nodeFlow(topologyTheme.Glyphs, client),
				DetailTone: theme.ToneInfo,
			},
		})

		return box
	}

	summary := diagram.Node{Title: plural(len(clients), "client", "clients")}
	wireless := 0

	var down, up int64

	for index, client := range clients {
		if index < options.MaxClients {
			summary.Subtitle = append(summary.Subtitle, client.Client.Name)
		}

		if client.Link.Wireless {
			wireless++
		}

		down += client.Client.TxRateBps
		up += client.Client.RxRateBps
	}

	if len(clients) > options.MaxClients {
		summary.Subtitle = append(summary.Subtitle, fmt.Sprintf("+ %d more", len(clients)-options.MaxClients))
	}

	summary.Edge = diagram.Edge{
		Wireless:   wireless == len(clients),
		Detail:     flow(topologyTheme.Glyphs, down, up),
		DetailTone: theme.ToneInfo,
	}

	box.Children = append(box.Children, summary)

	return box
}
