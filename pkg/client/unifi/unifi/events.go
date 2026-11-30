package unifi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

const (
	eventPageSize = 200
	maxEventPages = 50
	eventHorizon  = 24 * time.Hour
)

// systemLogEntry is one entry of the v2 system log. Its message is a
// template such as "{CLIENT} connected to {WLAN} on {DEVICE}." whose
// placeholders are explained by the parameters. The administrator activity
// stream has no parameters, category or severity; its placeholders are
// explained by the entry's own fields ("admin", "ip", "platform").
type systemLogEntry struct {
	ID         string                     `json:"id"`
	Timestamp  number                     `json:"timestamp"`
	Category   string                     `json:"category"`
	Severity   string                     `json:"severity"`
	Key        string                     `json:"key"`
	TitleRaw   string                     `json:"title_raw"`
	MessageRaw string                     `json:"message_raw"`
	Message    string                     `json:"message"`
	Parameters map[string]json.RawMessage `json:"parameters"`

	// fields holds every top-level field of the entry.
	fields map[string]json.RawMessage
}

// UnmarshalJSON implements json.Unmarshaler. Besides the known fields it
// keeps all top-level fields, which explain placeholders without parameter.
func (entry *systemLogEntry) UnmarshalJSON(raw []byte) error {
	type known systemLogEntry

	var decoded known

	unmarshalErr := json.Unmarshal(raw, &decoded)
	if unmarshalErr == nil {
		unmarshalErr = json.Unmarshal(raw, &decoded.fields)
	}

	if unmarshalErr != nil {
		return humane.Wrap(unmarshalErr, "A system log entry has an unexpected shape.",
			"Update unifi-cli; the controller may be newer than this version understands.")
	}

	*entry = systemLogEntry(decoded)

	return nil
}

// names resolves the entry's placeholders: from the parameters, else from
// the entry's own field of the same name in lowercase.
func (entry systemLogEntry) names() map[string]string {
	names := parameterNames(entry.Parameters)

	for field, raw := range entry.fields {
		key := strings.ToUpper(field)
		if _, explained := names[key]; explained {
			continue
		}

		if value := parameterName(raw); value != "" {
			names[key] = value
		}
	}

	if platform, found := names["PLATFORM"]; found {
		names["PLATFORM"] = strings.ToLower(platform)
	}

	return names
}

// legacyEvent is one entry of the internal stat/event and stat/alarm lists.
type legacyEvent struct {
	ID       string `json:"_id"`
	Time     number `json:"time"`
	Key      string `json:"key"`
	Msg      string `json:"msg"`
	Admin    string `json:"admin"`
	Hostname string `json:"hostname"`
	Guest    string `json:"guest"`
	User     string `json:"user"`
	APName   string `json:"ap_name"`
	SwName   string `json:"sw_name"`
	GwName   string `json:"gw_name"`
	Subject  string `json:"subject"`
}

// Events implements unifi.Client. The v2 system log is preferred; controllers
// without it answer from the older event and alarm lists.
func (client *Client) Events(ctx context.Context, site api.Site, query api.EventQuery) ([]api.Event, humane.Error) {
	limit := query.Limit
	if limit <= 0 {
		limit = DefaultEventLimit
	}

	events, err := client.systemLog(optional(ctx), site, query, limit)
	if err != nil && isMissing(err) {
		client.degraded(ctx, err, "the system log", "the legacy event list")

		events, err = client.legacyEvents(ctx, site)
	}

	if err != nil {
		return nil, humane.Wrap(err, fmt.Sprintf("The events of site %q cannot be listed.", site.Name),
			"The system log needs the controller's internal API, which a cloud connector may not expose; connect to the controller directly.",
			"Check that the API key belongs to an administrator of the site.")
	}

	return selectEvents(events, query, limit), nil
}

// systemLogStream picks the system log endpoint for a category. Only the
// administrator activity has a stream that matches a category exactly; the
// other categories are filtered out of the complete log.
func systemLogStream(category api.EventCategory) string {
	if category == api.CategoryAdmin {
		return "admin-activity"
	}

	return "all"
}

// streamCategory is the category of entries on a stream that does not state
// one: the administrator activity. Other streams state their categories.
func streamCategory(category api.EventCategory) api.EventCategory {
	if category == api.CategoryAdmin {
		return api.CategoryAdmin
	}

	return api.CategoryAll
}

// systemLog pages through the v2 system log until the limit is reached.
func (client *Client) systemLog(ctx context.Context, site api.Site, query api.EventQuery, limit int) ([]api.Event, humane.Error) {
	pageSize := eventPageSize
	if query.Category == api.CategoryAll || query.Category == api.CategoryAdmin {
		pageSize = min(limit, eventPageSize)
	}

	// The upper bound only has to lie in the future. Rounding it keeps the
	// body, and with it the cache key, the same from call to call.
	body := document{
		"timestampFrom": int64(0),
		"timestampTo":   client.clock().Add(eventHorizon).Truncate(time.Hour).UnixMilli(),
		"pageSize":      pageSize,
	}

	if !query.Since.IsZero() {
		body["timestampFrom"] = query.Since.UnixMilli()
	}

	path := v2Path(site) + "/system-log/" + systemLogStream(query.Category)
	events := []api.Event{}

	for pageNumber := range maxEventPages {
		body["pageNumber"] = pageNumber

		var response struct {
			Data []systemLogEntry `json:"data"`
		}

		if err := client.transport.Query(ctx, http.MethodPost, path, nil, body, &response); err != nil {
			return nil, err
		}

		for _, entry := range response.Data {
			event := convertSystemLogEntry(entry, streamCategory(query.Category))
			if query.Category == api.CategoryAll || event.Category == query.Category {
				events = append(events, event)
			}
		}

		if len(response.Data) < pageSize || len(events) >= limit {
			break
		}
	}

	return events, nil
}

// convertSystemLogEntry converts an entry. fallback is the category of
// entries that carry none, as on the administrator activity stream.
func convertSystemLogEntry(entry systemLogEntry, fallback api.EventCategory) api.Event {
	names := entry.names()

	message := ""
	for _, template := range []string{entry.MessageRaw, entry.Message, entry.TitleRaw} {
		if message == "" {
			message = renderTemplate(template, names)
		}
	}

	event := api.Event{
		ID:       entry.ID,
		Time:     time.UnixMilli(entry.Timestamp.int64()).UTC(),
		Category: fallback,
		Severity: eventSeverity(entry.Severity),
		Key:      entry.Key,
		Message:  message,
		Actor:    names["ADMIN"],
	}

	if entry.Category != "" || fallback == api.CategoryAll {
		event.Category = eventCategory(entry.Category, entry.Key)
	}

	// An event is about the client when it names one, also when it names
	// the access points involved; then about the device, then the admin.
	for _, kind := range []string{"CLIENT", "DEVICE", "ADMIN"} {
		if names[kind] != "" {
			event.Subject = names[kind]

			break
		}
	}

	return event
}

// parameterNames reads the display value of every template parameter.
func parameterNames(parameters map[string]json.RawMessage) map[string]string {
	names := make(map[string]string, len(parameters))
	for key, raw := range parameters {
		names[key] = parameterName(raw)
	}

	return names
}

// parameterName reads one parameter. It is usually an object with a name;
// other shapes are read as leniently as possible, and an empty result leaves
// the placeholder in the message.
func parameterName(raw json.RawMessage) string {
	var plain string
	if json.Unmarshal(raw, &plain) == nil {
		return plain
	}

	var described struct {
		Name     string `json:"name"`
		Hostname string `json:"hostname"`
		IP       string `json:"ip"`
		ID       string `json:"id"`
	}

	if json.Unmarshal(raw, &described) != nil {
		return string(raw)
	}

	for _, candidate := range []string{described.Name, described.Hostname, described.IP, described.ID} {
		if candidate != "" {
			return candidate
		}
	}

	return ""
}

// renderTemplate replaces every {PLACEHOLDER} that has a value. Placeholders
// without one stay as they are, so the message remains readable.
func renderTemplate(template string, names map[string]string) string {
	var rendered strings.Builder

	for {
		start := strings.IndexByte(template, '{')
		if start < 0 {
			break
		}

		end := strings.IndexByte(template[start:], '}')
		if end < 0 {
			break
		}

		rendered.WriteString(template[:start])

		placeholder := template[start : start+end+1]
		if value, known := names[placeholder[1:len(placeholder)-1]]; known && value != "" {
			rendered.WriteString(value)
		} else {
			rendered.WriteString(placeholder)
		}

		template = template[start+end+1:]
	}

	rendered.WriteString(template)

	return rendered.String()
}

// legacyEvents merges the internal event and alarm lists.
func (client *Client) legacyEvents(ctx context.Context, site api.Site) ([]api.Event, humane.Error) {
	var entries []legacyEvent
	if err := client.legacyGet(ctx, legacyPath(site)+"/stat/event", &entries); err != nil {
		return nil, err
	}

	events := make([]api.Event, 0, len(entries))
	seen := map[string]bool{}

	for _, entry := range entries {
		seen[entry.ID] = true
		events = append(events, convertLegacyEvent(entry, false))
	}

	var alarms []legacyEvent
	if err := client.legacyGet(optional(ctx), legacyPath(site)+"/stat/alarm", &alarms); err != nil {
		client.degraded(ctx, err, "the alarm list", "events without alarms")

		return events, nil
	}

	for _, alarm := range alarms {
		if !seen[alarm.ID] {
			events = append(events, convertLegacyEvent(alarm, true))
		}
	}

	return events, nil
}

func convertLegacyEvent(entry legacyEvent, alarm bool) api.Event {
	event := api.Event{
		ID:       entry.ID,
		Time:     time.UnixMilli(entry.Time.int64()).UTC(),
		Category: eventCategory("", entry.Key),
		Severity: legacySeverity(entry.Key, alarm),
		Key:      entry.Key,
		Message:  entry.Msg,
		Actor:    entry.Admin,
	}

	for _, subject := range []string{entry.Hostname, entry.Guest, entry.User, entry.APName, entry.SwName, entry.GwName, entry.Subject, entry.Admin} {
		if subject != "" {
			event.Subject = subject

			break
		}
	}

	return event
}

// eventCategory maps the system log's category names, and failing that the
// event key's prefix, to the CLI's categories. The log has more categories
// than the CLI; the ones it does not know count as system events.
func eventCategory(category, key string) api.EventCategory {
	upper := strings.ToUpper(category)
	if upper == "" {
		return categoryOfKey(key)
	}

	groups := []struct {
		category api.EventCategory
		words    []string
	}{
		{category: api.CategoryClient, words: []string{"CLIENT"}},
		{category: api.CategoryAdmin, words: []string{"AUDIT", "ADMIN"}},
		{category: api.CategorySecurity, words: []string{"SECURITY", "THREAT", "FIREWALL", "CYBERSECURE", "HONEYPOT"}},
		{category: api.CategoryUpdate, words: []string{"UPDATE"}},
		{category: api.CategoryDevice, words: []string{"DEVICE", "PORT", "ETHERNET", "WIFI", "POWER"}},
	}

	for _, group := range groups {
		for _, word := range group.words {
			if strings.Contains(upper, word) {
				return group.category
			}
		}
	}

	return api.CategorySystem
}

func categoryOfKey(key string) api.EventCategory {
	switch {
	case strings.HasPrefix(key, "EVT_AD_"):
		return api.CategoryAdmin
	case strings.HasPrefix(key, "EVT_IPS_"):
		return api.CategorySecurity
	case strings.Contains(key, "Upgrade"), strings.Contains(key, "Update"):
		return api.CategoryUpdate
	case strings.HasPrefix(key, "EVT_WU_"), strings.HasPrefix(key, "EVT_WG_"), strings.HasPrefix(key, "EVT_WC_"),
		strings.HasPrefix(key, "EVT_LU_"), strings.HasPrefix(key, "EVT_LG_"), strings.HasPrefix(key, "EVT_LC_"):
		return api.CategoryClient
	case strings.HasPrefix(key, "EVT_AP_"), strings.HasPrefix(key, "EVT_SW_"):
		return api.CategoryDevice
	case strings.HasPrefix(key, "EVT_GW_") && (strings.Contains(key, "Lost_Contact") || strings.Contains(key, "Connected") || strings.Contains(key, "Restarted")):
		return api.CategoryDevice
	default:
		return api.CategorySystem
	}
}

func eventSeverity(severity string) api.EventSeverity {
	switch strings.ToUpper(severity) {
	case "CRITICAL", "HIGH", "VERY_HIGH", "ERROR":
		return api.SeverityCritical
	case "WARNING", "WARN", "MEDIUM":
		return api.SeverityWarning
	default:
		return api.SeverityInfo
	}
}

// legacySeverity derives a severity the legacy lists do not carry.
func legacySeverity(key string, alarm bool) api.EventSeverity {
	switch {
	case strings.Contains(key, "Lost_Contact"), strings.Contains(key, "IpsAlert"):
		return api.SeverityCritical
	case alarm, strings.Contains(key, "Blocked"), strings.Contains(key, "Poor"), strings.Contains(key, "Transition"):
		return api.SeverityWarning
	default:
		return api.SeverityInfo
	}
}

// selectEvents applies the query to events from either source: category,
// age, order (newest first) and limit.
func selectEvents(events []api.Event, query api.EventQuery, limit int) []api.Event {
	selected := make([]api.Event, 0, len(events))

	for _, event := range events {
		if query.Category != api.CategoryAll && event.Category != query.Category {
			continue
		}

		if !query.Since.IsZero() && event.Time.Before(query.Since) {
			continue
		}

		selected = append(selected, event)
	}

	slices.SortStableFunc(selected, func(left, right api.Event) int { return right.Time.Compare(left.Time) })

	if len(selected) > limit {
		selected = selected[:limit]
	}

	return selected
}
