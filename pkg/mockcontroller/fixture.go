package mockcontroller

import (
	"fmt"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// The administrators of the demo controller. The full-access API key acts as
// the owner, the read-only key as the viewer.
const (
	ownerName  = "admin"
	viewerName = "viewer"
)

// Names of the demo sites.
const (
	// DefaultSiteName is the display name of the main demo site.
	DefaultSiteName = "Default"

	// DefaultSiteRef is the internal reference of the main demo site.
	DefaultSiteRef = "default"

	// LakeHouseSiteName is the display name of the second demo site.
	LakeHouseSiteName = "Lake House"

	// LakeHouseSiteRef is the internal reference of the second demo site.
	LakeHouseSiteRef = "lakehouse"
)

const (
	megabyte        = 1_000_000
	hour            = 3600
	propagationRuns = 4
	factoryProfile  = "All"
	factoryNetwork  = "Default"
)

// newFixture builds the demo data set. Everything in it is invented; every
// timestamp is relative to now.
func newFixture(now time.Time) *state {
	return &state{
		sites:  []*site{defaultSite(now), lakeHouseSite(now)},
		admins: fixtureAdmins(now),
	}
}

func fixtureAdmins(now time.Time) []object {
	return []object{
		{
			"_id": objectIDFor("admin", ownerName), "name": ownerName, "email": "admin@example.net",
			"is_super": true, "role": "admin", "email_alert_enabled": true,
			"time_created": now.Add(-400 * 24 * time.Hour).Unix(), "last_login": now.Add(-35 * time.Minute).Unix(),
		},
		{
			"_id": objectIDFor("admin", viewerName), "name": viewerName, "email": "viewer@example.net",
			"is_super": false, "role": "readonly", "email_alert_enabled": false,
			"time_created": now.Add(-120 * 24 * time.Hour).Unix(), "last_login": now.Add(-3 * 24 * time.Hour).Unix(),
		},
	}
}

// newSite returns an empty site.
func newSite(ref, name string) *site {
	return &site{id: uuidFor("site", ref), ref: ref, name: name, collections: map[string][]object{}}
}

// uuid is the identifier an integration object with the given name gets.
func (site *site) uuid(path, name string) string {
	return uuidFor(site.ref, path, name)
}

// oid is the identifier an internal object with the given name gets.
func (site *site) oid(path, name string) string {
	return objectIDFor(site.ref, path, name)
}

// seed stores objects in a collection and assigns their identifiers, derived
// from the field the collection names its objects by.
func (site *site) seed(family resource.Family, path, nameField string, objects ...object) {
	key := collectionKey(family, path)

	for _, entry := range objects {
		name := text(entry[nameField])

		// Objects that share a name get distinct identifiers by position.
		discriminator := ""
		if taken := indexOf(site.collections[key], nameField, name); taken >= 0 {
			discriminator = fmt.Sprint(len(site.collections[key]))
		}

		switch family {
		case resource.FamilyIntegration:
			entry["id"] = uuidFor(site.ref, path, name, discriminator)
			if discriminator == "" {
				entry["id"] = site.uuid(path, name)
			}

			if _, present := entry["metadata"]; !present && path != pathVouchers {
				entry["metadata"] = object{"origin": originUser, "configurable": true}
			}
		default:
			entry["_id"] = site.oid(path, name)
			entry["site_id"] = objectIDFor("site", site.ref)
		}

		site.collections[key] = append(site.collections[key], entry)
	}
}

// systemDefined marks an integration object as created by the controller.
func systemDefined(entry object) object {
	entry["metadata"] = object{"origin": originSystem, "configurable": true}

	return entry
}

// managed marks an integration object as created by the controller and not
// changeable through the API.
func managed(entry object) object {
	entry["metadata"] = object{"origin": originSystem, "configurable": false}

	return entry
}

// newDevice returns an online device with derived identifiers.
func newDevice(kind, name, model, modelCode, mac, ip, version string) *device {
	return &device{
		id: uuidFor("device", mac), legacyID: objectIDFor("device", mac),
		name: name, model: model, modelCode: modelCode, kind: kind,
		mac: mac, ip: ip, version: version, state: stateOnline,
	}
}

// uplinkTo records the device's wired uplink.
func (device *device) uplinkTo(upstream *device, portIdx, speed int) *device {
	device.uplinkMAC, device.uplinkPort, device.speed = upstream.mac, portIdx, speed

	return device
}

func newPort(idx int, name, media string, maxSpeed, speed int) *port {
	if name == "" {
		name = fmt.Sprintf("Port %d", idx)
	}

	return &port{
		idx: idx, name: name, media: media, maxSpeed: maxSpeed, speed: speed, up: speed > 0,
		poeMode: "auto", profile: factoryProfile, network: factoryNetwork,
	}
}

// ge is a gigabit RJ45 port.
func ge(idx int, name string, speed int) *port {
	return newPort(idx, name, mediaGE, 1000, speed)
}

// mgig is a 2.5 gigabit RJ45 port.
func mgig(idx int, name string, speed int) *port {
	return newPort(idx, name, media2G5, 2500, speed)
}

// tengig is a 10 gigabit RJ45 port.
func tengig(idx int, name string, speed int) *port {
	return newPort(idx, name, media10G, 10000, speed)
}

// sfpPlus is an SFP+ cage.
func sfpPlus(idx int, name string, speed int) *port {
	return newPort(idx, name, mediaSFPP, 10000, speed)
}

// withPoE marks the port as PoE capable, currently supplying watts.
func (port *port) withPoE(watts float64) *port {
	port.poe, port.poeWatts = true, watts

	return port
}

// on sets the port's native network.
func (port *port) on(network string) *port {
	port.network = network

	return port
}

// withProfile assigns a port profile.
func (port *port) withProfile(profile string) *port {
	port.profile = profile

	return port
}

// asUplink marks the port as the device's uplink.
func (port *port) asUplink() *port {
	port.uplink = true

	return port
}

// off disables the port administratively.
func (port *port) off() *port {
	port.disabled = true

	return port
}

// wiredClient returns an online client on a switch port. Totals are in
// megabytes, rates in kilobits per second.
func wiredClient(hostname, alias, ip, oui, network string, uplink *device, portIdx int) *client {
	mac := macFor(hostname)

	return &client{
		id: uuidFor("client", mac), legacyID: objectIDFor("client", mac),
		mac: mac, hostname: hostname, alias: alias, ip: ip, oui: oui, network: network,
		wired: true, online: true, swMAC: uplink.mac, swPort: portIdx, satisfaction: 100,
	}
}

// wifiClient returns an online client on an access point's radio.
func wifiClient(hostname, alias, ip, oui, network string, uplink *device, essid, radioCode string, signal, satisfaction int) *client {
	mac := macFor(hostname)

	return &client{
		id: uuidFor("client", mac), legacyID: objectIDFor("client", mac),
		mac: mac, hostname: hostname, alias: alias, ip: ip, oui: oui, network: network,
		online: true, apMAC: uplink.mac, essid: essid, radio: radioCode, signal: signal, satisfaction: satisfaction,
	}
}

// traffic sets the client's totals in megabytes, current rates in kilobits
// per second and the hours it has been connected.
func (client *client) traffic(txMB, rxMB, txKbps, rxKbps, hours float64) *client {
	client.txBytes, client.rxBytes = int64(txMB*megabyte), int64(rxMB*megabyte)
	client.txRate, client.rxRate = int64(txKbps*1000/8), int64(rxKbps*1000/8)
	client.uptime = int64(hours * hour)

	return client
}

// fixed marks the client's address as a fixed IP reservation.
func (client *client) fixed() *client {
	client.fixedIP = true

	return client
}

// asGuest marks the client as a guest.
func (client *client) asGuest() *client {
	client.guest = true

	return client
}

// finalize derives everything that follows from the hand-written data: port
// overrides, traffic counters of ports and devices, and known-client records.
func (site *site) finalize() {
	for _, device := range site.devices {
		site.deriveOverrides(device)
	}

	for range propagationRuns {
		for _, device := range site.devices {
			site.propagateTraffic(device)
		}
	}

	// The fixture is written in a consistent state; this only matters for
	// what hangs on ports the fixture itself disables.
	site.reconcile()

	for _, client := range site.clients {
		if client.active() && !client.vpn {
			site.baseClients++
		}

		if !client.vpn && (client.alias != "" || client.fixedIP || client.blocked) {
			site.rememberClient(client)
		}
	}
}

// deriveOverrides turns the hand-written port configuration into the port
// overrides a controller would hold, and resets the ports to factory state.
func (site *site) deriveOverrides(device *device) {
	for _, port := range device.ports {
		override := object{"port_idx": port.idx}
		factoryName := fmt.Sprintf("Port %d", port.idx)

		if port.name != factoryName {
			override["name"] = port.name
		}

		if port.profile != factoryProfile {
			override["portconf_id"] = site.oid(pathPortProfiles, port.profile)
		}

		if port.network != factoryNetwork {
			override["native_networkconf_id"] = site.oid(pathNetworkConf, port.network)
		}

		if port.disabled {
			override["forward"] = "disabled"
		}

		port.name, port.profile, port.network, port.disabled = factoryName, factoryProfile, factoryNetwork, false

		if len(override) > 1 {
			device.overrides = append(device.overrides, override)
		}
	}
}

// propagateTraffic sums the traffic of everything attached to a device.
func (site *site) propagateTraffic(device *device) {
	total := site.clientTraffic(device)
	total.add(site.downstreamTraffic(device))

	device.txBytes, device.rxBytes, device.txRate, device.rxRate = total.txBytes, total.rxBytes, total.txRate, total.rxRate

	for _, port := range device.ports {
		if port.uplink {
			port.set(counters{txBytes: total.rxBytes, rxBytes: total.txBytes, txRate: total.rxRate, rxRate: total.txRate})
		}
	}
}

// clientTraffic sums the traffic of a device's clients and books it on the
// ports the wired ones are plugged into.
func (site *site) clientTraffic(device *device) counters {
	var total counters

	for _, client := range site.clients {
		if !client.active() || client.uplinkMAC() != device.mac {
			continue
		}

		usage := counters{txBytes: client.txBytes, rxBytes: client.rxBytes, txRate: client.txRate, rxRate: client.rxRate}
		total.add(usage)

		if target := device.port(client.swPort); client.wired && target != nil {
			target.set(usage)
		}
	}

	return total
}

// downstreamTraffic sums the traffic of the devices uplinked to a device and
// books it on the ports they are plugged into.
func (site *site) downstreamTraffic(device *device) counters {
	var total counters

	for _, downstream := range site.devices {
		if downstream.uplinkMAC != device.mac || !downstream.online() {
			continue
		}

		usage := counters{txBytes: downstream.txBytes, rxBytes: downstream.rxBytes, txRate: downstream.txRate, rxRate: downstream.rxRate}
		total.add(usage)

		if target := device.port(downstream.uplinkPort); target != nil && !downstream.wireless {
			target.set(usage)
		}
	}

	return total
}

// counters is a set of traffic totals and rates.
type counters struct {
	txBytes, rxBytes, txRate, rxRate int64
}

func (total *counters) add(usage counters) {
	total.txBytes += usage.txBytes
	total.rxBytes += usage.rxBytes
	total.txRate += usage.txRate
	total.rxRate += usage.rxRate
}

func (port *port) set(usage counters) {
	port.txBytes, port.rxBytes, port.txRate, port.rxRate = usage.txBytes, usage.rxBytes, usage.txRate, usage.rxRate
}

// rememberClient stores the client's record (alias, fixed IP, block) in the
// known-clients collection.
func (site *site) rememberClient(client *client) {
	record := site.knownClient(client)

	if client.fixedIP {
		record["use_fixedip"] = true
		record["fixed_ip"] = client.ip
	}

	if client.note != "" {
		record["note"] = client.note
		record["noted"] = true
	}
}

// logEvents adds hand-written events, each given with its age.
func (site *site) logEvents(now time.Time, entries []agedEvent) {
	for index, entry := range entries {
		logged := entry.event
		logged.id = objectIDFor("event", site.ref, "seed", fmt.Sprint(index))
		logged.time = now.UTC().Add(-entry.age).Truncate(time.Second)
		site.events = append(site.events, logged)
	}
}

// agedEvent is an event that happened some time before now.
type agedEvent struct {
	age   time.Duration
	event event
}

// ago builds an agedEvent.
func ago(age time.Duration, category, severity, key, message string) agedEvent {
	return agedEvent{age: age, event: event{category: category, severity: severity, key: key, message: message}}
}

func (entry agedEvent) device(name string) agedEvent {
	entry.event.device = name

	return entry
}

func (entry agedEvent) client(name string) agedEvent {
	entry.event.client = name

	return entry
}

func (entry agedEvent) by(admin string) agedEvent {
	entry.event.admin = admin

	return entry
}
