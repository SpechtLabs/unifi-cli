package mockcontroller

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// Event categories and severities as the system log names them.
const (
	categoryDevice   = "DEVICE"
	categoryClient   = "CLIENT"
	categorySecurity = "SECURITY"
	categoryAdmin    = "ADMIN"
	categoryUpdate   = "UPDATE"
	categorySystem   = "SYSTEM"

	severityInfo     = "INFO"
	severityWarning  = "WARNING"
	severityCritical = "CRITICAL"
)

const (
	defaultEventPageSize = 100
	maxEventPageSize     = 1000
)

// addEvent appends an entry to a site's system log, stamped with the clock.
func (application *application) addEvent(site *site, entry event) {
	application.state.sequence++
	entry.id = objectIDFor("event", site.ref, fmt.Sprint(application.state.sequence))
	entry.time = application.clock().UTC()
	site.events = append(site.events, entry)

	if excess := len(site.events) - maxEvents; excess > 0 {
		site.events = slices.Clone(site.events[excess:])
	}
}

// audit appends an administrator activity entry.
func (application *application) audit(site *site, admin, key, message, subject string) {
	application.addEvent(site, event{
		category: categoryAdmin, severity: severityInfo, key: key, message: message, admin: admin, device: subject,
	})
}

// newestFirst returns a site's events sorted by time, newest first. Events
// with equal time keep the order they were logged in, latest first.
func newestFirst(site *site) []event {
	sorted := slices.Clone(site.events)
	slices.Reverse(sorted)
	slices.SortStableFunc(sorted, func(left, right event) int { return right.time.Compare(left.time) })

	return sorted
}

// routeV2 serves /v2/api/site/{site}/...
func (application *application) routeV2(current *call, ref string, segments []string) {
	site := application.state.siteByRef(ref)
	if site == nil {
		application.fail(current, http.StatusNotFound, "Site not found.")

		return
	}

	if len(segments) == 1 && segments[0] == "aggregated-dashboard" && current.request.Method == http.MethodGet {
		application.handleDashboard(current, site)

		return
	}

	if hasPrefix(segments, "system-log") {
		application.handleSystemLog(current, site, segments[1:])

		return
	}

	application.routeCollection(current, site, resource.FamilyV2, segments)
}

// systemLogStream maps the system log's endpoints to the categories they
// serve; "all" serves every category.
func systemLogStream(name string) ([]string, bool) {
	switch name {
	case "all":
		return nil, true
	case adminActivityStream:
		return []string{categoryAdmin}, true
	case "device-alert":
		return []string{categoryDevice}, true
	case "client-alert":
		return []string{categoryClient}, true
	case "update-alert":
		return []string{categoryUpdate}, true
	case "threat-alert":
		return []string{categorySecurity}, true
	case "next-ai-alert":
		return []string{"NONE"}, true
	default:
		return nil, false
	}
}

// handleSystemLog serves the paged system log of the v2 API.
func (application *application) handleSystemLog(current *call, site *site, segments []string) {
	if current.request.Method != http.MethodPost || len(segments) != 1 {
		application.fail(current, http.StatusNotFound, "Not Found")

		return
	}

	categories, known := systemLogStream(segments[0])
	if !known {
		application.fail(current, http.StatusNotFound, "Not Found")

		return
	}

	body, ok := application.body(current)
	if !ok {
		return
	}

	list, _ := body["categories"].([]any)
	for _, category := range list {
		categories = append(categories, strings.ToUpper(text(category)))
	}

	from := int64(integer(body["timestampFrom"]))
	to := int64(integer(body["timestampTo"]))

	render := systemLogEntry
	if segments[0] == adminActivityStream {
		render = adminActivityEntry
	}

	matching := []any{}

	for _, entry := range newestFirst(site) {
		stamp := entry.time.UnixMilli()
		if stamp < from || (to > 0 && stamp > to) {
			continue
		}

		if len(categories) > 0 && !slices.Contains(categories, entry.category) {
			continue
		}

		matching = append(matching, render(entry))
	}

	size := integer(body["pageSize"])
	if size <= 0 {
		size = defaultEventPageSize
	}

	size = min(size, maxEventPageSize)
	page := max(integer(body["pageNumber"]), 0)
	start := min(page*size, len(matching))

	writeJSON(current.writer, http.StatusOK, object{
		"data":                matching[start:min(start+size, len(matching))],
		"page_number":         page,
		"total_element_count": len(matching),
		"total_page_count":    (len(matching) + size - 1) / size,
	})
}

const adminActivityStream = "admin-activity"

// adminActivityEntry renders an event as the administrator activity stream
// does. Its shape differs from the rest of the system log: no category,
// severity or parameters; the entry's own fields explain the placeholders.
func adminActivityEntry(entry event) object {
	template := entry.message
	if entry.admin != "" {
		template = strings.ReplaceAll(template, entry.admin, "{ADMIN}")
	}

	return object{
		"id":        entry.id,
		"timestamp": entry.time.UnixMilli(),
		"key":       entry.key,
		"message":   template,
		"admin":     object{"_id": objectIDFor("admin", entry.admin), "name": entry.admin, "avatar_id": ""},
		"ip":        "192.168.10.20",
		"platform":  "WEB",
	}
}

// systemLogEntry renders an event as the v2 system log does: the message is
// a template whose {PLACEHOLDERS} are explained by the parameters.
func systemLogEntry(entry event) object {
	parameters := object{}
	template := entry.message

	for _, parameter := range []struct{ key, name string }{
		{key: "DEVICE", name: entry.device}, {key: "CLIENT", name: entry.client}, {key: "ADMIN", name: entry.admin},
	} {
		if parameter.name == "" {
			continue
		}

		parameters[parameter.key] = object{"id": objectIDFor("parameter", parameter.key, parameter.name), "name": parameter.name}
		template = strings.ReplaceAll(template, parameter.name, "{"+parameter.key+"}")
	}

	category, subcategory := systemLogCategory(entry)

	return object{
		"id":                entry.id,
		"timestamp":         entry.time.UnixMilli(),
		"category":          category,
		"subcategory":       subcategory,
		"severity":          systemLogSeverity(entry.severity),
		"key":               entry.key,
		"title_raw":         eventTitle(entry.key),
		"message_raw":       template,
		"parameters":        parameters,
		"show_on_dashboard": entry.severity == severityCritical,
	}
}

// systemLogCategory maps an event to the category names of the system log.
func systemLogCategory(entry event) (string, string) {
	switch entry.category {
	case categoryClient:
		return "CLIENT_DEVICES", "CLIENT_CONNECTIVITY"
	case categoryAdmin:
		return "AUDIT", "ADMIN_ACTIVITY"
	case categorySecurity:
		return "SECURITY", "THREAT_MANAGEMENT"
	case categoryUpdate:
		return "UPDATES", "DEVICE_UPDATES"
	case categoryDevice:
		if strings.Contains(entry.key, "Poe") {
			return "UNIFI_ETHERNET_PORTS", "POE"
		}

		return "UNIFI_DEVICES", "DEVICE_CONNECTIVITY"
	default:
		if strings.Contains(entry.key, "WAN") || strings.Contains(entry.key, "SpeedTest") {
			return "INTERNET_AND_WAN", "WAN_CONNECTIVITY"
		}

		return "SYSTEM", "GENERAL"
	}
}

func systemLogSeverity(severity string) string {
	switch severity {
	case severityCritical:
		return "HIGH"
	case severityWarning:
		return "MEDIUM"
	default:
		return "LOW"
	}
}

// eventTitle derives a short title from an event key, for example
// "AP Lost Contact" from "EVT_AP_Lost_Contact".
func eventTitle(key string) string {
	return strings.ReplaceAll(strings.TrimPrefix(key, "EVT_"), "_", " ")
}

// handleLegacyEvents serves stat/event and stat/alarm. Alarms are the
// security events of at least warning severity.
func (application *application) handleLegacyEvents(current *call, site *site, alarms bool) {
	limit, within := 3000, 0

	if current.request.Method == http.MethodPost {
		body, ok := application.body(current)
		if !ok {
			return
		}

		if requested := integer(body["_limit"]); requested > 0 {
			limit = requested
		}

		within = integer(body["within"])
	}

	oldest := time.Time{}
	if within > 0 {
		oldest = application.clock().Add(-time.Duration(within) * time.Hour)
	}

	data := []any{}

	for _, entry := range newestFirst(site) {
		if len(data) >= limit || entry.time.Before(oldest) {
			break
		}

		if alarms && (entry.category != categorySecurity || entry.severity == severityInfo) {
			continue
		}

		data = append(data, legacyEvent(site, entry, alarms))
	}

	writeLegacy(current.writer, data)
}

func legacyEvent(site *site, entry event, alarm bool) object {
	rendered := object{
		"_id":       entry.id,
		"time":      entry.time.UnixMilli(),
		"datetime":  entry.time.Format(time.RFC3339),
		"key":       entry.key,
		"msg":       entry.message,
		"subsystem": legacySubsystem(entry),
		"site_id":   objectIDFor("site", site.ref),
	}

	if alarm {
		rendered["archived"] = false
	}

	if entry.admin != "" {
		rendered["admin"] = entry.admin
	}

	if entry.client != "" {
		rendered["hostname"] = entry.client
	}

	if entry.device != "" {
		rendered[legacyDeviceField(entry.key)] = entry.device
	}

	return rendered
}

func legacyDeviceField(key string) string {
	switch {
	case strings.Contains(key, "_AP_"), strings.Contains(key, "_WU_"), strings.Contains(key, "_WG_"), strings.Contains(key, "_WC_"):
		return "ap_name"
	case strings.Contains(key, "_SW_"), strings.Contains(key, "_LU_"):
		return "sw_name"
	case strings.Contains(key, "_AD_"):
		return "subject"
	default:
		return "gw_name"
	}
}

func legacySubsystem(entry event) string {
	switch {
	case strings.Contains(entry.key, "_AP_"), strings.Contains(entry.key, "_WU_"), strings.Contains(entry.key, "_WG_"), strings.Contains(entry.key, "_WC_"):
		return "wlan"
	case strings.Contains(entry.key, "_GW_"), strings.Contains(entry.key, "_IPS_"):
		return "wan"
	default:
		return "lan"
	}
}
