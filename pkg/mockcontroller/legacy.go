package mockcontroller

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// Error codes of the internal API.
const (
	errUnknownDevice  = "api.err.UnknownDevice"
	errUnknownUser    = "api.err.UnknownUser"
	errInvalidPayload = "api.err.InvalidPayload"
	errInvalidObject  = "api.err.InvalidObject"
	errNotFound       = "api.err.ObjectNotFound"
	errNoSite         = "api.err.NoSiteContext"
	errDuplicateName  = "api.err.NameDuplicated"
	errInvalidPort    = "api.err.InvalidPortIdx"
	errNoPoE          = "api.err.PortPoeNotSupported"
	errCannotDelete   = "api.err.CannotDeleteObject"
)

// routeLegacy serves /api/s/{site}/...
func (application *application) routeLegacy(current *call, ref string, segments []string) {
	site := application.state.siteByRef(ref)
	if site == nil {
		application.fail(current, http.StatusUnauthorized, errNoSite)

		return
	}

	switch segments[0] {
	case "stat":
		application.routeLegacyStat(current, site, segments[1:])
	case "cmd":
		application.routeLegacyCommand(current, site, segments[1:])
	case "rest":
		application.routeLegacyRest(current, site, segments)
	default:
		application.fail(current, http.StatusNotFound, errNotFound)
	}
}

func (application *application) routeLegacyStat(current *call, site *site, segments []string) {
	if len(segments) == 0 {
		application.fail(current, http.StatusNotFound, errNotFound)

		return
	}

	switch segments[0] {
	case "device":
		application.handleStatDevice(current, site, segments[1:])
	case "sta":
		application.handleStatSta(current, site)
	case "health":
		writeLegacy(current.writer, application.health(site))
	case "report":
		application.handleReport(current, site, segments[1:])
	case "event":
		application.handleLegacyEvents(current, site, false)
	case "alarm":
		application.handleLegacyEvents(current, site, true)
	case "sitedpi":
		// Current controllers answer with an empty list; application
		// traffic lives in the v2 aggregated dashboard.
		writeLegacy(current.writer, nil)
	default:
		application.fail(current, http.StatusNotFound, errNotFound)
	}
}

func (application *application) handleStatDevice(current *call, site *site, segments []string) {
	data := []any{}

	for _, device := range site.devices {
		if len(segments) == 1 && !strings.EqualFold(segments[0], device.mac) {
			continue
		}

		data = append(data, application.legacyDevice(site, device))
	}

	writeLegacy(current.writer, data)
}

func (application *application) handleStatSta(current *call, site *site) {
	data := []any{}

	for _, client := range site.clients {
		if client.active() && !client.vpn {
			data = append(data, application.legacyClient(site, client))
		}
	}

	writeLegacy(current.writer, data)
}

func (application *application) routeLegacyCommand(current *call, site *site, segments []string) {
	if len(segments) != 1 || current.request.Method != http.MethodPost {
		application.fail(current, http.StatusNotFound, errNotFound)

		return
	}

	if !application.requireWrite(current) {
		return
	}

	body, ok := application.body(current)
	if !ok {
		return
	}

	switch segments[0] {
	case "devmgr":
		application.handleDeviceCommand(current, site, body)
	case "sitemgr":
		application.handleSiteCommand(current, site, body)
	case "stamgr":
		application.handleClientCommand(current, site, body)
	default:
		application.fail(current, http.StatusNotFound, errNotFound)
	}
}

func (application *application) handleDeviceCommand(current *call, site *site, body object) {
	device := site.deviceByMAC(text(body["mac"]))
	if device == nil {
		application.fail(current, http.StatusBadRequest, errUnknownDevice)

		return
	}

	command := text(body["cmd"])

	switch command {
	case "restart":
		application.restartDevice(current, site, device)
	case "adopt":
		application.adoptDevice(current, site, device)
	case "upgrade":
		application.upgradeDevice(current, site, device)
	case "set-locate", "unset-locate":
		device.locating = command == "set-locate"
		application.record(current, site, command, device.mac, 0)
	case "power-cycle":
		target := device.port(integer(body["port_idx"]))
		if target == nil {
			application.fail(current, http.StatusBadRequest, errInvalidPort)

			return
		}

		if !target.poe {
			application.fail(current, http.StatusBadRequest, errNoPoE)

			return
		}

		application.cyclePort(current, site, device, site.effective(device, target))
	default:
		application.fail(current, http.StatusBadRequest, errInvalidPayload)

		return
	}

	writeLegacy(current.writer, nil)
}

func (application *application) handleSiteCommand(current *call, site *site, body object) {
	if text(body["cmd"]) != "delete-device" {
		application.fail(current, http.StatusBadRequest, errInvalidPayload)

		return
	}

	target := site.deviceByMAC(text(body["mac"]))
	if target == nil {
		application.fail(current, http.StatusBadRequest, errUnknownDevice)

		return
	}

	site.devices = slices.DeleteFunc(site.devices, func(candidate *device) bool { return candidate == target })

	application.record(current, site, "delete-device", target.mac, 0)
	application.audit(site, current.admin, "EVT_AD_DeviceForgotten",
		fmt.Sprintf("%s removed %s from the site.", current.admin, target.name), target.name)
	writeLegacy(current.writer, nil)
}

func (application *application) handleClientCommand(current *call, site *site, body object) {
	command := text(body["cmd"])
	macs := []string{}

	if mac := text(body["mac"]); mac != "" {
		macs = append(macs, mac)
	}

	if list, isList := body["macs"].([]any); isList {
		for _, mac := range list {
			macs = append(macs, text(mac))
		}
	}

	if len(macs) == 0 || !slices.Contains([]string{"block-sta", "unblock-sta", "kick-sta", "forget-sta"}, command) {
		application.fail(current, http.StatusBadRequest, errInvalidPayload)

		return
	}

	for _, mac := range macs {
		if site.clientByMAC(mac) == nil {
			application.fail(current, http.StatusBadRequest, errUnknownUser)

			return
		}
	}

	for _, mac := range macs {
		application.applyClientCommand(current, site, site.clientByMAC(mac), command)
	}

	writeLegacy(current.writer, nil)
}

func (application *application) applyClientCommand(current *call, site *site, client *client, command string) {
	name := client.displayName()

	switch command {
	case "block-sta":
		client.blocked = true
		client.online = false
		site.knownClient(client)["blocked"] = true
		application.addEvent(site, event{category: categoryClient, severity: severityWarning, key: "EVT_WC_Blocked", message: fmt.Sprintf("%s was blocked from the network.", name), client: name})
		application.audit(site, current.admin, "EVT_AD_ClientBlocked", fmt.Sprintf("%s blocked %s.", current.admin, name), name)
	case "unblock-sta":
		client.blocked = false
		client.online = true
		site.knownClient(client)["blocked"] = false
		application.audit(site, current.admin, "EVT_AD_ClientUnblocked", fmt.Sprintf("%s unblocked %s.", current.admin, name), name)
	case "kick-sta":
		application.addEvent(site, event{category: categoryClient, severity: severityInfo, key: "EVT_WU_Disconnected", message: fmt.Sprintf("%s was disconnected and is reconnecting.", name), client: name})
		application.audit(site, current.admin, "EVT_AD_ClientReconnected", fmt.Sprintf("%s reconnected %s.", current.admin, name), name)
	case "forget-sta":
		site.forgetClient(client)
		application.audit(site, current.admin, "EVT_AD_ClientForgotten", fmt.Sprintf("%s forgot %s.", current.admin, name), name)
	}

	application.record(current, site, command, client.mac, 0)
}

// knownClient returns the client's record in rest/user, creating it when the
// client has none yet.
func (site *site) knownClient(client *client) object {
	key := collectionKey(resource.FamilyLegacy, pathUsers)
	for _, candidate := range site.collections[key] {
		if text(candidate["mac"]) == client.mac {
			return candidate
		}
	}

	record := object{
		"_id":      client.legacyID,
		"site_id":  objectIDFor("site", site.ref),
		"mac":      client.mac,
		"hostname": client.hostname,
		"oui":      client.oui,
		"is_wired": client.wired,
		"is_guest": client.guest,
		"blocked":  client.blocked,
	}
	if client.alias != "" {
		record["name"] = client.alias
	}

	site.collections[key] = append(site.collections[key], record)

	return record
}

func (site *site) forgetClient(forgotten *client) {
	key := collectionKey(resource.FamilyLegacy, pathUsers)

	site.clients = slices.DeleteFunc(site.clients, func(candidate *client) bool { return candidate == forgotten })
	site.collections[key] = slices.DeleteFunc(site.collections[key], func(candidate object) bool {
		return text(candidate["mac"]) == forgotten.mac
	})
}

func (application *application) restartDevice(current *call, site *site, device *device) {
	device.restart(application.clock())

	application.record(current, site, "restart", device.mac, 0)
	application.addEvent(site, event{
		category: categoryDevice, severity: severityInfo, key: restartKey(device),
		message: fmt.Sprintf("%s was restarted by %s.", device.name, current.admin), device: device.name, admin: current.admin,
	})
	application.audit(site, current.admin, "EVT_AD_DeviceRestarted", fmt.Sprintf("%s restarted %s.", current.admin, device.name), device.name)
}

func (application *application) adoptDevice(current *call, site *site, device *device) {
	if device.state == statePending {
		device.state = stateOnline
		device.restart(application.clock())

		if device.name == "" {
			device.name = device.model
		}
	}

	application.record(current, site, "adopt", device.mac, 0)
	application.addEvent(site, event{
		category: categoryDevice, severity: severityInfo, key: "EVT_SW_Adopted",
		message: fmt.Sprintf("%s was adopted by %s.", device.name, current.admin), device: device.name, admin: current.admin,
	})
	application.audit(site, current.admin, "EVT_AD_DeviceAdopted", fmt.Sprintf("%s adopted %s.", current.admin, device.name), device.name)
}

func (application *application) upgradeDevice(current *call, site *site, device *device) {
	application.record(current, site, "upgrade", device.mac, 0)

	if device.upgradeTo == "" {
		return
	}

	previous := device.version
	device.version = device.upgradeTo
	device.upgradeTo = ""
	device.restart(application.clock())

	application.addEvent(site, event{
		category: categoryUpdate, severity: severityInfo, key: "EVT_SW_Upgraded",
		message: fmt.Sprintf("%s was updated from %s to %s.", device.name, previous, device.version), device: device.name,
	})
	application.audit(site, current.admin, "EVT_AD_DeviceUpgraded", fmt.Sprintf("%s started a firmware update of %s.", current.admin, device.name), device.name)
}

func (application *application) cyclePort(current *call, site *site, device *device, target effectivePort) {
	application.record(current, site, "power-cycle", device.mac, target.idx)
	application.addEvent(site, event{
		category: categoryDevice, severity: severityInfo, key: "EVT_SW_PoeCycled",
		message: fmt.Sprintf("PoE on port %d (%s) of %s was power-cycled by %s.", target.idx, target.name, device.name, current.admin),
		device:  device.name, admin: current.admin,
	})
	application.audit(site, current.admin, "EVT_AD_PortPowerCycled",
		fmt.Sprintf("%s power-cycled port %d of %s.", current.admin, target.idx, device.name), device.name)
	application.powerCycled(site, device, target)
}

func restartKey(device *device) string {
	switch device.kind {
	case "uap":
		return "EVT_AP_RestartedUnknown"
	case "usw":
		return "EVT_SW_RestartedUnknown"
	default:
		return "EVT_GW_RestartedUnknown"
	}
}

// routeLegacyRest serves rest/device and the generic collections. segments
// still starts with "rest".
func (application *application) routeLegacyRest(current *call, site *site, segments []string) {
	switch {
	case len(segments) >= 2 && segments[1] == "device":
		application.handleRestDevice(current, site, segments[2:])
	case len(segments) >= 2 && segments[1] == "setting":
		application.handleSettings(current, site, segments[2:])
	default:
		application.routeCollection(current, site, resource.FamilyLegacy, segments)
	}
}

func (application *application) handleRestDevice(current *call, site *site, segments []string) {
	if len(segments) != 1 {
		application.handleStatDevice(current, site, nil)

		return
	}

	device := site.deviceByID(segments[0])
	if device == nil {
		application.fail(current, http.StatusNotFound, errNotFound)

		return
	}

	if current.request.Method == http.MethodGet {
		writeLegacy(current.writer, []any{application.legacyDevice(site, device)})

		return
	}

	if current.request.Method != http.MethodPut {
		application.fail(current, http.StatusMethodNotAllowed, errInvalidPayload)

		return
	}

	if !application.requireWrite(current) {
		return
	}

	body, ok := application.body(current)
	if !ok {
		return
	}

	if !application.updateDevice(current, site, device, body) {
		return
	}

	writeLegacy(current.writer, []any{application.legacyDevice(site, device)})
}

// deviceSettings lists the fields of a rest/device update that are stored and
// shown again as they are.
func deviceSettings() []string {
	return []string{
		"config_network", "mgmt_network_id", "radio_table", "mbb_overrides", "led_override", "led_override_color",
		"led_override_color_brightness", "snmp_contact", "snmp_location", "jumboframe_enabled", "flowctrl_enabled",
		"stp_version", "stp_priority",
	}
}

// validNetworkConfig reports whether a device could come up with the IP
// settings: a static address needs a netmask and a gateway.
func validNetworkConfig(value any) bool {
	config, isObject := value.(map[string]any)
	if !isObject {
		return false
	}

	switch text(config["type"]) {
	case "dhcp":
		return true
	case "static":
		return text(config["ip"]) != "" && text(config["netmask"]) != "" && text(config["gateway"]) != ""
	default:
		return false
	}
}

// configure stores the settings of a rest/device update.
func (device *device) configure(body object) {
	for _, field := range deviceSettings() {
		value, present := body[field]
		if !present {
			continue
		}

		if device.settings == nil {
			device.settings = object{}
		}

		device.settings[field] = value
	}

	if network, isObject := body["config_network"].(map[string]any); isObject && text(network["type"]) == "static" {
		device.ip = text(network["ip"])
	}
}

// updateDevice applies a rest/device update: a new name, settings, and a
// complete replacement of the port overrides.
func (application *application) updateDevice(current *call, site *site, device *device, body object) bool {
	if network, present := body["config_network"]; present && !validNetworkConfig(network) {
		application.fail(current, http.StatusBadRequest, errInvalidPayload)

		return false
	}

	device.configure(body)

	if name := text(body["name"]); name != "" {
		device.name = name
	}

	rawOverrides, hasOverrides := body["port_overrides"]
	if !hasOverrides {
		return true
	}

	list, isList := rawOverrides.([]any)
	if !isList {
		application.fail(current, http.StatusBadRequest, errInvalidPayload)

		return false
	}

	overrides := make([]object, 0, len(list))

	for _, item := range list {
		override, isObject := item.(map[string]any)
		if !isObject || device.port(integer(override["port_idx"])) == nil {
			application.fail(current, http.StatusBadRequest, errInvalidPort)

			return false
		}

		overrides = append(overrides, cloneObject(override))
	}

	device.overrides = overrides

	application.audit(site, current.admin, "EVT_AD_DeviceConfigured",
		fmt.Sprintf("%s changed the port configuration of %s.", current.admin, device.name), device.name)
	application.applyLinkChanges(site)

	return true
}

// handleAdmins serves /api/stat/admin.
func (application *application) handleAdmins(current *call) {
	data := make([]any, 0, len(application.state.admins))
	for _, admin := range application.state.admins {
		data = append(data, cloneObject(admin))
	}

	writeLegacy(current.writer, data)
}

// handleUsers serves the console's users application: the administrators
// in the shape of UniFi OS, with roles and scopes.
func (application *application) handleUsers(current *call) {
	if status := application.failureFor(UsersPath); status != 0 {
		writeJSON(current.writer, status, object{"code": status, "codeS": "ERROR", "msg": "Injected failure.", "data": nil})

		return
	}

	users := make([]any, 0, len(application.state.admins))

	for _, admin := range application.state.admins {
		name := text(admin["name"])
		role := object{"unique_id": uuidFor("role", "view_only"), "name": "View Only", "system_role": true, "system_key": "view_only", "level": 6}
		scopes := []any{"read:network-site:all", "view:app:network", "systemlog:access"}

		if admin["is_super"] == true {
			role = object{"unique_id": uuidFor("role", "owner"), "name": "Owner", "system_role": true, "system_key": "owner", "level": 1}
			scopes = []any{"admin:network-site:all", "write:network-site:all", "read:network-site:all", "view:app:network", "systemlog:access"}
		}

		users = append(users, object{
			"unique_id": uuidFor("user", name), "username": name, "full_name": strings.ToUpper(name[:1]) + name[1:],
			"first_name": strings.ToUpper(name[:1]) + name[1:], "last_name": "",
			"email": admin["email"], "user_email": admin["email"], "status": "ACTIVE",
			"login_time": admin["last_login"], "last_activity_time": admin["last_login"], "create_time": admin["time_created"],
			"only_local_account": true, "only_ui_account": false, "sso_account": "", "sso_username": "",
			"roles": []any{role}, "scopes": scopes, "groups": []any{},
		})
	}

	writeJSON(current.writer, http.StatusOK, object{"code": 1, "codeS": "SUCCESS", "msg": "success", "data": users})
}

// handleSelf serves /api/self, the administrator behind the API key.
func (application *application) handleSelf(current *call) {
	for _, admin := range application.state.admins {
		if text(admin["name"]) == current.admin {
			writeLegacy(current.writer, []any{cloneObject(admin)})

			return
		}
	}

	writeLegacy(current.writer, nil)
}
