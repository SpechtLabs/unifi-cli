package shell

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/topology"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// defaultEventCount is the number of events `show events` prints.
const defaultEventCount = 20

// The labels that head a column in one view and a line in another.
const (
	labelName    = "Name"
	labelMAC     = "MAC"
	labelUplink  = "Uplink"
	labelClients = "Clients"
)

// maxEventCount caps the number of events one command asks for.
const maxEventCount = 1000

// loadDevices lists the site's devices and remembers them for completion.
func (shell *Shell) loadDevices(ctx context.Context) ([]api.Device, humane.Error) {
	devices, listErr := shell.backend.Client().Devices(ctx, shell.backend.Site())
	if listErr != nil {
		return nil, humane.Wrap(listErr, "The devices could not be listed.",
			"Check that the controller is reachable, then try again.")
	}

	// The same order as `unifi devices get`: by role, then by name.
	if sortErr := query.SortDevices(devices, "", false); sortErr != nil {
		return nil, humane.Wrap(sortErr, "The devices could not be sorted.", "Run the command again.")
	}

	shell.cache.setDevices(devices)

	return devices, nil
}

// loadClients lists the site's clients and remembers them for completion.
func (shell *Shell) loadClients(ctx context.Context) ([]api.Client, humane.Error) {
	clients, listErr := shell.backend.Client().Clients(ctx, shell.backend.Site())
	if listErr != nil {
		return nil, humane.Wrap(listErr, "The clients could not be listed.",
			"Check that the controller is reachable, then try again.")
	}

	shell.cache.setClients(clients)

	return clients, nil
}

// findDevice resolves a device reference against the site's devices.
func (shell *Shell) findDevice(ctx context.Context, reference string) (api.Device, humane.Error) {
	devices, loadErr := shell.loadDevices(ctx)
	if loadErr != nil {
		return api.Device{}, loadErr
	}

	device, findErr := query.FindDevice(devices, reference)
	if findErr != nil {
		return api.Device{}, humane.Wrap(findErr, fmt.Sprintf("No device matches %q.", reference),
			"List the devices with `show devices`.",
			"Put names with blanks in quotes, or press tab to complete them.")
	}

	return device, nil
}

// findPort resolves a port reference on a device.
func findPort(device api.Device, reference string) (api.Port, humane.Error) {
	port, findErr := query.FindPort(device, reference)
	if findErr != nil {
		return api.Port{}, humane.Wrap(findErr, fmt.Sprintf("The device %q has no port matching %q.", device.Name, reference),
			fmt.Sprintf("List its ports with `show interfaces %s`.", quoteWord(device.Name)))
	}

	return port, nil
}

// showClients lists the clients, optionally narrowed by a filter.
func (shell *Shell) showClients(ctx context.Context, args arguments) outcome {
	clients, loadErr := shell.loadClients(ctx)
	if loadErr != nil {
		return failed(loadErr)
	}

	clients, filterErr := query.FilterClients(clients, args.get("filter"))
	if filterErr != nil {
		return failed(humane.Wrap(filterErr, "The client filter could not be applied.",
			"Use plain words, or field filters such as `show clients network=IoT`."))
	}

	// The same order as `unifi clients get`: by name.
	if sortErr := query.SortClients(clients, "", false); sortErr != nil {
		return failed(humane.Wrap(sortErr, "The clients could not be sorted.", "Run the command again."))
	}

	rows := make([][]Cell, 0, len(clients))
	for _, client := range clients {
		rows = append(rows, clientRow(client))
	}

	return outcome{data: clients, blocks: []Block{Table{
		Columns: []Column{
			{Header: labelName}, {Header: "IP"}, {Header: labelMAC}, {Header: "Link"},
			{Header: "Network", Flex: true}, {Header: labelUplink, Flex: true},
			{Header: "Down", Right: true}, {Header: "Up", Right: true},
		},
		Rows:   rows,
		Empty:  "No clients match.",
		Footer: fmt.Sprintf("%d clients", len(clients)),
	}}}
}

// clientRow renders one client as a table row.
func clientRow(client api.Client) []Cell {
	nameTone := TonePlain
	if client.Blocked {
		nameTone = ToneBad
	}

	return []Cell{
		toned(client.Name, nameTone),
		plain(orPlaceholder(client.IP)),
		toned(client.MAC, ToneMuted),
		clientConnection(client),
		plain(orPlaceholder(client.Network)),
		toned(clientUplink(client), ToneMuted),
		plain(format.Rate(client.TxRateBps)),
		plain(format.Rate(client.RxRateBps)),
	}
}

// clientConnection describes how a client is connected.
func clientConnection(client api.Client) Cell {
	switch {
	case client.Blocked:
		return toned("blocked", ToneBad)
	case client.Type == api.ClientWireless && client.Band != "":
		return toned(client.Band, ToneInfo)
	case client.Type == api.ClientWireless:
		return toned("WiFi", ToneInfo)
	case client.Type == api.ClientVPN:
		return toned("VPN", ToneInfo)
	}

	return toned("wired", ToneAccent)
}

// clientUplink names the device, and for wired clients the port, a client
// is attached to.
func clientUplink(client api.Client) string {
	if client.UplinkDeviceName == "" {
		return format.Placeholder
	}

	if client.Type == api.ClientWired && client.UplinkPortIdx > 0 {
		return client.UplinkDeviceName + " #" + strconv.Itoa(client.UplinkPortIdx)
	}

	return client.UplinkDeviceName
}

// orPlaceholder returns the placeholder for an empty text.
func orPlaceholder(text string) string {
	if text == "" {
		return format.Placeholder
	}

	return text
}

// showDevices lists the devices.
func (shell *Shell) showDevices(ctx context.Context, _ arguments) outcome {
	devices, loadErr := shell.loadDevices(ctx)
	if loadErr != nil {
		return failed(loadErr)
	}

	rows := make([][]Cell, 0, len(devices))
	for _, device := range devices {
		rows = append(rows, []Cell{
			plain(device.Name),
			plain(device.Model),
			toned(string(device.Type), ToneMuted),
			plain(orPlaceholder(device.IP)),
			deviceState(device),
			firmware(device),
			plain(format.Duration(device.Uptime)),
			plain(strconv.Itoa(device.Clients)),
		})
	}

	return outcome{data: devices, blocks: []Block{Table{
		Columns: []Column{
			{Header: labelName}, {Header: "Model", Flex: true}, {Header: "Type"}, {Header: "IP"},
			{Header: "State"}, {Header: "Version"}, {Header: "Uptime", Right: true}, {Header: labelClients, Right: true},
		},
		Rows:   rows,
		Empty:  "The site has no devices.",
		Footer: fmt.Sprintf("%d devices", len(devices)),
	}}}
}

// deviceState renders a device's state in the words of `unifi devices
// get`, with its tone.
func deviceState(device api.Device) Cell {
	switch device.State {
	case api.DeviceOnline:
		return toned("Online", ToneGood)
	case api.DeviceOffline:
		return toned("Offline", ToneBad)
	case api.DevicePendingAdoption:
		return toned("Pending", ToneWarn)
	case api.DeviceUpdating:
		return toned("Updating", ToneInfo)
	case api.DeviceAdopting:
		return toned("Adopting", ToneInfo)
	case api.DeviceUnknown:
	}

	return toned("Unknown", ToneMuted)
}

// firmware renders a device's firmware version, marked when an update is
// available.
func firmware(device api.Device) Cell {
	if device.Upgradable {
		return toned(device.Version+" *", ToneWarn)
	}

	return plain(orPlaceholder(device.Version))
}

// showDevice shows one device in detail.
func (shell *Shell) showDevice(ctx context.Context, args arguments) outcome {
	device, findErr := shell.findDevice(ctx, args.get("device"))
	if findErr != nil {
		return failed(findErr)
	}

	return outcome{data: device, blocks: deviceBlocks(device)}
}

// deviceBlocks describes a device.
func deviceBlocks(device api.Device) []Block {
	version := device.Version
	if device.Upgradable {
		version += " (" + device.UpgradeVersion + " available, `upgrade` installs it)"
	}

	state := deviceState(device)

	items := []Pair{
		{Label: "Model", Value: device.Model},
		{Label: "State", Value: state.Text, Tone: state.Tone},
		{Label: "Address", Value: orPlaceholder(device.IP)},
		{Label: labelMAC, Value: device.MAC},
		{Label: "Firmware", Value: version},
		{Label: "Uptime", Value: format.Duration(device.Uptime)},
		{Label: "Load", Value: "CPU " + format.Percent(device.CPUPercent) + ", memory " + format.Percent(device.MemoryPercent)},
		{Label: labelClients, Value: strconv.Itoa(device.Clients)},
		{Label: "Traffic", Value: "down " + format.Rate(device.RxRateBps) + ", up " + format.Rate(device.TxRateBps)},
	}

	if device.Uplink != nil {
		items = append(items, Pair{Label: labelUplink, Value: uplinkText(*device.Uplink)})
	}

	if len(device.Ports) > 0 {
		items = append(items, Pair{Label: "Ports", Value: portSummary(device.Ports)})
	}

	blocks := []Block{Pairs{Title: device.Name, Items: items}}

	if len(device.Radios) > 0 {
		blocks = append(blocks, radioTable(device.Radios))
	}

	return blocks
}

// uplinkText describes a device's uplink.
func uplinkText(uplink api.Uplink) string {
	if uplink.Wireless {
		return uplink.DeviceName + " (wireless mesh)"
	}

	text := uplink.DeviceName
	if uplink.PortIdx > 0 {
		text += " port " + strconv.Itoa(uplink.PortIdx)
	}

	if uplink.SpeedMbps > 0 {
		text += ", " + format.Speed(uplink.SpeedMbps)
	}

	return text
}

// portSummary counts the ports of a device by state.
func portSummary(ports []api.Port) string {
	up, disabled := 0, 0
	watts := 0.0

	for _, port := range ports {
		if port.Up {
			up++
		}

		if !port.Enabled {
			disabled++
		}

		watts += port.PoEWatts
	}

	summary := fmt.Sprintf("%d total, %d up, %d disabled", len(ports), up, disabled)
	if watts > 0 {
		summary += fmt.Sprintf(", PoE %.1f W", watts)
	}

	return summary
}

// radioTable lists the radios of an access point.
func radioTable(radios []api.Radio) Table {
	rows := make([][]Cell, 0, len(radios))
	for _, radio := range radios {
		rows = append(rows, []Cell{
			plain(radio.Band),
			plain(strconv.Itoa(radio.Channel)),
			plain(strconv.Itoa(radio.ChannelWidthMHz) + " MHz"),
			plain(strconv.Itoa(radio.TxPowerDBm) + " dBm"),
			plain(strconv.Itoa(radio.Clients)),
			plain(format.Percent(radio.UtilizationPercent)),
		})
	}

	return Table{
		Title: "Radios",
		Columns: []Column{
			{Header: "Band"}, {Header: "Channel", Right: true}, {Header: "Width", Right: true},
			{Header: "Power", Right: true}, {Header: labelClients, Right: true}, {Header: "Utilization", Right: true},
		},
		Rows: rows,
	}
}

// showInterfaces shows the faceplate and the port table of one device, or
// of every device with ports.
func (shell *Shell) showInterfaces(ctx context.Context, args arguments) outcome {
	return shell.interfaces(ctx, args, true)
}

// showInterfacesStatus shows the port tables alone.
func (shell *Shell) showInterfacesStatus(ctx context.Context, args arguments) outcome {
	return shell.interfaces(ctx, args, false)
}

// interfaces renders the ports of the selected devices.
func (shell *Shell) interfaces(ctx context.Context, args arguments, faceplate bool) outcome {
	devices, loadErr := shell.loadDevices(ctx)
	if loadErr != nil {
		return failed(loadErr)
	}

	if args.has("device") {
		device, findErr := query.FindDevice(devices, args.get("device"))
		if findErr != nil {
			return failed(humane.Wrap(findErr, fmt.Sprintf("No device matches %q.", args.get("device")),
				"List the devices with `show devices`."))
		}

		if len(device.Ports) == 0 {
			return failed(humane.New(fmt.Sprintf("The device %q has no ports.", device.Name),
				"Pick a switch or gateway; `show interfaces` lists every device with ports."))
		}

		devices = []api.Device{device}
	}

	blocks := []Block{}
	shown := []api.Device{}

	for _, device := range devices {
		if len(device.Ports) == 0 {
			continue
		}

		shown = append(shown, device)

		if faceplate {
			blocks = append(blocks, faceplateOf(device), portTable("", device))
			continue
		}

		blocks = append(blocks, portTable(device.Name, device))
	}

	if len(blocks) == 0 {
		blocks = append(blocks, info("No device of this site has ports."))
	}

	return outcome{data: shown, blocks: blocks}
}

// faceplateOf draws the front of a device.
func faceplateOf(device api.Device) Faceplate {
	ports := make([]FaceplatePort, 0, len(device.Ports))
	for _, port := range device.Ports {
		ports = append(ports, FaceplatePort{
			Idx: port.Idx, Up: port.Up, Enabled: port.Enabled, SpeedMbps: port.SpeedMbps,
			PoE: port.PoEActive, Uplink: port.Uplink, SFP: strings.HasPrefix(strings.ToUpper(port.Connector), "SFP"),
		})
	}

	return Faceplate{Title: device.Name, Subtitle: device.Model + " " + orPlaceholder(device.IP), Ports: ports}
}

// portTable lists the ports of a device the way `show interfaces status`
// does on a switch.
func portTable(title string, device api.Device) Table {
	rows := make([][]Cell, 0, len(device.Ports))
	for _, port := range device.Ports {
		rows = append(rows, []Cell{
			plain(strconv.Itoa(port.Idx)),
			plain(port.Name),
			portStatus(port),
			plain(orPlaceholder(port.NativeNetwork)),
			plain(orPlaceholder(port.Profile)),
			plain(portSpeed(port)),
			portPoE(port),
			toned(orPlaceholder(port.ConnectedTo), ToneMuted),
		})
	}

	return Table{
		Title: title,
		Columns: []Column{
			{Header: "Port", Right: true}, {Header: labelName}, {Header: "Status"}, {Header: "Vlan", Flex: true},
			{Header: "Profile", Flex: true}, {Header: "Speed", Right: true}, {Header: "PoE"}, {Header: "Connected to", Flex: true},
		},
		Rows: rows,
	}
}

// portStatus renders a port's status in the words of a switch.
func portStatus(port api.Port) Cell {
	switch {
	case !port.Enabled:
		return toned("disabled", ToneBad)
	case port.Up:
		return toned("connected", ToneGood)
	}

	return toned("notconnect", ToneMuted)
}

// portSpeed renders a port's negotiated speed, "auto" while it has no link.
func portSpeed(port api.Port) string {
	if !port.Up || port.SpeedMbps <= 0 {
		return "auto"
	}

	return format.Speed(port.SpeedMbps)
}

// portPoE renders a port's PoE mode and draw.
func portPoE(port api.Port) Cell {
	if !port.PoECapable {
		return toned(format.Placeholder, ToneMuted)
	}

	mode := poeWord(port.PoEMode)
	if port.PoEActive {
		return toned(fmt.Sprintf("%s %.1f W", mode, port.PoEWatts), ToneWarn)
	}

	return plain(mode)
}

// poeWord returns the word the shell uses for a PoE mode.
func poeWord(mode api.PoEMode) string {
	switch mode {
	case api.PoE24V:
		return "24v"
	case api.PoEAuto, api.PoEOff, api.PoEPassthrough:
		return string(mode)
	}

	return orPlaceholder(string(mode))
}

// showInterface shows one port in detail.
func (shell *Shell) showInterface(ctx context.Context, args arguments) outcome {
	device, findErr := shell.findDevice(ctx, args.get("device"))
	if findErr != nil {
		return failed(findErr)
	}

	port, portErr := findPort(device, args.get("port"))
	if portErr != nil {
		return failed(portErr)
	}

	return outcome{data: port, blocks: []Block{portPairs(device, port)}}
}

// portPairs describes one port.
func portPairs(device api.Device, port api.Port) Pairs {
	status := portStatus(port)

	duplex := "half-duplex"
	if port.FullDuplex {
		duplex = "full-duplex"
	}

	link := "no link"
	if port.Up {
		link = format.Speed(port.SpeedMbps) + " " + duplex
	}

	admin := Pair{Label: "Admin state", Value: "enabled"}
	if !port.Enabled {
		admin = Pair{Label: "Admin state", Value: "shutdown", Tone: ToneBad}
	}

	poe := portPoE(port)

	return Pairs{
		Title: fmt.Sprintf("%s port %d (%s)", device.Name, port.Idx, port.Name),
		Items: []Pair{
			{Label: "Status", Value: status.Text, Tone: status.Tone},
			admin,
			{Label: "Link", Value: link + ", max " + format.Speed(port.MaxSpeedMbps) + ", " + orPlaceholder(port.Connector)},
			{Label: "Profile", Value: orPlaceholder(port.Profile)},
			{Label: "Native network", Value: orPlaceholder(port.NativeNetwork)},
			{Label: "PoE", Value: poe.Text, Tone: poe.Tone},
			{Label: "Connected to", Value: orPlaceholder(port.ConnectedTo)},
			{Label: "Input rate", Value: format.Rate(port.RxRateBps) + ", " + format.Bytes(port.RxBytes) + " total"},
			{Label: "Output rate", Value: format.Rate(port.TxRateBps) + ", " + format.Bytes(port.TxBytes) + " total"},
		},
	}
}

// showPoE lists the PoE ports of one device or of every device.
func (shell *Shell) showPoE(ctx context.Context, args arguments) outcome {
	devices, loadErr := shell.loadDevices(ctx)
	if loadErr != nil {
		return failed(loadErr)
	}

	if args.has("device") {
		device, findErr := query.FindDevice(devices, args.get("device"))
		if findErr != nil {
			return failed(humane.Wrap(findErr, fmt.Sprintf("No device matches %q.", args.get("device")),
				"List the devices with `show devices`."))
		}

		devices = []api.Device{device}
	}

	rows := [][]Cell{}
	total := 0.0
	delivering := 0

	for _, device := range devices {
		for _, port := range device.Ports {
			if !port.PoECapable {
				continue
			}

			if port.PoEActive {
				delivering++
			}

			total += port.PoEWatts
			rows = append(rows, poeRow(device, port))
		}
	}

	return outcome{data: devices, blocks: []Block{Table{
		Columns: []Column{
			{Header: "Device", Flex: true}, {Header: "Port", Right: true}, {Header: labelName, Flex: true},
			{Header: "Mode"}, {Header: "Oper"}, {Header: "Power", Right: true},
		},
		Rows:   rows,
		Empty:  "No port can deliver PoE.",
		Footer: fmt.Sprintf("%.1f W delivered on %d of %d PoE ports", total, delivering, len(rows)),
	}}}
}

// poeRow renders one PoE port.
func poeRow(device api.Device, port api.Port) []Cell {
	oper := toned("off", ToneMuted)

	switch {
	case port.PoEActive:
		oper = toned("on", ToneGood)
	case port.PoEMode != api.PoEOff && port.Enabled:
		oper = toned("searching", ToneMuted)
	}

	return []Cell{
		plain(device.Name),
		plain(strconv.Itoa(port.Idx)),
		plain(port.Name),
		plain(poeWord(port.PoEMode)),
		oper,
		plain(fmt.Sprintf("%.1f W", port.PoEWatts)),
	}
}

// showNetworks lists the networks.
func (shell *Shell) showNetworks(ctx context.Context, _ arguments) outcome {
	return shell.showKind(ctx, resource.KindNetwork)
}

// showWifi lists the WiFi networks.
func (shell *Shell) showWifi(ctx context.Context, _ arguments) outcome {
	return shell.showKind(ctx, resource.KindWifiBroadcast)
}

// showPortProfiles lists the port profiles.
func (shell *Shell) showPortProfiles(ctx context.Context, _ arguments) outcome {
	return shell.showKind(ctx, resource.KindPortProfile)
}

// showFirewallZones lists the firewall zones.
func (shell *Shell) showFirewallZones(ctx context.Context, _ arguments) outcome {
	return shell.showKind(ctx, resource.KindFirewallZone)
}

// showFirewallPolicies lists the firewall policies.
func (shell *Shell) showFirewallPolicies(ctx context.Context, _ arguments) outcome {
	return shell.showKind(ctx, resource.KindFirewallPolicy)
}

// showKind lists the objects of a kind.
func (shell *Shell) showKind(ctx context.Context, kind api.Kind) outcome {
	descriptor, manifests, listErr := shell.listKind(ctx, string(kind))
	if listErr != nil {
		return failed(listErr)
	}

	return outcome{data: manifests, blocks: []Block{Objects{
		Descriptor: descriptor, Manifests: manifests, References: shell.references(ctx, descriptor),
	}}}
}

// listKind lists the objects of a kind by any of its names.
func (shell *Shell) listKind(ctx context.Context, kindName string) (resource.Descriptor, []api.Manifest, humane.Error) {
	descriptor, known := shell.backend.Registry().Lookup(kindName)
	if !known {
		return resource.Descriptor{}, nil, humane.New(fmt.Sprintf("%q is not a known kind.", kindName),
			fmt.Sprintf("Use one of: %s.", strings.Join(shell.backend.Registry().Kinds(), ", ")))
	}

	manifests, listErr := shell.backend.Client().ListResources(ctx, shell.backend.Site(), descriptor)
	if listErr != nil {
		return descriptor, nil, humane.Wrap(listErr, fmt.Sprintf("The %s could not be listed.", descriptor.HumanPlural()),
			"Check that the controller is reachable and supports this kind.")
	}

	shell.cache.setObjects(descriptor.Kind, manifests)

	return descriptor, manifests, nil
}

// references lists the kinds a descriptor's columns refer to and maps
// their identifiers onto names. Kinds that cannot be listed are left out;
// their identifiers are then shown as they are.
func (shell *Shell) references(ctx context.Context, descriptor resource.Descriptor) map[api.Kind]map[string]string {
	references := map[api.Kind]map[string]string{}

	for _, column := range descriptor.Columns {
		if column.Reference == "" || column.Wide {
			continue
		}

		if _, listed := references[column.Reference]; listed {
			continue
		}

		_, manifests, listErr := shell.listKind(ctx, string(column.Reference))
		if listErr != nil {
			continue
		}

		names := make(map[string]string, len(manifests))
		for _, current := range manifests {
			names[current.Metadata.ID] = current.Metadata.Name
		}

		references[column.Reference] = names
	}

	return references
}

// showEvents shows the newest entries of the system log.
func (shell *Shell) showEvents(ctx context.Context, args arguments) outcome {
	count := defaultEventCount

	if args.has("count") {
		parsed, parseErr := strconv.Atoi(args.get("count"))
		if parseErr != nil || parsed < 1 || parsed > maxEventCount {
			return failed(humane.New(fmt.Sprintf("%q is not a number of events.", args.get("count")),
				fmt.Sprintf("Use a number from 1 to %d, as in `show events 50`.", maxEventCount)))
		}

		count = parsed
	}

	events, listErr := shell.backend.Client().Events(ctx, shell.backend.Site(), api.EventQuery{Limit: count})
	if listErr != nil {
		return failed(humane.Wrap(listErr, "The events could not be listed.",
			"Check that the controller is reachable, then try again."))
	}

	now := shell.options.now()
	rows := make([][]Cell, 0, len(events))

	for _, event := range events {
		rows = append(rows, []Cell{
			toned(format.Since(now, event.Time), ToneMuted),
			severityCell(event.Severity),
			toned(string(event.Category), ToneMuted),
			plain(orPlaceholder(event.Subject)),
			plain(event.Message),
		})
	}

	return outcome{data: events, blocks: []Block{Table{
		Columns: []Column{
			{Header: "When", Right: true}, {Header: "Severity"}, {Header: "Category"},
			{Header: "Subject", Flex: true}, {Header: "Message", Flex: true},
		},
		Rows:  rows,
		Empty: "The system log is empty.",
	}}}
}

// severityCell renders an event's severity with its tone.
func severityCell(severity api.EventSeverity) Cell {
	switch severity {
	case api.SeverityCritical:
		return toned(string(severity), ToneBad)
	case api.SeverityWarning:
		return toned(string(severity), ToneWarn)
	case api.SeverityInfo:
	}

	return toned(string(severity), ToneInfo)
}

// showTopology shows how devices and clients are connected.
func (shell *Shell) showTopology(ctx context.Context, _ arguments) outcome {
	devices, devicesErr := shell.loadDevices(ctx)
	if devicesErr != nil {
		return failed(devicesErr)
	}

	clients, clientsErr := shell.loadClients(ctx)
	if clientsErr != nil {
		return failed(clientsErr)
	}

	tree := topology.Build(devices, clients, topology.Options{Clients: true})

	roots := make([]TreeNode, 0, len(tree.Roots))
	for _, root := range tree.Roots {
		if root != nil {
			roots = append(roots, topologyNode(*root))
		}
	}

	return outcome{data: tree, blocks: []Block{Tree{Roots: roots, Empty: "The site has no devices."}}}
}

// topologyNode converts a topology node into a tree node.
func topologyNode(current topology.Node) TreeNode {
	converted := TreeNode{Label: current.Name(), Suffix: linkText(current)}

	switch {
	case current.Device != nil && current.Device.State != api.DeviceOnline:
		converted.Tone = ToneBad
	case current.Device != nil:
		converted.Tone = ToneAccent
	case current.Client != nil && current.Client.Blocked:
		converted.Tone = ToneBad
	}

	for _, child := range current.Children {
		if child != nil {
			converted.Children = append(converted.Children, topologyNode(*child))
		}
	}

	return converted
}

// linkText describes a node and how it hangs off its parent.
func linkText(current topology.Node) string {
	parts := []string{}

	if current.Device != nil {
		parts = append(parts, current.Device.Model, orPlaceholder(current.Device.IP))
	}

	if current.Client != nil {
		parts = append(parts, orPlaceholder(current.Client.IP))
	}

	switch {
	case current.Link.Wireless && current.Link.Band != "":
		parts = append(parts, "WiFi "+current.Link.Band+" "+format.Signal(current.Link.SignalDBm))
	case current.Link.Wireless:
		parts = append(parts, "wireless")
	case current.Link.PortIdx > 0:
		parts = append(parts, "port "+strconv.Itoa(current.Link.PortIdx))
	}

	return strings.Join(parts, "  ")
}

// showSites lists the sites of the controller and marks the current one.
func (shell *Shell) showSites(ctx context.Context, _ arguments) outcome {
	sites, listErr := shell.backend.Sites(ctx)
	if listErr != nil {
		return failed(humane.Wrap(listErr, "The sites could not be listed.",
			"Check that the controller is reachable, then try again."))
	}

	shell.cache.setSites(sites)

	current := shell.backend.Site()
	rows := make([][]Cell, 0, len(sites))

	for _, site := range sites {
		marker := plain("")
		if site.ID == current.ID {
			marker = toned("*", ToneAccent)
		}

		rows = append(rows, []Cell{marker, plain(site.Name), toned(site.InternalReference, ToneMuted), toned(site.ID, ToneMuted)})
	}

	return outcome{data: sites, blocks: []Block{Table{
		Columns: []Column{{Header: ""}, {Header: labelName, Flex: true}, {Header: "Reference"}, {Header: "ID"}},
		Rows:    rows,
		Footer:  "* current site; switch with `site <name>`",
	}}}
}

// versionInfo is the structured form of `show version`.
type versionInfo struct {
	// Network is the UniFi Network version of the controller.
	Network string `json:"network"`

	// CLI is the version of unifi-cli.
	CLI string `json:"cli"`

	// Context is the context the shell is attached to.
	Context string `json:"context"`

	// Site is the site commands act on.
	Site string `json:"site"`
}

// showVersion shows the controller and CLI versions.
func (shell *Shell) showVersion(ctx context.Context, _ arguments) outcome {
	controller, infoErr := shell.backend.Client().Info(ctx)
	if infoErr != nil {
		return failed(humane.Wrap(infoErr, "The controller did not report its version.",
			"Check that the controller is reachable, then try again."))
	}

	version := versionInfo{
		Network: controller.ApplicationVersion, CLI: shell.options.version,
		Context: shell.backend.ContextName(), Site: shell.backend.Site().Name,
	}

	return outcome{data: version, blocks: []Block{Pairs{Items: []Pair{
		{Label: "UniFi Network", Value: version.Network},
		{Label: "unifi-cli", Value: version.CLI},
		{Label: "Context", Value: version.Context},
		{Label: "Site", Value: version.Site},
	}}}}
}

// showRunningConfig shows the site's configuration as manifests.
func (shell *Shell) showRunningConfig(ctx context.Context, args arguments) outcome {
	exportOptions := manifest.ExportOptions{SkipUnavailable: true}
	if args.has("kind") {
		exportOptions.Kinds = []string{args.get("kind")}
	}

	manifests, skipped, exportErr := manifest.Export(ctx, shell.backend.Client(), shell.backend.Site(), shell.backend.Registry(), exportOptions)
	if exportErr != nil {
		return failed(humane.Wrap(exportErr, "The running configuration could not be read.",
			"Limit the output to one kind, as in `show running-config network`."))
	}

	var body bytes.Buffer

	fmt.Fprintf(&body, "# running-config of site %q: %d objects\n", shell.backend.Site().Name, len(manifests))

	for _, descriptor := range skipped {
		fmt.Fprintf(&body, "# skipped %s: the controller could not list them\n", descriptor.HumanPlural())
	}

	if encodeErr := manifest.EncodeYAML(&body, manifests); encodeErr != nil {
		return failed(humane.Wrap(encodeErr, "The running configuration could not be rendered.",
			"Limit the output to one kind, as in `show running-config network`."))
	}

	return outcome{data: manifests, blocks: []Block{Text{Body: strings.TrimRight(body.String(), "\n")}}}
}

// showHistory shows the lines entered in the shell.
func (shell *Shell) showHistory(_ arguments) outcome {
	entries := shell.options.history.Entries()
	lines := make([]string, 0, len(entries))

	for index, entry := range entries {
		lines = append(lines, fmt.Sprintf("%5d  %s", index+1, entry))
	}

	return outcome{data: entries, blocks: []Block{Text{Body: strings.Join(lines, "\n")}}}
}
