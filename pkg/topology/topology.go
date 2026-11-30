// Package topology derives the network tree from a site's devices and
// clients: the gateway at the root, every switch and access point below the
// device it uplinks to, and optionally the clients below the device they are
// attached to. The topology view and `unifi topology --output json` both
// render this tree.
package topology

import (
	"cmp"
	"slices"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// Link describes how a node connects to its parent.
type Link struct {
	// Wireless reports whether the link is a wireless (mesh or WiFi) link.
	Wireless bool `json:"wireless" yaml:"wireless"`

	// SpeedMbps is the negotiated speed of a wired link, zero when unknown.
	SpeedMbps int `json:"speedMbps,omitempty" yaml:"speedMbps,omitempty"`

	// PortIdx is the parent's port the node is attached to, zero when
	// unknown or wireless.
	PortIdx int `json:"portIdx,omitempty" yaml:"portIdx,omitempty"`

	// PortName is the name of that port.
	PortName string `json:"portName,omitempty" yaml:"portName,omitempty"`

	// Band is the frequency band of a wireless client link.
	Band string `json:"band,omitempty" yaml:"band,omitempty"`

	// SignalDBm is the signal strength of a wireless client link.
	SignalDBm int `json:"signalDbm,omitempty" yaml:"signalDbm,omitempty"`
}

// Node is one device or client in the tree. Exactly one of Device and Client
// is set.
type Node struct {
	// Device is the UniFi device at this node.
	Device *api.Device `json:"device,omitempty" yaml:"device,omitempty"`

	// Client is the network client at this node.
	Client *api.Client `json:"client,omitempty" yaml:"client,omitempty"`

	// Link describes the connection to the parent. Zero on the root.
	Link Link `json:"link" yaml:"link"`

	// Children lists the nodes attached to this one: devices first, ordered
	// by port, then clients by name.
	Children []*Node `json:"children,omitempty" yaml:"children,omitempty"`
}

// Name returns the node's display name.
func (node *Node) Name() string {
	if node.Device != nil {
		return node.Device.Name
	}

	if node.Client != nil {
		return node.Client.Name
	}

	return ""
}

// Tree is a site's topology.
type Tree struct {
	// Roots lists the top-level nodes: normally the gateway alone, plus any
	// device whose uplink is unknown or not part of the site.
	Roots []*Node `json:"roots" yaml:"roots"`
}

// Options tunes how the tree is built.
type Options struct {
	// Clients attaches the clients to the devices they are connected to.
	Clients bool
}

// Build derives the tree from devices and clients.
func Build(devices []api.Device, clients []api.Client, options Options) Tree {
	nodes := make(map[string]*Node, len(devices))
	ordered := make([]*Node, 0, len(devices))

	for index := range devices {
		node := &Node{Device: &devices[index]}
		nodes[normalize(devices[index].MAC)] = node
		ordered = append(ordered, node)
	}

	tree := Tree{Roots: []*Node{}}

	for _, node := range ordered {
		parent := parentOf(node, nodes)
		if parent == nil {
			tree.Roots = append(tree.Roots, node)
			continue
		}

		node.Link = deviceLink(node.Device, parent.Device)
		parent.Children = append(parent.Children, node)
	}

	if options.Clients {
		attachClients(clients, nodes)
	}

	for _, node := range ordered {
		sortChildren(node)
	}

	slices.SortStableFunc(tree.Roots, func(left, right *Node) int {
		return cmp.Or(
			cmp.Compare(rootRank(left), rootRank(right)),
			strings.Compare(strings.ToLower(left.Name()), strings.ToLower(right.Name())),
		)
	})

	return tree
}

// parentOf returns the node a device uplinks to, or nil for a root.
func parentOf(node *Node, nodes map[string]*Node) *Node {
	uplink := node.Device.Uplink
	if uplink == nil || uplink.DeviceMAC == "" {
		return nil
	}

	parent, found := nodes[normalize(uplink.DeviceMAC)]
	if !found || parent == node || reaches(parent, node, nodes, len(nodes)) {
		return nil
	}

	return parent
}

// reaches reports whether following uplinks from start arrives at target,
// which would make target its own ancestor.
func reaches(start, target *Node, nodes map[string]*Node, budget int) bool {
	current := start

	for range budget {
		uplink := current.Device.Uplink
		if uplink == nil {
			return false
		}

		next, found := nodes[normalize(uplink.DeviceMAC)]
		if !found {
			return false
		}

		if next == target {
			return true
		}

		current = next
	}

	return true
}

// deviceLink describes the uplink of a device toward its parent.
func deviceLink(device, parent *api.Device) Link {
	link := Link{
		Wireless:  device.Uplink.Wireless,
		SpeedMbps: device.Uplink.SpeedMbps,
		PortIdx:   device.Uplink.PortIdx,
	}

	link.PortName = portName(parent, link.PortIdx)

	return link
}

// attachClients hangs each client below the device it is connected to.
func attachClients(clients []api.Client, nodes map[string]*Node) {
	for index := range clients {
		client := &clients[index]

		parent, found := nodes[normalize(client.UplinkDeviceMAC)]
		if !found {
			continue
		}

		link := Link{Wireless: client.Type == api.ClientWireless, PortIdx: client.UplinkPortIdx}
		if link.Wireless {
			link.Band, link.SignalDBm, link.PortIdx = client.Band, client.SignalDBm, 0
		} else {
			link.PortName = portName(parent.Device, link.PortIdx)
			link.SpeedMbps = portSpeed(parent.Device, link.PortIdx)
		}

		parent.Children = append(parent.Children, &Node{Client: client, Link: link})
	}
}

// sortChildren orders a node's children: devices by port then name, then
// clients by name.
func sortChildren(node *Node) {
	slices.SortStableFunc(node.Children, func(left, right *Node) int {
		return cmp.Or(
			cmp.Compare(kindRank(left), kindRank(right)),
			cmp.Compare(portRank(left), portRank(right)),
			strings.Compare(strings.ToLower(left.Name()), strings.ToLower(right.Name())),
		)
	})
}

// kindRank sorts devices before clients.
func kindRank(node *Node) int {
	if node.Device != nil {
		return 0
	}

	return 1
}

// portRank sorts wired links by port and wireless links last.
func portRank(node *Node) int {
	if node.Link.Wireless || node.Link.PortIdx == 0 {
		return 1 << 16
	}

	return node.Link.PortIdx
}

// rootRank sorts gateways before other roots.
func rootRank(node *Node) int {
	if node.Device != nil && node.Device.Type == api.DeviceGateway {
		return 0
	}

	return 1
}

// portName returns the name of a device's port, or "".
func portName(device *api.Device, idx int) string {
	for _, port := range device.Ports {
		if port.Idx == idx {
			return port.Name
		}
	}

	return ""
}

// portSpeed returns the negotiated speed of a device's port, or 0.
func portSpeed(device *api.Device, idx int) int {
	for _, port := range device.Ports {
		if port.Idx == idx {
			return port.SpeedMbps
		}
	}

	return 0
}

// normalize lowercases a MAC address for use as a map key.
func normalize(mac string) string {
	return strings.ToLower(strings.TrimSpace(mac))
}
