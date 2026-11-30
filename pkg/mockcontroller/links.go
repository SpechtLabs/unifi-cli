package mockcontroller

import "fmt"

// A real network reacts to what is done to its ports: a camera whose PoE is
// turned off goes dark, and everything behind a disabled port loses its
// link. The mock derives that from the port configuration, so that the
// state it reports after a change is the state a controller would report.
//
// The derived state lives in the severed flags of devices and clients.
// reconcile recomputes them from scratch after every change of the port
// configuration, which keeps the result independent of the order of changes.

// severs reports whether a port, as configured, cuts off what is attached to
// it: it is disabled, or its PoE is off although the attached device is
// powered by it.
func (site *site) severs(device *device, base *port) bool {
	configured := site.effective(device, base)

	return !configured.enabled || (configured.poeMode == poeModeOff && base.poeWatts > 0)
}

// poeModeOff is the PoE mode of a port that supplies no power.
const poeModeOff = "off"

// deviceSevered reports whether a device has lost its way to the gateway:
// its upstream device is gone, or the upstream port it hangs on cuts it off.
func (site *site) deviceSevered(device *device) bool {
	if device.uplinkMAC == "" {
		return false
	}

	upstream := site.deviceByMAC(device.uplinkMAC)
	if upstream == nil {
		return false
	}

	if !upstream.online() {
		return true
	}

	port := upstream.port(device.uplinkPort)

	return port != nil && site.severs(upstream, port)
}

// clientSevered reports whether a client has lost the device it connects
// through, or, for a wired client, the port it is plugged into.
func (site *site) clientSevered(client *client) bool {
	if client.vpn || client.uplinkMAC() == "" {
		return false
	}

	uplink := site.deviceByMAC(client.uplinkMAC())
	if uplink == nil {
		return false
	}

	if !uplink.online() {
		return true
	}

	if !client.wired {
		return false
	}

	port := uplink.port(client.swPort)

	return port != nil && site.severs(uplink, port)
}

// reconcile recomputes which devices and clients are cut off and returns the
// ones whose state changed, devices in fixture order before clients.
func (site *site) reconcile() (changedDevices []*device, changedClients []*client) {
	before := make(map[*device]bool, len(site.devices))
	for _, device := range site.devices {
		before[device] = device.severed
		device.severed = false
	}

	// A device is cut off when its upstream is, so the state travels down
	// the tree one level per pass.
	for range site.devices {
		settled := true

		for _, device := range site.devices {
			if severed := site.deviceSevered(device); severed != device.severed {
				device.severed, settled = severed, false
			}
		}

		if settled {
			break
		}
	}

	for _, device := range site.devices {
		if device.severed != before[device] {
			changedDevices = append(changedDevices, device)
		}
	}

	for _, client := range site.clients {
		if severed := site.clientSevered(client); severed != client.severed {
			client.severed = severed
			changedClients = append(changedClients, client)
		}
	}

	return changedDevices, changedClients
}

// applyLinkChanges reconciles the site after a change of the port
// configuration and logs what went offline and what came back.
func (application *application) applyLinkChanges(site *site) {
	devices, clients := site.reconcile()

	for _, device := range devices {
		if device.state != stateOnline {
			continue
		}

		if device.severed {
			application.addEvent(site, event{
				category: categoryDevice, severity: severityCritical, key: lostContactKey(device),
				message: fmt.Sprintf("%s was disconnected.", device.name), device: device.name,
			})

			continue
		}

		application.reconnectDevice(site, device, fmt.Sprintf("%s reconnected.", device.name))
	}

	for _, client := range clients {
		// Wireless clients roam or drop without a word; a wired client
		// that loses its port is worth a line.
		if !client.online || !client.wired {
			continue
		}

		name := client.displayName()

		if client.severed {
			application.addEvent(site, event{
				category: categoryClient, severity: severityInfo, key: "EVT_LU_Disconnected",
				message: fmt.Sprintf("%s disconnected from port %d of %s.", name, client.swPort, site.deviceName(client.swMAC)), client: name,
			})

			continue
		}

		application.reconnectClient(site, client)
	}
}

// reconnectDevice restarts a device's uptime and logs that it is back.
func (application *application) reconnectDevice(site *site, device *device, message string) {
	device.uptime = 0

	application.addEvent(site, event{
		category: categoryDevice, severity: severityInfo, key: connectedKey(device), message: message, device: device.name,
	})
}

// reconnectClient restarts a wired client's session and logs that it is back.
func (application *application) reconnectClient(site *site, client *client) {
	client.uptime = 0
	name := client.displayName()

	application.addEvent(site, event{
		category: categoryClient, severity: severityInfo, key: "EVT_LU_Connected",
		message: fmt.Sprintf("%s connected to port %d of %s.", name, client.swPort, site.deviceName(client.swMAC)), client: name,
	})
}

// powerCycled logs the return of what a port powers after a power cycle.
// The mock has no time to pass, so the powered device is back at once: its
// state never shows the outage, only its uptime and the log do.
func (application *application) powerCycled(site *site, device *device, target effectivePort) {
	if !target.enabled || target.poeMode == poeModeOff || !device.online() {
		return
	}

	for _, downstream := range site.devices {
		if downstream.uplinkMAC == device.mac && downstream.uplinkPort == target.idx && downstream.online() {
			application.reconnectDevice(site, downstream, fmt.Sprintf("%s reconnected after a power cycle.", downstream.name))
		}
	}

	for _, client := range site.clients {
		if client.wired && client.swMAC == device.mac && client.swPort == target.idx && client.active() {
			application.reconnectClient(site, client)
		}
	}
}

// deviceName returns the name of the device with a MAC address.
func (site *site) deviceName(mac string) string {
	if device := site.deviceByMAC(mac); device != nil {
		return device.name
	}

	return mac
}

// lostContactKey is the event key of a device that went offline.
func lostContactKey(device *device) string {
	switch device.kind {
	case "uap":
		return "EVT_AP_Lost_Contact"
	case "usw":
		return "EVT_SW_Lost_Contact"
	default:
		return "EVT_GW_Lost_Contact"
	}
}

// connectedKey is the event key of a device that came back.
func connectedKey(device *device) string {
	switch device.kind {
	case "uap":
		return "EVT_AP_Connected"
	case "usw":
		return "EVT_SW_Connected"
	default:
		return "EVT_GW_Connected"
	}
}
