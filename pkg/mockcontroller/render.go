package mockcontroller

import (
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// Paths of the internal collections ports refer to.
const (
	pathPortProfiles = "rest/portconf"
	pathNetworkConf  = "rest/networkconf"
	pathUsers        = "rest/user"
	pathSettings     = "rest/setting"
)

// Legacy device state numbers.
const (
	legacyOffline = 0
	legacyOnline  = 1
	legacyPending = 2
)

// effectivePort is a port with its override applied.
type effectivePort struct {
	port

	portconfID string
	networkID  string
	forward    string
	enabled    bool
}

// effective applies the device's override for a port to its factory state.
func (site *site) effective(device *device, base *port) effectivePort {
	result := effectivePort{port: *base, enabled: !base.disabled, forward: "all"}
	result.portconfID = site.findNamed(resource.FamilyLegacy, pathPortProfiles, "_id", base.profile)
	result.networkID = site.findNamed(resource.FamilyLegacy, pathNetworkConf, "_id", base.network)

	override := device.override(base.idx)
	if override == nil {
		return site.settle(device, result)
	}

	if name := text(override["name"]); name != "" {
		result.name = name
	}

	if mode := text(override["poe_mode"]); mode != "" && result.poe {
		result.poeMode = mode
	}

	if id := text(override["portconf_id"]); id != "" {
		result.portconfID = id
	}

	if id := text(override["native_networkconf_id"]); id != "" {
		result.networkID = id
	}

	if forward := text(override["forward"]); forward != "" {
		result.forward = forward
		result.enabled = forward != "disabled"
	}

	return site.settle(device, result)
}

// settle derives link and power state from the effective configuration.
func (site *site) settle(device *device, result effectivePort) effectivePort {
	if site.nameOf(resource.FamilyLegacy, pathPortProfiles, "_id", result.portconfID) == "Disabled" {
		result.enabled = false
	}

	if !result.enabled || !device.online() {
		result.up = false
		result.speed = 0
		result.txRate = 0
		result.rxRate = 0
	}

	// A port whose PoE is off has no link when what hangs on it is powered
	// by it: the camera or access point at the other end is dark.
	if result.poeMode == poeModeOff && result.poeWatts > 0 {
		result.up = false
		result.speed = 0
		result.txRate = 0
		result.rxRate = 0
	}

	if result.poeMode == poeModeOff || !result.up {
		result.poeWatts = 0
	}

	return result
}

// integrationDevice renders a device as an item of the official device list.
func integrationDevice(device *device) object {
	interfaces := []any{}
	if len(device.ports) > 0 {
		interfaces = append(interfaces, "ports")
	}

	if len(device.radios) > 0 {
		interfaces = append(interfaces, "radios")
	}

	features := make([]any, 0, len(device.features))
	for _, feature := range device.features {
		features = append(features, feature)
	}

	name := device.name
	if name == "" {
		name = device.model
	}

	return object{
		"id":                device.id,
		"name":              name,
		"model":             device.model,
		"supported":         true,
		"macAddress":        strings.ToUpper(device.mac),
		"ipAddress":         device.ip,
		"state":             device.reported(),
		"features":          features,
		"interfaces":        interfaces,
		"firmwareVersion":   device.version,
		"firmwareUpdatable": device.upgradeTo != "",
	}
}

// integrationDeviceDetails renders the official device details.
func (application *application) integrationDeviceDetails(site *site, device *device) object {
	details := integrationDevice(device)
	details["adoptedAt"] = application.clock().Add(-240 * 24 * time.Hour).UTC().Format(time.RFC3339)
	details["provisionedAt"] = application.clock().Add(-time.Duration(device.uptimeAt(application.clock())) * time.Second).UTC().Format(time.RFC3339)
	details["configurationId"] = hashID("configuration", device.mac)[:16]

	if upstream := site.deviceByMAC(device.uplinkMAC); upstream != nil && device.uplinkMAC != "" {
		details["uplink"] = object{"deviceId": upstream.id}
	}

	ports := make([]any, 0, len(device.ports))
	for _, base := range device.ports {
		ports = append(ports, integrationPort(site.effective(device, base)))
	}

	radios := make([]any, 0, len(device.radios))
	for _, radio := range device.radios {
		radios = append(radios, object{
			"wlanStandard":    wlanStandard(device, radio),
			"frequencyGHz":    frequency(radio.code),
			"channelWidthMHz": radio.width,
			"channel":         radio.channel,
		})
	}

	details["interfaces"] = object{"ports": ports, "radios": radios}

	return details
}

func integrationPort(effective effectivePort) object {
	rendered := object{
		"idx":          effective.idx,
		"state":        upDown(effective.up),
		"connector":    connector(effective.media),
		"maxSpeedMbps": effective.maxSpeed,
	}

	if effective.up {
		rendered["speedMbps"] = effective.speed
	}

	if effective.poe {
		rendered["poe"] = object{
			"standard": "802.3bt",
			"type":     3,
			"enabled":  effective.poeMode != poeModeOff,
			"state":    upDown(effective.poeWatts > 0),
		}
	}

	return rendered
}

// integrationStatistics renders the official latest statistics of a device.
func (application *application) integrationStatistics(device *device) object {
	now := application.clock().UTC()

	radios := make([]any, 0, len(device.radios))
	for _, radio := range device.radios {
		radios = append(radios, object{
			"frequencyGHz": frequency(radio.code),
			"txRetriesPct": float64(radio.interference) / 2,
		})
	}

	return object{
		"uptimeSec":            device.uptimeAt(application.clock()),
		"lastHeartbeatAt":      now.Add(-7 * time.Second).Format(time.RFC3339),
		"nextHeartbeatAt":      now.Add(3 * time.Second).Format(time.RFC3339),
		"loadAverage1Min":      device.cpu / 25,
		"loadAverage5Min":      device.cpu / 28,
		"loadAverage15Min":     device.cpu / 30,
		"cpuUtilizationPct":    device.cpu,
		"memoryUtilizationPct": device.mem,
		"uplink":               object{"txRateBps": device.rxRate * 8, "rxRateBps": device.txRate * 8},
		"interfaces":           object{"radios": radios},
	}
}

// integrationClient renders a client as an item of the official client list.
func (application *application) integrationClient(site *site, client *client) object {
	rendered := object{
		"id":          client.id,
		"name":        client.displayName(),
		"connectedAt": application.clock().Add(-time.Duration(client.uptime) * time.Second).UTC().Format(time.RFC3339),
		"ipAddress":   client.ip,
		"type":        clientType(client),
		"access":      object{"type": accessType(client)},
	}

	if client.mac != "" {
		rendered["macAddress"] = client.mac
	}

	if upstream := site.deviceByMAC(client.uplinkMAC()); upstream != nil && client.uplinkMAC() != "" {
		rendered["uplinkDeviceId"] = upstream.id
	}

	return rendered
}

func (client *client) uplinkMAC() string {
	if client.wired {
		return client.swMAC
	}

	return client.apMAC
}

// legacyDevice renders a device as the internal stat/device object.
func (application *application) legacyDevice(site *site, device *device) object {
	rendered := object{
		"_id":          device.legacyID,
		"mac":          device.mac,
		"name":         device.name,
		"model":        device.modelCode,
		"type":         device.kind,
		"ip":           device.ip,
		"version":      device.version,
		"adopted":      device.state != statePending,
		"site_id":      objectIDFor("site", site.ref),
		"state":        legacyState(device.reported()),
		"upgradable":   device.upgradeTo != "",
		"uptime":       device.uptimeAt(application.clock()),
		"num_sta":      site.stationCount(device, ""),
		"tx_bytes":     device.txBytes,
		"rx_bytes":     device.rxBytes,
		"tx_bytes-r":   device.txRate,
		"rx_bytes-r":   device.rxRate,
		"locating":     device.locating,
		"system-stats": object{"cpu": decimal(device.cpu), "mem": decimal(device.mem), "uptime": strconv.FormatInt(device.uptimeAt(application.clock()), 10)},
	}

	if device.upgradeTo != "" {
		rendered["upgrade_to_firmware"] = device.upgradeTo
	}

	if device.state == statePending {
		rendered["default"] = true
		delete(rendered, "name")
	}

	application.addLegacyUplink(site, device, rendered)
	application.addLegacyPorts(site, device, rendered)
	addLegacyRadios(site, device, rendered)
	application.addLegacyWANs(site, device, rendered)
	addLegacySettings(device, rendered)

	return rendered
}

// addLegacySettings adds the device's configuration: the defaults of an
// adopted device, overridden by what was written to it.
func addLegacySettings(device *device, rendered object) {
	if device.state == statePending {
		return
	}

	rendered["config_network"] = object{"type": "dhcp", "bonding_enabled": false}
	rendered["led_override"] = "default"

	maps.Copy(rendered, cloneObject(device.settings))
}

func (application *application) addLegacyUplink(site *site, device *device, rendered object) {
	upstream := site.deviceByMAC(device.uplinkMAC)
	if upstream == nil || device.uplinkMAC == "" {
		return
	}

	uplinkType := "wire"
	if device.wireless {
		uplinkType = "wireless"
	}

	rendered["uplink"] = object{
		"uplink_mac":         upstream.mac,
		"uplink_device_name": upstream.name,
		"uplink_remote_port": device.uplinkPort,
		"type":               uplinkType,
		"speed":              device.speed,
		"up":                 device.online(),
	}
}

func (application *application) addLegacyPorts(site *site, device *device, rendered object) {
	if len(device.ports) == 0 {
		return
	}

	table := make([]any, 0, len(device.ports))
	for _, base := range device.ports {
		table = append(table, legacyPort(site.effective(device, base)))
	}

	overrides := make([]any, 0, len(device.overrides))
	for _, override := range device.overrides {
		overrides = append(overrides, cloneObject(override))
	}

	rendered["port_table"] = table
	rendered["port_overrides"] = overrides
}

func legacyPort(effective effectivePort) object {
	rendered := object{
		"port_idx":    effective.idx,
		"name":        effective.name,
		"up":          effective.up,
		"enable":      effective.enabled,
		"enabled":     effective.enabled,
		"forward":     effective.forward,
		"media":       effective.media,
		"speed":       effective.speed,
		"speed_caps":  gigabitSpeedCaps,
		"poe_caps":    poeCaps(effective.poe),
		"full_duplex": effective.up,
		"port_poe":    effective.poe,
		"is_uplink":   effective.uplink,
		"tx_bytes":    effective.txBytes,
		"rx_bytes":    effective.rxBytes,
		"tx_bytes-r":  effective.txRate,
		"rx_bytes-r":  effective.rxRate,
	}

	if effective.up {
		rendered["satisfaction"] = 100
	}

	if effective.poe {
		rendered["poe_mode"] = effective.poeMode
		rendered["poe_enable"] = effective.poeWatts > 0
		rendered["poe_good"] = effective.poeWatts > 0
		rendered["poe_power"] = fmt.Sprintf("%.2f", effective.poeWatts)
	}

	if effective.portconfID != "" {
		rendered["portconf_id"] = effective.portconfID
	}

	if effective.networkID != "" {
		rendered["native_networkconf_id"] = effective.networkID
	}

	return rendered
}

func addLegacyRadios(site *site, device *device, rendered object) {
	if len(device.radios) == 0 {
		return
	}

	table := make([]any, 0, len(device.radios))
	stats := make([]any, 0, len(device.radios))

	for _, radio := range device.radios {
		table = append(table, object{
			"radio":   radio.code,
			"name":    "wifi" + radio.code,
			"ht":      radio.width,
			"channel": radio.channel,
		})

		entry := object{
			"radio":        radio.code,
			"name":         "wifi" + radio.code,
			"channel":      radio.channel,
			"cu_total":     radio.utilization,
			"cu_interf":    radio.interference,
			"num_sta":      site.stationCount(device, radio.code),
			"satisfaction": radio.satisfaction,
			"tx_power":     radio.txPower,
		}
		if !device.online() {
			entry["cu_total"] = 0
			entry["cu_interf"] = 0
			entry["satisfaction"] = 0
		}

		stats = append(stats, entry)
	}

	rendered["radio_table"] = table
	rendered["radio_table_stats"] = stats
}

// addLegacyWANs adds the gateway's internet connections: one port-like
// object per WAN, and the active one again as the uplink with the result of
// the last speed test.
func (application *application) addLegacyWANs(site *site, device *device, rendered object) {
	if device.kind != "udm" && device.kind != "ugw" {
		return
	}

	for index, connection := range site.wans {
		rendered["wan"+strconv.Itoa(index+1)] = object{
			"name":       connection.ifname,
			"ifname":     connection.ifname,
			"ip":         connection.ip,
			"up":         connection.up,
			"enable":     true,
			"type":       "wire",
			"speed":      connection.linkSpeed(),
			"is_uplink":  connection.active,
			"tx_bytes-r": activeRate(connection, device.rxRate),
			"rx_bytes-r": activeRate(connection, device.txRate),
		}

		if !connection.active {
			continue
		}

		rendered["uplink"] = object{
			"name":              connection.ifname,
			"comment":           connection.name,
			"uplink_mac":        providerModemMAC,
			"uplink_source":     "lldp_uplink",
			"ip":                connection.ip,
			"type":              "wire",
			"up":                true,
			"speed":             connection.linkSpeed(),
			"uptime":            device.uptimeAt(application.clock()),
			"latency":           connection.latencyMs,
			"xput_down":         connection.downMbps,
			"xput_up":           connection.upMbps,
			"speedtest_status":  "Success",
			"speedtest_ping":    connection.latencyMs,
			"speedtest_lastrun": application.lastSpeedTest().Unix(),
			"tx_bytes-r":        device.rxRate,
			"rx_bytes-r":        device.txRate,
		}
	}
}

// providerModemMAC is what a gateway reports as its uplink: the provider's
// modem, which is not a UniFi device.
const providerModemMAC = "02:5e:c0:ff:ee:01"

// lastSpeedTest is when the gateway last measured its internet speed.
func (application *application) lastSpeedTest() time.Time {
	return application.clock().Add(-7 * time.Hour).Truncate(time.Hour)
}

func (wan *wan) linkSpeed() int {
	if wan.active {
		return 10000
	}

	return 1000
}

func activeRate(connection *wan, rate int64) int64 {
	if !connection.active {
		return 0
	}

	return rate
}

// gigabitSpeedCaps is the speed capability bit mask a real gigabit port
// reports. The mock reports it for every port; clients must derive a port's
// maximum speed from its media instead.
const gigabitSpeedCaps = 1048623

// poeCaps is the bit mask of PoE standards a port supplies.
func poeCaps(capable bool) int {
	if capable {
		return 7
	}

	return 0
}

// legacyClient renders a client as the internal stat/sta object.
func (application *application) legacyClient(site *site, client *client) object {
	now := application.clock().Unix()
	rendered := object{
		"_id":          client.legacyID,
		"mac":          client.mac,
		"hostname":     client.hostname,
		"ip":           client.ip,
		"oui":          client.oui,
		"network":      client.network,
		"vlan":         site.vlanOf(client.network),
		"is_wired":     client.wired,
		"is_guest":     client.guest,
		"blocked":      client.blocked,
		"satisfaction": client.satisfaction,
		"tx_bytes":     client.txBytes,
		"rx_bytes":     client.rxBytes,
		"tx_bytes-r":   client.txRate,
		"rx_bytes-r":   client.rxRate,
		"uptime":       client.uptime,
		"assoc_time":   now - client.uptime,
		"first_seen":   now - client.uptime - 90*86400,
		"last_seen":    now - 12,
		"site_id":      objectIDFor("site", site.ref),
	}

	if client.alias != "" {
		rendered["name"] = client.alias
	}

	if client.fixedIP {
		rendered["use_fixedip"] = true
		rendered["fixed_ip"] = client.ip
	}

	if client.wired {
		rendered["sw_mac"] = client.swMAC
		rendered["sw_port"] = client.swPort

		return rendered
	}

	rendered["essid"] = client.essid
	rendered["radio"] = client.radio
	rendered["channel"] = site.channelOf(client.apMAC, client.radio)
	rendered["signal"] = client.signal
	rendered["rssi"] = client.signal + 95
	rendered["noise"] = -95
	rendered["ap_mac"] = client.apMAC

	return rendered
}

// stationCount counts the online clients attached to a device, optionally
// only those on one radio.
func (site *site) stationCount(device *device, radioCode string) int {
	if !device.online() {
		return 0
	}

	count := 0

	for _, client := range site.clients {
		if !client.active() || client.uplinkMAC() != device.mac {
			continue
		}

		if radioCode == "" || client.radio == radioCode {
			count++
		}
	}

	return count
}

// vlanOf returns the VLAN ID of the named network, zero when untagged.
func (site *site) vlanOf(network string) int {
	for _, candidate := range site.collection(resource.FamilyLegacy, pathNetworkConf) {
		if text(candidate["name"]) == network {
			return integer(candidate["vlan"])
		}
	}

	return 0
}

// channelOf returns the channel of an access point's radio.
func (site *site) channelOf(apMAC, radioCode string) int {
	accessPoint := site.deviceByMAC(apMAC)
	if accessPoint == nil {
		return 0
	}

	for _, radio := range accessPoint.radios {
		if radio.code == radioCode {
			return radio.channel
		}
	}

	return 0
}

func legacyState(state string) int {
	switch state {
	case stateOnline:
		return legacyOnline
	case statePending:
		return legacyPending
	default:
		return legacyOffline
	}
}

func clientType(client *client) string {
	switch {
	case client.vpn:
		return "VPN"
	case client.wired:
		return "WIRED"
	default:
		return "WIRELESS"
	}
}

func accessType(client *client) string {
	if client.guest {
		return "GUEST"
	}

	return "DEFAULT"
}

func upDown(up bool) string {
	if up {
		return "UP"
	}

	return "DOWN"
}

func connector(media string) string {
	if media == mediaSFPP {
		return "SFPPLUS"
	}

	return "RJ45"
}

func frequency(radioCode string) float64 {
	switch radioCode {
	case radio24:
		return 2.4
	case radio6:
		return 6
	default:
		return 5
	}
}

func wlanStandard(device *device, radio *radio) string {
	switch {
	case strings.HasPrefix(device.model, "U7"):
		return "802.11be"
	case radio.code == radio24 || strings.HasPrefix(device.model, "U6"):
		return "802.11ax"
	default:
		return "802.11ac"
	}
}

func decimal(value float64) string {
	return strconv.FormatFloat(value, 'f', 1, 64)
}
