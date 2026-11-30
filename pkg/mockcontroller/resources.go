package mockcontroller

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

const pathVouchers = "hotspot/vouchers"

// collectionRequest is one request against a configuration collection.
type collectionRequest struct {
	site      *site
	family    resource.Family
	path      string
	id        string
	key       string
	idField   string
	nameField string
}

// routeCollection serves the generic CRUD of every configuration kind in the
// resource registry.
func (application *application) routeCollection(current *call, site *site, family resource.Family, segments []string) {
	request, known := application.matchCollection(site, family, segments)
	if !known {
		application.fail(current, http.StatusNotFound, notFoundMessage(family, "Not Found"))

		return
	}

	switch current.request.Method {
	case http.MethodGet:
		application.readCollection(current, request)
	case http.MethodPost:
		application.createObject(current, request)
	case http.MethodPut, http.MethodPatch:
		application.updateObject(current, request)
	case http.MethodDelete:
		application.deleteObject(current, request)
	default:
		application.fail(current, http.StatusMethodNotAllowed, notFoundMessage(family, "Method Not Allowed"))
	}
}

// matchCollection resolves path segments to a registered collection and an
// optional object identifier.
func (application *application) matchCollection(site *site, family resource.Family, segments []string) (collectionRequest, bool) {
	full := strings.Join(segments, "/")
	request := collectionRequest{site: site, family: family, idField: "_id"}

	if family == resource.FamilyIntegration {
		request.idField = "id"
	}

	if nameField, known := application.names[collectionKey(family, full)]; known {
		request.path, request.nameField = full, nameField
		request.key = collectionKey(family, full)

		return request, true
	}

	if len(segments) < 2 {
		return request, false
	}

	parent := strings.Join(segments[:len(segments)-1], "/")

	nameField, known := application.names[collectionKey(family, parent)]
	if !known {
		return request, false
	}

	request.path, request.nameField, request.id = parent, nameField, segments[len(segments)-1]
	request.key = collectionKey(family, parent)

	return request, true
}

func (application *application) readCollection(current *call, request collectionRequest) {
	stored := request.site.collections[request.key]

	if request.id != "" {
		index := indexOf(stored, request.idField, request.id)
		if index < 0 {
			application.fail(current, http.StatusNotFound, notFoundMessage(request.family, "Object "+strconv.Quote(request.id)+" not found."))

			return
		}

		application.writeObject(current, request, http.StatusOK, stored[index])

		return
	}

	keep, filterErr := listFilter(current.request.URL.Query().Get("filter"))
	if filterErr != "" || (request.family != resource.FamilyIntegration && current.request.URL.Query().Has("filter")) {
		application.fail(current, http.StatusBadRequest, notFoundMessage(request.family, "Unsupported filter: "+filterErr))

		return
	}

	items := make([]any, 0, len(stored))

	for _, item := range stored {
		if keep(item) {
			items = append(items, summarize(request, item))
		}
	}

	switch request.family {
	case resource.FamilyIntegration:
		application.writePage(current, items)
	case resource.FamilyLegacy:
		writeLegacy(current.writer, items)
	default:
		writeJSON(current.writer, http.StatusOK, items)
	}
}

func (application *application) createObject(current *call, request collectionRequest) {
	if request.id != "" {
		application.fail(current, http.StatusMethodNotAllowed, notFoundMessage(request.family, "Method Not Allowed"))

		return
	}

	if !application.requireWrite(current) {
		return
	}

	body, ok := application.body(current)
	if !ok || !application.validate(current, request, body, "") {
		return
	}

	delete(body, request.idField)
	created := cloneObject(body)
	created[request.idField] = application.state.nextID(request.family, request.path)
	application.decorate(request, created)

	request.site.collections[request.key] = append(request.site.collections[request.key], created)

	application.auditConfig(current, request, "created", created)
	application.writeObject(current, request, http.StatusCreated, created)
}

func (application *application) updateObject(current *call, request collectionRequest) {
	if !application.requireWrite(current) {
		return
	}

	stored := request.site.collections[request.key]

	index := indexOf(stored, request.idField, request.id)
	if request.id == "" || index < 0 {
		application.fail(current, http.StatusNotFound, notFoundMessage(request.family, "Object "+strconv.Quote(request.id)+" not found."))

		return
	}

	if !application.requireConfigurable(current, stored[index]) {
		return
	}

	body, ok := application.body(current)
	if !ok || !application.validate(current, request, body, request.id) {
		return
	}

	updated := cloneObject(body)
	for _, managed := range []string{request.idField, "site_id", "metadata", "code", "createdAt"} {
		if value, present := stored[index][managed]; present {
			updated[managed] = value
		}
	}

	stored[index] = updated

	application.auditConfig(current, request, "updated", updated)
	application.writeObject(current, request, http.StatusOK, updated)
}

func (application *application) deleteObject(current *call, request collectionRequest) {
	if !application.requireWrite(current) {
		return
	}

	stored := request.site.collections[request.key]

	index := indexOf(stored, request.idField, request.id)
	if request.id == "" || index < 0 {
		application.fail(current, http.StatusNotFound, notFoundMessage(request.family, "Object "+strconv.Quote(request.id)+" not found."))

		return
	}

	if !application.requireConfigurable(current, stored[index]) || !application.requireDeletable(current, request, stored[index]) {
		return
	}

	removed := stored[index]
	request.site.collections[request.key] = slices.Delete(stored, index, index+1)

	application.auditConfig(current, request, "deleted", removed)

	if request.family == resource.FamilyLegacy {
		writeLegacy(current.writer, nil)

		return
	}

	writeJSON(current.writer, http.StatusOK, object{})
}

// The origins an object of the official API can have.
const (
	originUser   = "USER_DEFINED"
	originSystem = "SYSTEM_DEFINED"
)

// sharedNamePaths lists the official collections whose objects may share a
// name: system firewall policies are all called "Allow All Traffic" and
// differ by their zones, a DNS domain has one policy per record type, and
// vouchers are created in batches under one name.
var sharedNamePaths = []string{pathPolicies, pathDNSPolicies, pathVouchers}

// summaryFields lists, per official collection, the fields its list
// endpoint returns. The item endpoint returns the whole object. Collections
// that are not listed here return whole objects from both.
var summaryFields = map[string][]string{
	pathNetworks: {"management", "id", "name", "enabled", "vlanId", "metadata", "zoneId", "default"},
	pathWifi:     {"type", "id", "name", "enabled", "metadata", "network", "securityConfiguration.type", "broadcastingFrequenciesGHz"},
	pathPolicies: {
		"id", "enabled", "name", "index", "action", "source.zoneId", "destination.zoneId", "ipProtocolScope.ipVersion",
		"reportFlowEnabled", "metadata",
	},
	pathZones:       {"id", "name", "networkIds", "metadata"},
	pathDNSPolicies: {"type", "id", "enabled", "metadata", "domain", "ipv4Address", "ipv6Address", "targetDomain", "ipAddress", "ttlSeconds"},
}

// summarize renders an object as an item of its collection's list.
func summarize(request collectionRequest, stored object) object {
	fields, summarized := summaryFields[request.path]
	if !summarized || request.family != resource.FamilyIntegration {
		return cloneObject(stored)
	}

	full := cloneObject(stored)
	summary := object{}

	for _, field := range fields {
		parent, child, nested := strings.Cut(field, ".")

		value, present := full[parent]
		if !present {
			continue
		}

		if !nested {
			summary[parent] = value

			continue
		}

		inner, isObject := value.(map[string]any)
		if !isObject {
			continue
		}

		if _, started := summary[parent]; !started {
			summary[parent] = object{}
		}

		if leaf, has := inner[child]; has {
			summary[parent].(map[string]any)[child] = leaf
		}
	}

	return summary
}

// requiredFields lists, per official collection, the fields a create or
// update must carry besides the name. A real controller validates far more;
// this catches the client that sends a summary or an empty body.
var requiredFields = map[string][]string{
	pathNetworks:      {"management", "enabled", "vlanId"},
	pathWifi:          {"type", "enabled", "network", "securityConfiguration"},
	pathZones:         {"networkIds"},
	pathPolicies:      {"enabled", "action", "source", "destination"},
	pathACLRules:      {"type", "enabled", "action"},
	pathDNSPolicies:   {"type", "enabled"},
	pathMatchingLists: {"type", "items"},
	pathVouchers:      {"timeLimitMinutes"},
}

// requireFields rejects a body of an official kind that lacks one of the
// kind's required fields.
func (application *application) requireFields(current *call, request collectionRequest, body object) bool {
	if request.family != resource.FamilyIntegration {
		return true
	}

	for _, field := range requiredFields[request.path] {
		if _, present := body[field]; !present {
			application.fail(current, http.StatusBadRequest, fmt.Sprintf("Field %q is required.", field))

			return false
		}
	}

	if request.path == pathWifi && !validPassphrase(body) {
		application.fail(current, http.StatusBadRequest,
			fmt.Sprintf("A WiFi broadcast with personal security needs a passphrase of %d to %d characters.", minPassphraseLength, maxPassphraseLength))

		return false
	}

	return true
}

// The lengths WPA allows for a passphrase.
const (
	minPassphraseLength = 8
	maxPassphraseLength = 63
)

// validPassphrase reports whether a WiFi broadcast carries the passphrase
// its security mode needs. Every personal mode (WPA2, WPA3 and the mixed
// ones) needs one; open and enterprise modes need none.
func validPassphrase(body object) bool {
	security, _ := body["securityConfiguration"].(map[string]any)
	if !strings.Contains(text(security["type"]), "PERSONAL") {
		return true
	}

	passphrase, isText := security["passphrase"].(string)

	return isText && len(passphrase) >= minPassphraseLength && len(passphrase) <= maxPassphraseLength
}

// SampleSpec returns a minimal body the mock accepts for a create or update
// in the official collection at path, without the name: every required
// field with a plausible value. Tests that only care about the round trip
// start from it. Collections of the internal APIs need nothing but a name.
func SampleSpec(path string) map[string]any {
	samples := map[string]object{
		pathNetworks:      {"management": "GATEWAY", "enabled": true, "vlanId": 3000},
		pathWifi:          {"type": "STANDARD", "enabled": true, "network": object{"type": "NATIVE"}, "securityConfiguration": object{"type": "OPEN"}},
		pathZones:         {"networkIds": []any{}},
		pathPolicies:      {"enabled": true, "action": object{"type": "ALLOW"}, "source": object{"zoneId": "a"}, "destination": object{"zoneId": "b"}},
		pathACLRules:      {"type": "IPV4", "enabled": true, "action": "ALLOW"},
		pathDNSPolicies:   {"type": "A_RECORD", "enabled": true, "ipv4Address": "192.0.2.1"},
		pathMatchingLists: {"type": "PORTS", "items": []any{}},
		pathVouchers:      {"timeLimitMinutes": 60},
	}

	return cloneObject(samples[path])
}

// requireDeletable rejects the deletion of objects a controller never lets
// go: the default network and everything the internal API marks with
// attr_no_delete.
func (application *application) requireDeletable(current *call, request collectionRequest, stored object) bool {
	switch {
	case request.family == resource.FamilyIntegration && request.path == pathNetworks && stored["default"] == true:
		application.fail(current, http.StatusBadRequest, "The default network cannot be deleted.")
	case request.family != resource.FamilyIntegration && stored["attr_no_delete"] == true:
		application.fail(current, http.StatusBadRequest, errCannotDelete)
	default:
		return true
	}

	return false
}

// listFilter parses the filter parameter of the official list endpoints.
// The mock understands the one form field.eq(value), with the value in
// single quotes or bare, and dotted paths into nested objects. It returns
// the predicate, or a description of what it does not understand.
func listFilter(expression string) (func(object) bool, string) {
	if expression == "" {
		return func(object) bool { return true }, ""
	}

	field, rest, found := strings.Cut(expression, ".eq(")
	if !found || !strings.HasSuffix(rest, ")") || field == "" || strings.ContainsAny(field, "() ") {
		return nil, strconv.Quote(expression) + "; only field.eq('value') is supported."
	}

	want := strings.Trim(strings.TrimSuffix(rest, ")"), "'")

	// A dotted name is first tried as a nested path, parent by parent.
	return func(candidate object) bool {
		var value any = candidate

		for part := range strings.SplitSeq(field, ".") {
			nested, isObject := value.(map[string]any)
			if !isObject {
				return false
			}

			value = nested[part]
		}

		return value != nil && text(value) == want
	}, ""
}

// requireConfigurable rejects changes to objects the controller manages
// itself, such as the built-in firewall policies between zones.
func (application *application) requireConfigurable(current *call, stored object) bool {
	metadata, _ := stored["metadata"].(map[string]any)
	if metadata == nil || metadata["configurable"] != false {
		return true
	}

	application.fail(current, http.StatusBadRequest, "This object is managed by the controller and cannot be changed.")

	return false
}

// validate rejects objects without a name and names that are already taken.
func (application *application) validate(current *call, request collectionRequest, body object, ownID string) bool {
	name := text(body[request.nameField])
	if name == "" {
		message := fmt.Sprintf("Field %q is required.", request.nameField)
		if request.family == resource.FamilyLegacy {
			message = errInvalidObject
		}

		application.fail(current, http.StatusBadRequest, message)

		return false
	}

	if !application.requireFields(current, request, body) {
		return false
	}

	if slices.Contains(sharedNamePaths, request.path) && request.family == resource.FamilyIntegration {
		return true
	}

	for _, candidate := range request.site.collections[request.key] {
		if text(candidate[request.nameField]) != name || text(candidate[request.idField]) == ownID {
			continue
		}

		message := fmt.Sprintf("An object with %s %q already exists.", request.nameField, name)
		if request.family == resource.FamilyLegacy {
			message = errDuplicateName
		}

		application.fail(current, http.StatusBadRequest, message)

		return false
	}

	return true
}

// decorate adds the server-managed fields of a new object.
func (application *application) decorate(request collectionRequest, created object) {
	switch {
	case request.path == pathVouchers:
		digits := hashID("voucher", text(created["id"]))
		created["code"] = strconv.FormatUint(parseHex(digits[:10])%10000000000, 10)
		created["createdAt"] = application.clock().UTC().Format(time.RFC3339)
		created["expired"] = false
		created["authorizedGuestCount"] = 0
	case request.family == resource.FamilyIntegration:
		created["metadata"] = object{"origin": originUser, "configurable": true}
	default:
		created["site_id"] = objectIDFor("site", request.site.ref)
	}
}

func (application *application) writeObject(current *call, request collectionRequest, status int, stored object) {
	if request.family == resource.FamilyLegacy {
		writeLegacy(current.writer, []any{cloneObject(stored)})

		return
	}

	writeJSON(current.writer, status, cloneObject(stored))
}

func (application *application) auditConfig(current *call, request collectionRequest, verb string, subject object) {
	name := text(subject[request.nameField])

	application.audit(request.site, current.admin, "EVT_AD_ConfigChanged",
		fmt.Sprintf("%s %s %s %q.", current.admin, verb, request.path, name), name)
}

// handleSettings serves rest/setting, whose objects exist once per key and
// can only be updated.
func (application *application) handleSettings(current *call, site *site, segments []string) {
	key := collectionKey(resource.FamilyLegacy, pathSettings)
	stored := site.collections[key]

	switch {
	case current.request.Method == http.MethodGet:
		items := []any{}

		for _, setting := range stored {
			if len(segments) == 0 || text(setting["key"]) == segments[0] {
				items = append(items, cloneObject(setting))
			}
		}

		writeLegacy(current.writer, items)
	case current.request.Method == http.MethodPut && len(segments) >= 1:
		application.updateSetting(current, site, stored, segments)
	default:
		application.fail(current, http.StatusBadRequest, errInvalidObject)
	}
}

func (application *application) updateSetting(current *call, site *site, stored []object, segments []string) {
	if !application.requireWrite(current) {
		return
	}

	index := indexOf(stored, "key", segments[0])
	if index < 0 || (len(segments) == 2 && text(stored[index]["_id"]) != segments[1]) {
		application.fail(current, http.StatusNotFound, errNotFound)

		return
	}

	body, ok := application.body(current)
	if !ok {
		return
	}

	for field, value := range cloneObject(body) {
		if field != "_id" && field != "key" && field != "site_id" {
			stored[index][field] = value
		}
	}

	application.audit(site, current.admin, "EVT_AD_SettingChanged",
		fmt.Sprintf("%s changed the %q settings.", current.admin, segments[0]), segments[0])
	writeLegacy(current.writer, []any{cloneObject(stored[index])})
}

func indexOf(stored []object, field, value string) int {
	if value == "" {
		return -1
	}

	return slices.IndexFunc(stored, func(candidate object) bool { return text(candidate[field]) == value })
}

func notFoundMessage(family resource.Family, message string) string {
	if family == resource.FamilyLegacy {
		return errNotFound
	}

	return message
}

func parseHex(digits string) uint64 {
	parsed, _ := strconv.ParseUint(digits, 16, 64)

	return parsed
}
