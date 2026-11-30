package resources

import (
	"strings"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// detail reads the fields of one object for a curated layout and remembers
// which top-level fields a layout has shown, so that the rest can follow
// under "More fields" and nothing is lost.
type detail struct {
	descriptor resource.Descriptor
	manifest   api.Manifest
	references map[api.Kind]map[string]string
	glyphs     theme.Glyphs
	location   *time.Location
	shown      map[string]bool
	sections   []keyvalue.Section
}

// separator returns what stands between the parts of a one-line summary.
func (detail *detail) separator() string {
	return " " + detail.glyphs.Separator + " "
}

// rangeDash returns what stands between the ends of a range: an en dash,
// or a hyphen where only ASCII may be drawn.
func (detail *detail) rangeDash() string {
	if detail.glyphs.Set == theme.GlyphsASCII {
		return " - "
	}

	return " – "
}

// value returns the value at a path of the spec or, failing that, of the
// status, and marks its top-level field as shown.
func (detail *detail) value(path string) (any, bool) {
	root, _, _ := strings.Cut(path, ".")
	detail.shown[root] = true

	return lookupAny(detail.manifest, path)
}

// text returns a value in words: an enumeration by its label, anything else
// compactly. A missing value is "".
func (detail *detail) text(path string) string {
	value, present := detail.value(path)
	if !present {
		return ""
	}

	return detail.descriptor.Label(Compact(value))
}

// section starts a titled group of fields.
func (detail *detail) section(title string) *group {
	return &group{detail: detail, title: title}
}

// group collects the fields of one section. Fields without a value are left
// out, so a layout can name everything a kind may have.
type group struct {
	detail *detail
	title  string
	pairs  []keyvalue.Pair
}

// field adds a value in words.
func (group *group) field(label, path string) *group {
	return group.add(label, group.detail.text(path))
}

// add adds a value the layout has put into words itself.
func (group *group) add(label, value string) *group {
	if value != "" {
		group.pairs = append(group.pairs, keyvalue.Item(label, value))
	}

	return group
}

// flag adds a boolean as yes or no.
func (group *group) flag(label, path string) *group {
	value, present := group.detail.value(path)

	flag, isFlag := value.(bool)
	if present && isFlag {
		group.pairs = append(group.pairs, keyvalue.Toned(label, format.Bool(flag), boolTone(flag, false)))
	}

	return group
}

// reference adds the name of the object an identifier refers to; an
// identifier that resolves to nothing is shown as it is.
func (group *group) reference(label, path string, kind api.Kind) *group {
	value, present := group.detail.value(path)
	if !present {
		return group
	}

	identifier := Compact(value)
	if name, known := group.detail.references[kind][identifier]; known {
		return group.add(label, name)
	}

	group.pairs = append(group.pairs, keyvalue.Toned(label, identifier, theme.ToneMuted))

	return group
}

// end closes the section; one without fields leaves no trace.
func (group *group) end() {
	if len(group.pairs) > 0 {
		group.detail.sections = append(group.detail.sections, keyvalue.Section{Title: group.title, Pairs: group.pairs})
	}
}

// curatedLayouts maps the kinds people look at most to the layout that
// shows them in words. It is an immutable table.
var curatedLayouts = map[api.Kind]func(detail *detail){
	resource.KindNetwork:        describeNetwork,
	resource.KindWifiBroadcast:  describeWifi,
	resource.KindFirewallPolicy: describeFirewallPolicy,
	resource.KindPortForward:    describePortForward,
	resource.KindVoucher:        describeVoucher,
	resource.KindPortProfile:    describePortProfile,
}

// curatedSections returns the sections of a kind's curated layout followed
// by every field the layout did not show, or nil for a kind without one.
func curatedSections(glyphs theme.Glyphs, descriptor resource.Descriptor, manifest api.Manifest, options Options) []keyvalue.Section {
	layout, curated := curatedLayouts[descriptor.Kind]
	if !curated {
		return nil
	}

	view := &detail{
		descriptor: descriptor, manifest: manifest, references: options.References, glyphs: glyphs, location: options.Location,
		shown: map[string]bool{descriptor.NameField: true},
	}
	layout(view)

	rest := map[string]any{}

	for key, value := range manifest.Spec {
		if !view.shown[key] {
			rest[key] = value
		}
	}

	return appendSections(view.sections, "More fields", "", rest, pathReferences(descriptor, options))
}

// joined joins the parts that are not empty.
func joined(separator string, parts ...string) string {
	kept := make([]string, 0, len(parts))

	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}

	return strings.Join(kept, separator)
}

// timestamp reads an RFC 3339 point in time at a path the way every view
// writes one. What is not a timestamp is shown as it is.
func (detail *detail) timestamp(path string) string {
	text := detail.text(path)

	moment, parseErr := time.Parse(time.RFC3339, text)
	if parseErr != nil {
		return text
	}

	return format.Timestamp(moment, detail.location)
}

// seconds reads a number of seconds at a path as a duration in words.
func (detail *detail) seconds(path string) string {
	value, _ := detail.value(path)

	count, isNumber := wholeNumber(value)
	if !isNumber {
		return ""
	}

	return format.Duration(time.Duration(count) * time.Second)
}

// describeNetwork lays out a network: what it is, its addressing, and what
// its clients may reach.
func describeNetwork(detail *detail) {
	detail.section("Network").
		field("VLAN", "vlanId").
		field("Managed by", "management").
		flag("Enabled", "enabled").
		flag("Default network", "default").
		reference("Firewall zone", "zoneId", resource.KindFirewallZone).
		end()

	const dhcp = "ipv4Configuration.dhcpConfiguration."

	lease := detail.seconds(dhcp + "leaseTimeSeconds")
	if lease != "" {
		lease = "lease " + lease
	}

	detail.section("IPv4").
		add("Gateway", joined("/", detail.text("ipv4Configuration.hostIpAddress"), detail.text("ipv4Configuration.prefixLength"))).
		add("DHCP", joined(detail.separator(),
			detail.text(dhcp+"mode"),
			joined(detail.rangeDash(), detail.text(dhcp+"ipAddressRange.start"), detail.text(dhcp+"ipAddressRange.stop")),
			lease)).
		field("Domain", dhcp+"domainName").
		end()

	detail.section("Access").
		flag("Isolated", "isolationEnabled").
		flag("Internet access", "internetAccessEnabled").
		flag("mDNS forwarding", "mdnsForwardingEnabled").
		flag("Cellular backup", "cellularBackupEnabled").
		end()
}

// describeWifi lays out a WiFi network: where it is broadcast, how it is
// secured, and how it treats its clients.
func describeWifi(detail *detail) {
	network := detail.section("WiFi").
		field("Type", "type").
		flag("Enabled", "enabled").
		flag("Hidden", "hideName")

	if _, specific := detail.value("network.networkId"); specific {
		network.reference("Network", "network.networkId", resource.KindNetwork)
	} else {
		network.field("Network", "network.type")
	}

	if bands := detail.text("broadcastingFrequenciesGHz"); bands != "" {
		network.add("Bands", bands+" GHz")
	}

	network.end()

	detail.section("Security").
		field("Mode", "securityConfiguration.type").
		field("Passphrase", "securityConfiguration.passphrase").
		field("Protected management frames", "securityConfiguration.pmfMode").
		flag("Fast roaming", "securityConfiguration.fastRoamingEnabled").
		field("Hotspot", "hotspotConfiguration.type").
		end()

	detail.section("Clients").
		flag("Client isolation", "clientIsolationEnabled").
		flag("Band steering", "bandSteeringEnabled").
		flag("Multicast to unicast", "multicastToUnicastConversionEnabled").
		flag("U-APSD", "uapsdEnabled").
		field("Broadcast by", "broadcastingDeviceFilter.type").
		end()
}

// describeFirewallPolicy lays out a firewall policy as the sentence it is:
// an action on traffic from one zone to another.
func describeFirewallPolicy(detail *detail) {
	action := detail.text("action.type")
	if allowed, _ := detail.value("action.allowReturnTraffic"); allowed == true {
		action += ", return traffic allowed"
	}

	detail.section("Policy").
		add("Action", action).
		flag("Enabled", "enabled").
		field("Description", "description").
		field("IP version", "ipProtocolScope.ipVersion").
		flag("Logging", "loggingEnabled").
		flag("Flow reports", "reportFlowEnabled").
		end()

	detail.section("Source").
		reference("Zone", "source.zoneId", resource.KindFirewallZone).
		field("Only", "source.trafficFilter").
		end()

	detail.section("Destination").
		reference("Zone", "destination.zoneId", resource.KindFirewallZone).
		field("Only", "destination.trafficFilter").
		end()
}

// describePortForward lays out a port forward as the path a connection
// takes.
func describePortForward(detail *detail) {
	detail.section("Forward").
		flag("Enabled", "enabled").
		field("Protocol", "proto").
		field("From", "src").
		add("WAN", joined(" port ", detail.text("pfwd_interface"), detail.text("dst_port"))).
		add("To", joined(":", detail.text("fwd"), detail.text("fwd_port"))).
		flag("Logging", "log").
		end()
}

// describeVoucher lays out a hotspot voucher: the code to hand out, what it
// grants, and how much of it is used.
func describeVoucher(detail *detail) {
	code := detail.text("code")
	if len(code) > codeGroup {
		code = grouped(code)
	}

	duration := ""
	if minutes, isNumber := wholeNumber(first(detail.value("timeLimitMinutes"))); isNumber {
		duration = format.Duration(time.Duration(minutes) * time.Minute)
	}

	detail.section("Voucher").
		add("Code", code).
		add("Grants", duration).
		add("Guests", joined(" of ", detail.text("authorizedGuestCount"), detail.text("authorizedGuestLimit"))).
		field("Data limit (MB)", "dataUsageLimitMBytes").
		flag("Expired", "expired").
		end()

	detail.section("Timeline").
		add("Created", detail.timestamp("createdAt")).
		add("Activated", detail.timestamp("activatedAt")).
		add("Expires", detail.timestamp("expiresAt")).
		end()
}

// first returns the value of a lookup, dropping whether it was present.
func first(value any, _ bool) any {
	return value
}

// describePortProfile lays out a switch port profile: which networks the
// port carries, its power, and its protections.
func describePortProfile(detail *detail) {
	detail.section("Networks").
		field("Carries", "forward").
		reference("Native network", "native_networkconf_id", resource.KindNetworkConf).
		field("Operation", "op_mode").
		end()

	detail.section("Port").
		field("PoE", "poe_mode").
		flag("Auto-negotiation", "autoneg").
		flag("Isolation", "isolation").
		flag("Port security", "port_security_enabled").
		flag("Spanning tree", "stp_port_mode").
		flag("LLDP-MED", "lldpmed_enabled").
		end()
}
