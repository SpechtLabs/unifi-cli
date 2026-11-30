package shell

import "github.com/spechtlabs/unifi-cli/pkg/resource"

// The help texts of arguments that appear in several commands.
const (
	helpDevice  = "Device name, MAC or IP address"
	helpPort    = "Port name or number"
	helpClient  = "Client name, MAC or IP address"
	helpProfile = "Port profile name"
)

// grammar holds the command tree of every mode.
type grammar struct {
	exec     []*node
	config   []*node
	port     []*node
	device   []*node
	client   []*node
	object   []*node
	networks []*node
}

// newGrammar builds the command trees. The trees are data: every mode is a
// list of nodes, and the "show" and "do" keywords of the configuration
// modes link into the exec tree instead of repeating it.
func newGrammar() *grammar {
	show := showNodes()
	exec := execNodes(show)

	return &grammar{
		exec:     exec,
		config:   configNodes(show, exec),
		port:     portNodes(show, exec),
		device:   deviceNodes(show, exec),
		client:   clientNodes(show, exec),
		object:   objectNodes(show, exec, false),
		networks: objectNodes(show, exec, true),
	}
}

// levelFor returns the command tree of a mode.
func (tree *grammar) levelFor(current mode) []*node {
	switch current.kind {
	case ModeExec:
		return tree.exec
	case ModeConfig:
		return tree.config
	case ModeInterface:
		return tree.port
	case ModeDevice:
		return tree.device
	case ModeClient:
		return tree.client
	case ModeResource:
		if current.edit != nil && current.edit.descriptor.Kind == resource.KindNetwork {
			return tree.networks
		}

		return tree.object
	}

	return tree.exec
}

// showNodes returns the words that can follow "show".
func showNodes() []*node {
	return []*node{
		keyword("clients", "Connected clients",
			remainder("filter", "Words or field filters such as `network=IoT`").does((*Shell).showClients, "List the clients matching a filter"),
		).does((*Shell).showClients, "List the connected clients"),
		keyword("devices", "Adopted devices",
			argument("device", helpDevice, sourceDevices).does((*Shell).showDevice, "Show one device in detail"),
		).does((*Shell).showDevices, "List the devices"),
		keyword("interfaces", "Switch ports",
			keyword("status", "Port status table only").does((*Shell).showInterfacesStatus, "List the ports of every device as a status table"),
			argument("device", helpDevice, sourceDevices,
				keyword("status", "Port status table only").does((*Shell).showInterfacesStatus, "List the ports of one device as a status table"),
				argument("port", helpPort, sourcePorts).does((*Shell).showInterface, "Show one port in detail"),
			).does((*Shell).showInterfaces, "Show the faceplate and the ports of one device"),
		).does((*Shell).showInterfaces, "Show the faceplate and the ports of every device"),
		keyword("poe", "Power over Ethernet budget and draw",
			argument("device", helpDevice, sourceDevices).does((*Shell).showPoE, "Show the PoE ports of one device"),
		).does((*Shell).showPoE, "Show the PoE ports of every device"),
		keyword("networks", "Networks and VLANs").does((*Shell).showNetworks, "List the networks"),
		keyword("vlans", "Networks and VLANs").does((*Shell).showNetworks, "List the networks"),
		keyword("wifi", "WiFi networks (SSIDs)").does((*Shell).showWifi, "List the WiFi networks"),
		keyword("port-profiles", "Switch port profiles").does((*Shell).showPortProfiles, "List the port profiles"),
		keyword("firewall", "Zone-based firewall",
			keyword("zones", "Firewall zones").does((*Shell).showFirewallZones, "List the firewall zones"),
			keyword("policies", "Firewall policies").does((*Shell).showFirewallPolicies, "List the firewall policies"),
		),
		keyword("events", "System log, newest first",
			argument("count", "Number of events to show", sourceNone).does((*Shell).showEvents, "Show the newest N events"),
		).does((*Shell).showEvents, "Show the newest events"),
		keyword("topology", "Devices and clients as a tree").does((*Shell).showTopology, "Show how devices and clients are connected"),
		keyword("sites", "Sites of the controller").does((*Shell).showSites, "List the sites of the controller"),
		keyword("version", "Controller and CLI versions").does((*Shell).showVersion, "Show the controller and CLI versions"),
		keyword("running-config", "The site's configuration as manifests",
			argument("kind", "Kind to limit the output to", sourceKinds).does((*Shell).showRunningConfig, "Show the configuration of one kind"),
		).does((*Shell).showRunningConfig, "Show the site's whole configuration"),
		keyword("history", "Commands entered in this shell").stages((*Shell).showHistory, "Show the command history"),
	}
}

// execNodes returns the commands of exec mode.
func execNodes(show []*node) []*node {
	return append([]*node{
		keyword("show", "Show running system information", show...).first(),
		keyword("configure", "Enter configuration mode",
			keyword("terminal", "Configure from the terminal").stages((*Shell).enterConfig, "Enter configuration mode"),
		).stages((*Shell).enterConfig, "Enter configuration mode"),
		keyword("site", "Switch to another site",
			argument("site", "Site name", sourceSites).does((*Shell).useSite, "Switch the shell to another site"),
		),
		keyword("reload", "Restart a device",
			argument("device", helpDevice, sourceDevices).does((*Shell).reloadDevice, "Restart a device, after confirmation"),
		),
		keyword("locate", "Blink a device's LED",
			argument("device", helpDevice, sourceDevices,
				keyword("off", "Stop blinking").does((*Shell).unlocateDevice, "Stop blinking a device's LED"),
			).does((*Shell).locateDevice, "Blink a device's LED to find it"),
		),
		keyword("upgrade", "Install the available firmware on a device",
			argument("device", helpDevice, sourceDevices).does((*Shell).upgradeDevice, "Upgrade a device's firmware, after confirmation"),
		),
		keyword("block", "Block a client from the network",
			argument("client", helpClient, sourceClients).does((*Shell).blockClient, "Block a client"),
		),
		keyword("unblock", "Let a blocked client back on the network",
			argument("client", helpClient, sourceClients).does((*Shell).unblockClient, "Unblock a client"),
		),
		keyword("kick", "Disconnect a client so that it reconnects",
			argument("client", helpClient, sourceClients).does((*Shell).kickClient, "Force a client to reconnect"),
		),
	}, commonNodes(nil)...)
}

// commonNodes returns the commands every mode has. exec is the exec tree
// the "do" keyword links into; nil in exec mode itself.
func commonNodes(exec []*node) []*node {
	nodes := []*node{
		keyword("exit", "Go up one mode; leave the shell from exec mode").stages((*Shell).exitMode, "Go up one mode, or leave the shell from exec mode"),
		keyword("end", "Return to exec mode").stages((*Shell).endModes, "Return to exec mode, applying staged changes"),
		keyword("quit", "Leave the shell").stages((*Shell).quitShell, "Leave the shell"),
		keyword("logout", "Leave the shell").stages((*Shell).quitShell, "Leave the shell"),
		keyword("help", "Explain how the shell works").stages((*Shell).showHelp, "Explain modes, editing keys and the change model"),
		keyword("clear", "Clear the screen").stages((*Shell).clearScreen, "Clear the screen"),
	}

	if exec != nil {
		nodes = append(nodes, keyword("do", "Run an exec-mode command without leaving this mode", exec...).linked())
	}

	return nodes
}

// configNodes returns the commands of configuration mode.
func configNodes(show, exec []*node) []*node {
	return append([]*node{
		keyword("interface", "Configure a port, or a range of ports",
			keyword("range", "Configure several ports at once",
				argument("device", helpDevice, sourceDevices,
					argument("ports", "Port numbers such as 1-8,12", sourceNone).does((*Shell).enterRange, "Configure a range of ports of a device"),
				),
			),
			argument("device", helpDevice, sourceDevices,
				argument("port", helpPort, sourcePorts).does((*Shell).enterInterface, "Configure one port of a device"),
			),
		),
		keyword("device", "Act on a device",
			argument("device", helpDevice, sourceDevices).does((*Shell).enterDevice, "Enter the mode of one device"),
		),
		keyword("client", "Act on a client",
			argument("client", helpClient, sourceClients).does((*Shell).enterClient, "Enter the mode of one client"),
		),
		keyword("network", "Edit or create a network",
			argument("name", "Network name; a new name creates a network", sourceNetworks).does((*Shell).enterNetwork, "Edit a network, or create it"),
		),
		keyword("wifi", "Edit or create a WiFi network",
			argument("name", "WiFi name; a new name creates a WiFi network", sourceWifi).does((*Shell).enterWifi, "Edit a WiFi network, or create it"),
		),
		keyword("resource", "Edit or create an object of any kind",
			argument("kind", "Configuration kind", sourceKinds,
				argument("name", "Object name; a new name creates an object", sourceObjects).does((*Shell).enterResource, "Edit an object of any kind, or create it"),
			),
		),
		keyword("no", "Delete a configuration object",
			keyword("network", "Delete a network",
				argument("name", "Network name", sourceNetworks).does((*Shell).deleteNetwork, "Delete a network, after confirmation"),
			),
			keyword("wifi", "Delete a WiFi network",
				argument("name", "WiFi name", sourceWifi).does((*Shell).deleteWifi, "Delete a WiFi network, after confirmation"),
			),
			keyword("resource", "Delete an object of any kind",
				argument("kind", "Configuration kind", sourceKinds,
					argument("name", "Object name", sourceObjects).does((*Shell).deleteResource, "Delete an object of any kind, after confirmation"),
				),
			),
		),
		keyword("show", "Show running system information", show...).first().linked(),
	}, commonNodes(exec)...)
}

// portNodes returns the commands of interface mode.
func portNodes(show, exec []*node) []*node {
	return append([]*node{
		keyword("description", "Name the port",
			remainder("text", "The port's new name").does((*Shell).setDescription, "Rename the port"),
		),
		keyword("name", "Name the port",
			remainder("text", "The port's new name").does((*Shell).setDescription, "Rename the port"),
		),
		keyword("poe", "Power over Ethernet",
			keyword("auto", "Deliver power when a device asks for it").does((*Shell).poeAuto, "Set PoE to auto"),
			keyword("off", "Deliver no power").does((*Shell).poeOff, "Turn PoE off"),
			keyword("passthrough", "Pass power through from the uplink").does((*Shell).poePassthrough, "Set PoE to passthrough"),
			keyword("24v", "Deliver passive 24 V").does((*Shell).poe24V, "Set PoE to passive 24 V"),
			keyword("cycle", "Power-cycle the connected device").does((*Shell).cyclePoE, "Power-cycle the port's PoE output"),
		),
		keyword("shutdown", "Disable the port").does((*Shell).shutdownPorts, "Disable the port"),
		keyword("profile", "Assign a port profile",
			argument("profile", helpProfile, sourceProfiles).does((*Shell).setProfile, "Assign a port profile"),
		),
		keyword("switchport", "Switching settings",
			keyword("profile", "Assign a port profile",
				argument("profile", helpProfile, sourceProfiles).does((*Shell).setProfile, "Assign a port profile"),
			),
			keyword("access", "Access port settings",
				keyword("vlan", "Set the native network",
					argument("network", "Network name or VLAN ID", sourceNetworks).does((*Shell).setAccessVLAN, "Set the port's native network"),
				),
			),
		),
		keyword("no", "Negate a command",
			keyword("description", "Reset the port's name").does((*Shell).clearDescription, "Reset the port's name to its number"),
			keyword("name", "Reset the port's name").does((*Shell).clearDescription, "Reset the port's name to its number"),
			keyword("poe", "Turn PoE off").does((*Shell).poeOff, "Turn PoE off"),
			keyword("shutdown", "Enable the port").does((*Shell).enablePorts, "Enable the port"),
		),
		keyword("show", "Show the port; or any exec-mode show command", show...).first().linked().does((*Shell).showCurrent, "Show the current state of the port"),
	}, commonNodes(exec)...)
}

// deviceNodes returns the commands of device mode.
func deviceNodes(show, exec []*node) []*node {
	return append([]*node{
		keyword("reload", "Restart the device").does((*Shell).reloadDevice, "Restart the device, after confirmation"),
		keyword("locate", "Blink the device's LED",
			keyword("off", "Stop blinking").does((*Shell).unlocateDevice, "Stop blinking the device's LED"),
		).does((*Shell).locateDevice, "Blink the device's LED to find it"),
		keyword("upgrade", "Install the available firmware").does((*Shell).upgradeDevice, "Upgrade the device's firmware, after confirmation"),
		keyword("show", "Show the device; or any exec-mode show command", show...).first().linked().does((*Shell).showCurrent, "Show the device"),
	}, commonNodes(exec)...)
}

// clientNodes returns the commands of client mode.
func clientNodes(show, exec []*node) []*node {
	return append([]*node{
		keyword("block", "Block the client from the network").does((*Shell).blockClient, "Block the client"),
		keyword("unblock", "Let the client back on the network").does((*Shell).unblockClient, "Unblock the client"),
		keyword("kick", "Disconnect the client so that it reconnects").does((*Shell).kickClient, "Force the client to reconnect"),
		keyword("show", "Show the client; or any exec-mode show command", show...).first().linked().does((*Shell).showCurrent, "Show the client"),
	}, commonNodes(exec)...)
}

// objectNodes returns the commands of the resource modes. Networks get the
// "vlan" shorthand on top.
func objectNodes(show, exec []*node, network bool) []*node {
	nodes := []*node{}

	if network {
		nodes = append(nodes, keyword("vlan", "Set the VLAN ID",
			argument("id", "VLAN ID from 1 to 4094", sourceNone).stages((*Shell).setVLAN, "Stage the network's VLAN ID"),
		))
	}

	nodes = append(nodes,
		keyword("set", "Stage a field",
			argument("path", "Dotted field path such as ipv4Configuration.subnet", sourcePaths,
				remainder("value", "The value: text, a number, true or false, or JSON").stages((*Shell).setField, "Stage a value for a field"),
			),
		),
		keyword("unset", "Stage the removal of a field",
			argument("path", "Dotted field path", sourcePaths).stages((*Shell).unsetField, "Stage the removal of a field"),
		),
		keyword("enable", "Stage enabling the object").stages((*Shell).enableObject, "Stage enabling the object"),
		keyword("disable", "Stage disabling the object").stages((*Shell).disableObject, "Stage disabling the object"),
		keyword("diff", "Show the staged changes").stages((*Shell).showDiff, "Show the staged changes"),
		keyword("commit", "Apply the staged changes").does((*Shell).commitEdit, "Apply the staged changes to the controller"),
		keyword("abort", "Discard the staged changes and leave the mode").stages((*Shell).abortEdit, "Discard the staged changes and leave the mode"),
		keyword("show", "Show the staged object; or any exec-mode show command", show...).first().linked().does((*Shell).showCurrent, "Show the object as staged"),
	)

	return append(nodes, commonNodes(exec)...)
}
