package mockcontroller

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// object is one JSON object of a configuration collection.
type object = map[string]any

// Device states as the official API names them.
const (
	stateOnline  = "ONLINE"
	stateOffline = "OFFLINE"
	statePending = "PENDING_ADOPTION"
)

// Radio codes of the internal API.
const (
	radio24 = "ng"
	radio5  = "na"
	radio6  = "6e"
)

// Port media of the internal API.
const (
	mediaGE   = "GE"
	media2G5  = "2P5GE"
	media10G  = "10GE"
	mediaSFPP = "SFP+"
)

// state is everything the mock controller knows.
type state struct {
	sites    []*site
	admins   []object
	sequence int
}

// site is one UniFi Network site with its devices, clients and configuration.
type site struct {
	id          string
	ref         string
	name        string
	devices     []*device
	clients     []*client
	collections map[string][]object
	events      []event
	apps        []appUsage
	wans        []*wan
	baseClients int
}

// wan is one internet connection of a site's gateway.
type wan struct {
	name         string
	ifname       string
	isp          string
	ip           string
	up           bool
	active       bool
	latencyMs    int
	availability float64
	downMbps     float64
	upMbps       float64
	peakDownMbps float64
	peakUpMbps   float64
}

// device is one UniFi device.
type device struct {
	id         string
	legacyID   string
	name       string
	model      string
	modelCode  string
	kind       string
	mac        string
	ip         string
	version    string
	upgradeTo  string
	state      string
	uptime     int64
	since      time.Time
	cpu        float64
	mem        float64
	features   []string
	uplinkMAC  string
	uplinkPort int
	wireless   bool
	speed      int
	ports      []*port
	overrides  []object

	// settings holds the configuration written through rest/device, by
	// field, beyond the name and the ports.
	settings object

	radios   []*radio
	locating bool

	// severed reports that the device, although configured and running,
	// has lost its way to the gateway; see links.go.
	severed bool
	txBytes int64
	rxBytes int64
	txRate  int64
	rxRate  int64
}

// port is the factory state of one port; overrides are applied on read.
type port struct {
	idx      int
	name     string
	media    string
	maxSpeed int
	speed    int
	up       bool
	poe      bool
	poeMode  string
	poeWatts float64
	profile  string
	network  string
	uplink   bool
	disabled bool
	txBytes  int64
	rxBytes  int64
	txRate   int64
	rxRate   int64
}

// radio is one radio of an access point.
type radio struct {
	code         string
	channel      int
	width        int
	txPower      int
	utilization  int
	interference int
	satisfaction int
}

// client is one network client.
type client struct {
	id           string
	legacyID     string
	mac          string
	hostname     string
	alias        string
	ip           string
	oui          string
	network      string
	wired        bool
	vpn          bool
	guest        bool
	blocked      bool
	online       bool
	essid        string
	radio        string
	signal       int
	satisfaction int
	apMAC        string
	swMAC        string
	swPort       int
	txBytes      int64
	rxBytes      int64
	txRate       int64
	rxRate       int64
	uptime       int64
	fixedIP      bool
	note         string

	// severed reports that the client lost the port or device it connects
	// through; see links.go.
	severed bool
}

// event is one entry of the system log.
type event struct {
	id       string
	time     time.Time
	category string
	severity string
	key      string
	message  string
	device   string
	client   string
	admin    string
}

// appUsage is the DPI traffic of one application.
type appUsage struct {
	name    string
	app     int
	cat     int
	txBytes int64
	rxBytes int64
}

// collectionKey addresses a configuration collection of a site.
func collectionKey(family resource.Family, path string) string {
	return string(family) + ":" + path
}

// hashID derives stable hex digits from the given parts.
func hashID(parts ...string) string {
	sum := sha1.Sum([]byte(strings.Join(parts, "\x00")))

	return hex.EncodeToString(sum[:])
}

// uuidFor derives a stable UUID-shaped identifier, as the official API uses.
func uuidFor(parts ...string) string {
	digits := hashID(parts...)

	return fmt.Sprintf("%s-%s-4%s-a%s-%s", digits[0:8], digits[8:12], digits[13:16], digits[17:20], digits[20:32])
}

// objectIDFor derives a stable 24-digit identifier, as the internal API uses.
func objectIDFor(parts ...string) string {
	return hashID(parts...)[:24]
}

// macFor derives a stable locally administered MAC address.
func macFor(name string) string {
	digits := hashID("mac", name)

	return fmt.Sprintf("02:%s:%s:%s:%s:%s", digits[0:2], digits[2:4], digits[4:6], digits[6:8], digits[8:10])
}

// nextID returns the identifier for a newly created object of a family.
func (state *state) nextID(family resource.Family, path string) string {
	state.sequence++

	parts := []string{"created", path, fmt.Sprint(state.sequence)}
	if family == resource.FamilyIntegration {
		return uuidFor(parts...)
	}

	return objectIDFor(parts...)
}

func (state *state) siteByID(id string) *site {
	for _, candidate := range state.sites {
		if candidate.id == id {
			return candidate
		}
	}

	return nil
}

func (state *state) siteByRef(ref string) *site {
	for _, candidate := range state.sites {
		if candidate.ref == ref {
			return candidate
		}
	}

	return nil
}

func (site *site) deviceByID(id string) *device {
	for _, candidate := range site.devices {
		if candidate.id == id || candidate.legacyID == id {
			return candidate
		}
	}

	return nil
}

func (site *site) deviceByMAC(mac string) *device {
	mac = strings.ToLower(mac)
	for _, candidate := range site.devices {
		if candidate.mac == mac {
			return candidate
		}
	}

	return nil
}

func (site *site) clientByMAC(mac string) *client {
	mac = strings.ToLower(mac)
	for _, candidate := range site.clients {
		if candidate.mac != "" && candidate.mac == mac {
			return candidate
		}
	}

	return nil
}

func (site *site) clientByID(id string) *client {
	for _, candidate := range site.clients {
		if candidate.id == id {
			return candidate
		}
	}

	return nil
}

// collection returns the objects stored under a family and path.
func (site *site) collection(family resource.Family, path string) []object {
	return site.collections[collectionKey(family, path)]
}

// findNamed returns the identifier of the object with the given name in a
// collection, empty when there is none.
func (site *site) findNamed(family resource.Family, path, idField, name string) string {
	for _, candidate := range site.collection(family, path) {
		if text(candidate["name"]) == name {
			return text(candidate[idField])
		}
	}

	return ""
}

// nameOf returns the name of the object with the given identifier.
func (site *site) nameOf(family resource.Family, path, idField, id string) string {
	for _, candidate := range site.collection(family, path) {
		if text(candidate[idField]) == id {
			return text(candidate["name"])
		}
	}

	return ""
}

func (device *device) port(idx int) *port {
	for _, candidate := range device.ports {
		if candidate.idx == idx {
			return candidate
		}
	}

	return nil
}

func (device *device) override(idx int) object {
	for _, candidate := range device.overrides {
		if integer(candidate["port_idx"]) == idx {
			return candidate
		}
	}

	return nil
}

// online reports whether the device is adopted, running and reachable.
func (device *device) online() bool {
	return device.state == stateOnline && !device.severed
}

// reported is the state the controller reports: a device that is cut off
// from the network is offline, whatever it was before.
func (device *device) reported() string {
	if device.state == stateOnline && device.severed {
		return stateOffline
	}

	return device.state
}

// active reports whether the client is connected right now.
func (client *client) active() bool {
	return client.online && !client.severed
}

// displayName is the alias, else the hostname, else the MAC.
func (client *client) displayName() string {
	switch {
	case client.alias != "":
		return client.alias
	case client.hostname != "":
		return client.hostname
	default:
		return client.mac
	}
}

// text renders a JSON value as the string it would compare equal to.
func text(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case json.Number:
		return typed.String()
	default:
		return fmt.Sprint(typed)
	}
}

// integer reads a JSON number as int, zero when it is none.
func integer(value any) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case json.Number:
		if parsed, parseErr := typed.Int64(); parseErr == nil {
			return int(parsed)
		}

		parsed, _ := typed.Float64()

		return int(parsed)
	default:
		return 0
	}
}

// cloneObject copies an object deeply enough that edits to the copy never
// reach the original.
func cloneObject(source object) object {
	clone := make(object, len(source))

	for key, value := range source {
		switch typed := value.(type) {
		case map[string]any:
			clone[key] = cloneObject(typed)
		case []any:
			clone[key] = cloneList(typed)
		default:
			clone[key] = value
		}
	}

	return clone
}

// cloneList copies a list like cloneObject copies an object.
func cloneList(source []any) []any {
	clone := make([]any, len(source))

	for index, value := range source {
		switch typed := value.(type) {
		case map[string]any:
			clone[index] = cloneObject(typed)
		case []any:
			clone[index] = cloneList(typed)
		default:
			clone[index] = value
		}
	}

	return clone
}

// restartUptime is the uptime a device reports right after a restart: it is
// back online and has been for a moment, which is what a controller shows
// once the device has reconnected.
const restartUptime = 5

// restart puts the device back online as freshly booted at the given time.
func (device *device) restart(now time.Time) {
	device.uptime, device.since = restartUptime, now
}

// uptimeAt returns the device's uptime in seconds. A device that restarted
// while the server runs counts on from its restart; with a frozen clock it
// stays at restartUptime.
func (device *device) uptimeAt(now time.Time) int64 {
	if device.since.IsZero() {
		return device.uptime
	}

	return device.uptime + max(int64(now.Sub(device.since).Seconds()), 0)
}
