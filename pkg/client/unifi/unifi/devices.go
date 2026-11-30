package unifi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// Devices implements unifi.Client. The official API is authoritative for
// identity and state; the internal API adds statistics, ports and radios.
func (client *Client) Devices(ctx context.Context, site api.Site) ([]api.Device, humane.Error) {
	sources := client.deviceSources(ctx, site)
	if sources.officialErr != nil {
		return nil, humane.Wrap(sources.officialErr, fmt.Sprintf("The devices of site %q cannot be listed.", site.Name),
			"Run `unifi sites get` to check that the site exists and the API key can access it.")
	}

	devices := make([]api.Device, 0, len(sources.official))
	for _, wire := range sources.official {
		devices = append(devices, convertOfficialDevice(wire))
	}

	if sources.legacyErr != nil {
		client.degraded(ctx, sources.legacyErr, "the internal device API", "the official API")
	}

	related := client.relatedNames(ctx, sources)
	unmatched := []int{}

	for index := range devices {
		if wire, found := sources.legacy[devices[index].MAC]; found {
			devices[index] = enrichDevice(devices[index], wire, related)

			continue
		}

		unmatched = append(unmatched, index)
	}

	client.enrichUnmatched(optional(ctx), officialEnrichment{site: site, devices: devices, official: sources.official}, unmatched)

	return devices, nil
}

// deviceSources is everything a device listing reads, fetched at once.
type deviceSources struct {
	official    []officialDevice
	officialErr humane.Error
	legacy      map[string]legacyDevice
	legacyErr   humane.Error
	profiles    map[string]string
	profilesErr humane.Error
	networks    map[string]string
	networksErr humane.Error
	stations    []legacyClient
	stationsErr humane.Error
}

// deviceSources fetches the official list and everything the internal API
// adds to it concurrently.
func (client *Client) deviceSources(ctx context.Context, site api.Site) *deviceSources {
	sources := &deviceSources{}

	parallel(
		func() { sources.official, sources.officialErr = client.officialDevices(ctx, site) },
		func() { sources.legacy, sources.legacyErr = client.legacyDevices(optional(ctx), site) },
		func() { sources.profiles, sources.profilesErr = client.namesByID(optional(ctx), site, "rest/portconf") },
		func() {
			sources.networks, sources.networksErr = client.namesByID(optional(ctx), site, "rest/networkconf")
		},
		func() { sources.stations, sources.stationsErr = client.legacyClients(optional(ctx), site) },
	)

	return sources
}

// officialEnrichment is the work of completing devices from the official
// API when the internal API does not know them.
type officialEnrichment struct {
	site     api.Site
	devices  []api.Device
	official []officialDevice
}

// enrichUnmatched completes the devices at the given indexes from the
// official API, concurrently and in place.
func (client *Client) enrichUnmatched(ctx context.Context, work officialEnrichment, indexes []int) {
	tasks := make([]func(), 0, len(indexes))

	for _, index := range indexes {
		tasks = append(tasks, func() {
			work.devices[index] = client.enrichFromOfficial(ctx, work.site, work.devices[index], work.official)
		})
	}

	parallel(tasks...)
}

func (client *Client) officialDevices(ctx context.Context, site api.Site) ([]officialDevice, humane.Error) {
	sink := &deviceSink{all: []officialDevice{}}
	if err := client.listInto(ctx, sitePath(site)+"/devices", sink); err != nil {
		return nil, err
	}

	return sink.all, nil
}

// deviceSink collects the pages of the official device list.
type deviceSink struct {
	all  []officialDevice
	part []officialDevice
}

func (sink *deviceSink) chunk() any {
	sink.part = nil

	return &sink.part
}

func (sink *deviceSink) keep() int {
	sink.all = append(sink.all, sink.part...)

	return len(sink.part)
}

// legacyDevices fetches the internal device objects, keyed by MAC address.
func (client *Client) legacyDevices(ctx context.Context, site api.Site) (map[string]legacyDevice, humane.Error) {
	var wire []legacyDevice
	if err := client.legacyGet(ctx, legacyPath(site)+"/stat/device", &wire); err != nil {
		return nil, err
	}

	byMAC := make(map[string]legacyDevice, len(wire))
	for _, device := range wire {
		byMAC[normalizeMAC(device.MAC)] = device
	}

	return byMAC, nil
}

// legacyStateOnline is the internal API's state number of a connected device.
const legacyStateOnline = 1

func convertOfficialDevice(wire officialDevice) api.Device {
	if wire.Name == "" {
		wire.Name = wire.Model
	}

	return api.Device{
		ID:         wire.ID,
		Name:       wire.Name,
		Model:      wire.Model,
		Type:       deviceType("", wire.Model, wire.Features),
		MAC:        normalizeMAC(wire.MACAddress),
		IP:         wire.IPAddress,
		State:      deviceState(wire.State),
		Version:    wire.FirmwareVersion,
		Upgradable: wire.FirmwareUpdatable,
	}
}

// relatedNames is what the internal API knows about the things ports point
// at: profile names, network names and what is plugged in where.
type relatedNames struct {
	profiles map[string]string
	networks map[string]string
	attached map[string]string
}

func attachmentKey(mac string, portIdx int) string {
	return normalizeMAC(mac) + "#" + strconv.Itoa(portIdx)
}

// relatedNames collects the names used to describe ports. Each source is
// optional: a failing lookup only leaves those names empty.
func (client *Client) relatedNames(ctx context.Context, sources *deviceSources) relatedNames {
	related := relatedNames{profiles: map[string]string{}, networks: map[string]string{}, attached: map[string]string{}}
	if sources == nil || sources.legacyErr != nil {
		return related
	}

	if sources.profilesErr == nil {
		related.profiles = sources.profiles
	} else {
		client.degraded(ctx, sources.profilesErr, "the port profile list", "ports without profile names")
	}

	if sources.networksErr == nil {
		related.networks = sources.networks
	} else {
		client.degraded(ctx, sources.networksErr, "the internal network list", "ports without network names")
	}

	if sources.stationsErr == nil {
		related.attachClients(sources.stations)
	} else {
		client.degraded(ctx, sources.stationsErr, "the internal client API", "ports without client labels")
	}

	related.attachDevices(sources.legacy)

	return related
}

// attachClients records which wired client sits on which switch port.
func (related relatedNames) attachClients(stations []legacyClient) {
	for _, station := range stations {
		if station.IsWired && station.SwMAC != "" {
			related.attached[attachmentKey(station.SwMAC, station.SwPort.int())] = stationName(station)
		}
	}
}

// attachDevices records which connected device is uplinked to which port. A
// device wins over a client seen on the same port.
func (related relatedNames) attachDevices(legacy map[string]legacyDevice) {
	for _, device := range legacy {
		uplink := device.Uplink
		if device.State.int() != legacyStateOnline || device.Name == "" || uplink == nil || isGateway(device.Type) {
			continue
		}

		if uplink.MAC != "" && uplink.Type != uplinkWireless {
			related.attached[attachmentKey(uplink.MAC, uplink.RemotePort.int())] = device.Name
		}
	}
}

// enrichDevice adds what the internal API knows to a device.
func enrichDevice(device api.Device, wire legacyDevice, related relatedNames) api.Device {
	device.LegacyID = wire.ID
	device.Type = deviceType(wire.Type, device.Model, nil)
	device.Upgradable = device.Upgradable || wire.Upgradable
	device.UpgradeVersion = wire.UpgradeTo
	device.Uptime = time.Duration(wire.Uptime.int64()) * time.Second
	device.CPUPercent = float64(wire.SystemStats.CPU)
	device.MemoryPercent = float64(wire.SystemStats.Mem)
	device.Clients = wire.NumSta.int()
	device.TxBytes = wire.TxBytes.int64()
	device.RxBytes = wire.RxBytes.int64()
	device.TxRateBps = bitsPerSecond(wire.TxRate)
	device.RxRateBps = bitsPerSecond(wire.RxRate)
	device.Ports = convertPorts(device.MAC, wire.PortTable, related)
	device.Radios = convertRadios(wire)

	if device.Model == "" {
		device.Model = modelName(wire.Model)
	}

	if device.Name == "" {
		device.Name = wire.Name
	}

	// A gateway's uplink is the internet: what it reports there is the
	// provider's modem, not a UniFi device. The gateway is the tree's root.
	if wire.Uplink != nil && device.Type != api.DeviceGateway {
		device.Uplink = convertUplink(*wire.Uplink)
	}

	return device
}

// uplinkWireless is the internal API's uplink type of a mesh link.
const uplinkWireless = "wireless"

// convertUplink returns nil for uplinks that do not point at a device, as
// on gateways, whose uplink is the internet.
func convertUplink(wire legacyUplink) *api.Uplink {
	if wire.MAC == "" {
		return nil
	}

	return &api.Uplink{
		DeviceMAC:  normalizeMAC(wire.MAC),
		DeviceName: wire.DeviceName,
		PortIdx:    wire.RemotePort.int(),
		Wireless:   wire.Type == uplinkWireless,
		SpeedMbps:  wire.Speed.int(),
	}
}

func convertPorts(deviceMAC string, table []legacyPort, related relatedNames) []api.Port {
	ports := make([]api.Port, 0, len(table))

	for _, wire := range table {
		idx := wire.Idx.int()
		port := api.Port{
			Idx:           idx,
			Name:          wire.Name,
			Up:            wire.Up,
			Enabled:       portEnabled(wire),
			Connector:     connectorOfMedia(wire.Media),
			SpeedMbps:     wire.Speed.int(),
			MaxSpeedMbps:  maxSpeedOfMedia(wire.Media),
			FullDuplex:    wire.FullDuplex,
			PoECapable:    wire.PortPoE,
			PoEActive:     wire.PoEEnable,
			PoEWatts:      float64(wire.PoEPower),
			Profile:       related.profiles[wire.PortconfID],
			NativeNetwork: related.networks[wire.NetworkID],
			Uplink:        wire.IsUplink,
			TxBytes:       wire.TxBytes.int64(),
			RxBytes:       wire.RxBytes.int64(),
			TxRateBps:     bitsPerSecond(wire.TxRate),
			RxRateBps:     bitsPerSecond(wire.RxRate),
			ConnectedTo:   related.attached[attachmentKey(deviceMAC, idx)],
		}

		if port.Name == "" {
			port.Name = defaultPortName(idx)
		}

		if wire.PortPoE {
			port.PoEMode = api.PoEMode(wire.PoEMode)
		}

		ports = append(ports, port)
	}

	return ports
}

// portEnabled reads the administrative state, which controllers report as
// "enable", "enabled" or both. A port is enabled unless one of them says no.
func portEnabled(wire legacyPort) bool {
	for _, state := range []*bool{wire.Enable, wire.Enabled} {
		if state != nil && !*state {
			return false
		}
	}

	return true
}

func defaultPortName(idx int) string {
	return "Port " + strconv.Itoa(idx)
}

func convertRadios(wire legacyDevice) []api.Radio {
	radios := make([]api.Radio, 0, len(wire.RadioTable))

	for _, configured := range wire.RadioTable {
		radio := api.Radio{
			Band:            bandOfRadio(configured.Radio),
			Channel:         configured.Channel.int(),
			ChannelWidthMHz: configured.Width.int(),
		}

		for _, stats := range wire.RadioTableStats {
			if stats.Radio != configured.Radio {
				continue
			}

			radio.TxPowerDBm = stats.TxPower.int()
			radio.Clients = stats.NumSta.int()
			radio.UtilizationPercent = float64(stats.Utilization)
			radio.InterferencePercent = float64(stats.Interference)
			radio.Satisfaction = stats.Satisfaction.int()

			if stats.Channel > 0 {
				radio.Channel = stats.Channel.int()
			}
		}

		radios = append(radios, radio)
	}

	return radios
}

// enrichFromOfficial adds a device's details and statistics from the
// official API. It is the fallback when the internal API has no answer;
// failures are logged and leave the device as listed.
func (client *Client) enrichFromOfficial(ctx context.Context, site api.Site, device api.Device, all []officialDevice) api.Device {
	path := sitePath(site) + "/devices/" + url.PathEscape(device.ID)

	details, found := client.detailsOfDevice(ctx, path)
	if !found {
		return device
	}

	if device.Type != api.DeviceGateway {
		device.Uplink = officialUplinkOf(details, all)
	}

	var interfaces officialInterfaces
	if json.Unmarshal(details.Interfaces, &interfaces) == nil {
		device.Ports = convertOfficialPorts(interfaces.Ports)
		device.Radios = convertOfficialRadios(interfaces.Radios)
	}

	if device.State != api.DeviceOnline {
		return device
	}

	var statistics officialStatistics
	if err := client.transport.Do(ctx, http.MethodGet, path+"/statistics/latest", nil, nil, &statistics); err != nil {
		client.degraded(ctx, err, "device statistics", "the device list only")

		return device
	}

	device.Uptime = time.Duration(statistics.UptimeSec) * time.Second
	device.CPUPercent = statistics.CPUUtilizationPct
	device.MemoryPercent = statistics.MemoryUtilizationPct

	// Direction: api.Device counts from the network's side, Tx being what
	// the device sends on toward its clients (their download) and Rx what
	// it takes from them. The official statistics describe the uplink from
	// the device's side instead: what it receives on the uplink is what it
	// then transmits downstream, and the other way round.
	device.TxRateBps = statistics.Uplink.RxRateBps
	device.RxRateBps = statistics.Uplink.TxRateBps

	return device
}

// detailsOfDevice returns a device's details from the official API. The
// endpoint mixes inventory (ports, radios) with state (link, speed, PoE,
// uplink) in one object, so the whole answer is only as fresh as any other
// read: the response cache keeps it for its short time to live and forgets
// it on every write through the client.
func (client *Client) detailsOfDevice(ctx context.Context, path string) (officialDevice, bool) {
	var details officialDevice
	if err := client.transport.Do(ctx, http.MethodGet, path, nil, nil, &details); err != nil {
		client.degraded(ctx, err, "device details", "the device list only")

		return officialDevice{}, false
	}

	return details, true
}

func officialUplinkOf(details officialDevice, all []officialDevice) *api.Uplink {
	if details.Uplink == nil || details.Uplink.DeviceID == "" {
		return nil
	}

	for _, candidate := range all {
		if candidate.ID == details.Uplink.DeviceID {
			return &api.Uplink{DeviceMAC: normalizeMAC(candidate.MACAddress), DeviceName: candidate.Name}
		}
	}

	return nil
}

func convertOfficialPorts(wire []officialPort) []api.Port {
	ports := make([]api.Port, 0, len(wire))

	for _, entry := range wire {
		port := api.Port{
			Idx:          entry.Idx,
			Name:         defaultPortName(entry.Idx),
			Up:           strings.EqualFold(entry.State, "UP"),
			Enabled:      true,
			Connector:    connectorOfOfficial(entry.Connector),
			SpeedMbps:    entry.SpeedMbps,
			MaxSpeedMbps: entry.MaxSpeedMbps,
			FullDuplex:   strings.EqualFold(entry.State, "UP"),
		}

		if entry.PoE != nil {
			port.PoECapable = true
			port.PoEActive = strings.EqualFold(entry.PoE.State, "UP")
			port.PoEMode = api.PoEOff

			if entry.PoE.Enabled {
				port.PoEMode = api.PoEAuto
			}
		}

		ports = append(ports, port)
	}

	return ports
}

func convertOfficialRadios(wire []officialRadio) []api.Radio {
	radios := make([]api.Radio, 0, len(wire))
	for _, entry := range wire {
		radios = append(radios, api.Radio{
			Band:            bandOfFrequency(entry.FrequencyGHz),
			Channel:         entry.Channel,
			ChannelWidthMHz: entry.ChannelWidthMHz,
		})
	}

	return radios
}

// DeviceAction implements unifi.Client. A restart goes through the official
// API; the other actions only exist in the internal API.
func (client *Client) DeviceAction(ctx context.Context, site api.Site, device api.Device, action api.DeviceAction) humane.Error {
	var err humane.Error

	switch action {
	case api.DeviceActionRestart:
		err = client.restart(ctx, site, device)
	case api.DeviceActionAdopt:
		err = client.deviceCommand(ctx, site, "devmgr", command("adopt", device.MAC))
	case api.DeviceActionUpgrade:
		err = client.deviceCommand(ctx, site, "devmgr", command("upgrade", device.MAC))
	case api.DeviceActionLocate:
		err = client.deviceCommand(ctx, site, "devmgr", command("set-locate", device.MAC))
	case api.DeviceActionUnlocate:
		err = client.deviceCommand(ctx, site, "devmgr", command("unset-locate", device.MAC))
	case api.DeviceActionForget:
		err = client.deviceCommand(ctx, site, "sitemgr", command("delete-device", device.MAC))
	default:
		return humane.New(fmt.Sprintf("The device action %q is not supported.", action),
			"Use one of restart, adopt, forget, upgrade, locate or unlocate.")
	}

	if err != nil {
		return humane.Wrap(err, fmt.Sprintf("The action %q on device %q failed.", action, device.Name),
			"Run `unifi devices get` to check the device's state; some actions need the device to be online.",
			"Check that the API key belongs to an administrator with write access.")
	}

	return nil
}

func (client *Client) restart(ctx context.Context, site api.Site, device api.Device) humane.Error {
	if device.ID != "" {
		path := sitePath(site) + "/devices/" + url.PathEscape(device.ID) + "/actions"

		err := client.transport.Do(optional(ctx), http.MethodPost, path, nil, document{"action": "RESTART"}, nil)
		if err == nil || !isMissing(err) {
			return err
		}

		client.degraded(ctx, err, "the official restart action", "the internal API")
	}

	return client.deviceCommand(ctx, site, "devmgr", command("restart", device.MAC))
}

// deviceCommand posts a command to one of the internal command managers.
func (client *Client) deviceCommand(ctx context.Context, site api.Site, manager string, body document) humane.Error {
	_, err := client.legacy(ctx, http.MethodPost, legacyPath(site)+"/cmd/"+manager, body)

	return err
}

// command builds the body of an internal command addressed by MAC address.
func command(name, mac string) document {
	return document{"cmd": name, "mac": normalizeMAC(mac)}
}
