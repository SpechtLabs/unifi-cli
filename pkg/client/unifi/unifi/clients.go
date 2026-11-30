package unifi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// Clients implements unifi.Client. The official API lists the connected
// clients; the internal API adds wireless and traffic details and the
// clients that are blocked and therefore offline.
func (client *Client) Clients(ctx context.Context, site api.Site) ([]api.Client, humane.Error) {
	var (
		official = &clientSink{all: []officialClient{}}
		itemsErr humane.Error
		uplinks  map[string]uplinkDevice
		stations map[string]legacyClient
		known    []legacyClient
	)

	parallel(
		func() { itemsErr = client.listInto(ctx, sitePath(site)+"/clients", official) },
		func() { uplinks = client.uplinkDevices(ctx, site) },
		func() { stations = client.stationsByMAC(optional(ctx), site) },
		func() { known = client.knownClients(optional(ctx), site) },
	)

	if itemsErr != nil {
		return nil, humane.Wrap(itemsErr, fmt.Sprintf("The clients of site %q cannot be listed.", site.Name),
			"Run `unifi sites get` to check that the site exists and the API key can access it.")
	}

	clients := make([]api.Client, 0, len(official.all))
	seen := map[string]bool{}

	for _, wire := range official.all {
		converted := convertOfficialClient(wire, uplinks)
		if station, found := stations[converted.MAC]; found && converted.MAC != "" {
			converted = enrichClient(converted, station, uplinks)
		}

		seen[converted.MAC] = true
		clients = append(clients, converted)
	}

	return append(clients, blockedClients(known, seen)...), nil
}

// clientSink collects the pages of the official client list.
type clientSink struct {
	all  []officialClient
	part []officialClient
}

func (sink *clientSink) chunk() any {
	sink.part = nil

	return &sink.part
}

func (sink *clientSink) keep() int {
	sink.all = append(sink.all, sink.part...)

	return len(sink.part)
}

// knownClients fetches the controller's client records, which is where the
// blocked clients are found. It returns nothing when the client was told
// not to list blocked clients or the records cannot be read.
func (client *Client) knownClients(ctx context.Context, site api.Site) []legacyClient {
	if !client.blocked {
		return nil
	}

	var known []legacyClient
	if err := client.legacyGet(ctx, legacyPath(site)+"/rest/user", &known); err != nil {
		client.degraded(ctx, err, "the known-clients list", "the connected clients only")

		return nil
	}

	return known
}

// uplinkDevice is what a client listing needs to know about a device.
type uplinkDevice struct {
	mac  string
	name string
}

// uplinkDevices maps device identifiers and MAC addresses to devices, so
// clients can name the switch or access point they are attached to.
func (client *Client) uplinkDevices(ctx context.Context, site api.Site) map[string]uplinkDevice {
	devices := map[string]uplinkDevice{}

	official, err := client.officialDevices(ctx, site)
	if err != nil {
		client.logger.WarnContext(ctx, "devices unavailable for client uplinks", "site", site.Name, "error", err.Error())

		return devices
	}

	for _, wire := range official {
		entry := uplinkDevice{mac: normalizeMAC(wire.MACAddress), name: wire.Name}
		devices[wire.ID] = entry
		devices[entry.mac] = entry
	}

	return devices
}

// legacyClients fetches the internal client objects.
func (client *Client) legacyClients(ctx context.Context, site api.Site) ([]legacyClient, humane.Error) {
	var stations []legacyClient
	if err := client.legacyGet(ctx, legacyPath(site)+"/stat/sta", &stations); err != nil {
		return nil, err
	}

	return stations, nil
}

func (client *Client) stationsByMAC(ctx context.Context, site api.Site) map[string]legacyClient {
	byMAC := map[string]legacyClient{}

	stations, err := client.legacyClients(ctx, site)
	if err != nil {
		client.degraded(ctx, err, "the internal client API", "the official API")

		return byMAC
	}

	for _, station := range stations {
		byMAC[normalizeMAC(station.MAC)] = station
	}

	return byMAC
}

func convertOfficialClient(wire officialClient, uplinks map[string]uplinkDevice) api.Client {
	converted := api.Client{
		ID:          wire.ID,
		Name:        wire.Name,
		MAC:         normalizeMAC(wire.MACAddress),
		IP:          wire.IPAddress,
		Type:        clientType(wire.Type),
		ConnectedAt: wire.ConnectedAt,
		Guest:       wire.Access.Type == "GUEST",
		Online:      true,
	}

	if uplink, found := uplinks[wire.UplinkDeviceID]; found {
		converted.UplinkDeviceMAC = uplink.mac
		converted.UplinkDeviceName = uplink.name
	}

	if converted.Name == "" {
		converted.Name = converted.MAC
	}

	return converted
}

// clientType maps the official API's client types. Teleport is a VPN.
func clientType(wire string) api.ClientType {
	switch wire {
	case "WIRED":
		return api.ClientWired
	case "VPN", "TELEPORT":
		return api.ClientVPN
	default:
		return api.ClientWireless
	}
}

// stationName is the alias, else the hostname, else the MAC address.
func stationName(station legacyClient) string {
	switch {
	case station.Name != "":
		return station.Name
	case station.Hostname != "":
		return station.Hostname
	default:
		return normalizeMAC(station.MAC)
	}
}

// enrichClient adds what the internal API knows to a client.
func enrichClient(converted api.Client, station legacyClient, uplinks map[string]uplinkDevice) api.Client {
	converted.Hostname = station.Hostname
	converted.Vendor = station.OUI
	converted.Network = station.Network
	converted.VLAN = station.VLAN.int()
	converted.Experience = station.Satisfaction.int()
	converted.TxBytes = station.TxBytes.int64()
	converted.RxBytes = station.RxBytes.int64()
	converted.TxRateBps = bitsPerSecond(station.TxRate)
	converted.RxRateBps = bitsPerSecond(station.RxRate)
	converted.Guest = converted.Guest || station.IsGuest
	converted.Blocked = station.Blocked

	if converted.Name == "" || converted.Name == converted.MAC {
		converted.Name = stationName(station)
	}

	if converted.ConnectedAt.IsZero() && station.AssocTime > 0 {
		converted.ConnectedAt = time.Unix(station.AssocTime.int64(), 0).UTC()
	}

	uplinkMAC := station.APMAC
	if station.IsWired {
		uplinkMAC = station.SwMAC
		converted.UplinkPortIdx = station.SwPort.int()
	} else {
		converted.SSID = station.ESSID
		converted.Band = bandOfRadio(station.Radio)
		converted.Channel = station.Channel.int()
		converted.SignalDBm = station.Signal.int()
	}

	if uplinkMAC == "" {
		return converted
	}

	converted.UplinkDeviceMAC = normalizeMAC(uplinkMAC)
	if uplink, found := uplinks[converted.UplinkDeviceMAC]; found {
		converted.UplinkDeviceName = uplink.name
	}

	return converted
}

// blockedClients lists the blocked clients the official API does not report
// because they are not connected.
func blockedClients(known []legacyClient, seen map[string]bool) []api.Client {
	blocked := []api.Client{}

	for _, record := range known {
		mac := normalizeMAC(record.MAC)
		if !record.Blocked || seen[mac] {
			continue
		}

		blocked = append(blocked, api.Client{
			ID:       record.ID,
			Name:     stationName(record),
			Hostname: record.Hostname,
			MAC:      mac,
			IP:       record.FixedIP,
			Type:     blockedType(record),
			Vendor:   record.OUI,
			Guest:    record.IsGuest,
			Blocked:  true,
		})
	}

	return blocked
}

func blockedType(record legacyClient) api.ClientType {
	if record.IsWired {
		return api.ClientWired
	}

	return api.ClientWireless
}

// ClientAction implements unifi.Client. Client actions only exist in the
// internal API.
func (client *Client) ClientAction(ctx context.Context, site api.Site, target api.Client, action api.ClientAction) humane.Error {
	commands := map[api.ClientAction]string{
		api.ClientActionBlock:     "block-sta",
		api.ClientActionUnblock:   "unblock-sta",
		api.ClientActionReconnect: "kick-sta",
		api.ClientActionForget:    "forget-sta",
	}

	name, known := commands[action]
	if !known {
		return humane.New(fmt.Sprintf("The client action %q is not supported.", action),
			"Use one of block, unblock, reconnect or forget.")
	}

	if target.MAC == "" {
		return humane.New(fmt.Sprintf("Client %q has no MAC address, so the action %q cannot be performed on it.", target.Name, action),
			"VPN clients are managed through their VPN server; disable or remove their VPN user instead.")
	}

	body := command(name, target.MAC)
	if action == api.ClientActionForget {
		delete(body, "mac")
		body["macs"] = []string{normalizeMAC(target.MAC)}
	}

	if _, err := client.legacy(ctx, http.MethodPost, legacyPath(site)+"/cmd/stamgr", body); err != nil {
		return humane.Wrap(err, fmt.Sprintf("The action %q on client %q failed.", action, target.Name),
			"Run `unifi clients get` to check the client still exists.",
			"Check that the API key belongs to an administrator with write access.")
	}

	return nil
}
