package resource

import (
	"slices"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// The built-in kinds.
const (
	KindNetwork             api.Kind = "Network"
	KindWifiBroadcast       api.Kind = "WifiBroadcast"
	KindFirewallZone        api.Kind = "FirewallZone"
	KindFirewallPolicy      api.Kind = "FirewallPolicy"
	KindFirewallGroup       api.Kind = "FirewallGroup"
	KindACLRule             api.Kind = "ACLRule"
	KindDNSPolicy           api.Kind = "DNSPolicy"
	KindTrafficMatchingList api.Kind = "TrafficMatchingList"
	KindTrafficRule         api.Kind = "TrafficRule"
	KindTrafficRoute        api.Kind = "TrafficRoute"
	KindPortProfile         api.Kind = "PortProfile"
	KindPortForward         api.Kind = "PortForward"
	KindStaticRoute         api.Kind = "StaticRoute"
	KindInternet            api.Kind = "Internet"
	KindVPNServer           api.Kind = "VPNServer"
	KindVPNClient           api.Kind = "VPNClient"
	KindSiteToSiteVPN       api.Kind = "SiteToSiteVPN"
	KindRadiusProfile       api.Kind = "RadiusProfile"
	KindDynamicDNS          api.Kind = "DynamicDNS"
	KindVoucher             api.Kind = "Voucher"
	KindContentFilter       api.Kind = "ContentFilter"
	KindQoSRule             api.Kind = "QoSRule"
	KindKnownClient         api.Kind = "KnownClient"
	KindDevice              api.Kind = "Device"
	KindSetting             api.Kind = "Setting"
)

// Registry is an immutable, ordered catalog of kinds. Its zero value is empty;
// Builtin returns the catalog unifi-cli ships with.
type Registry struct {
	descriptors []Descriptor
}

// NewRegistry returns a registry holding descriptors in the given order.
func NewRegistry(descriptors ...Descriptor) Registry {
	return Registry{descriptors: slices.Clone(descriptors)}
}

// All returns every descriptor in catalog order.
func (registry Registry) All() []Descriptor {
	return slices.Clone(registry.descriptors)
}

// Lookup finds a descriptor by any name a kind goes by, ignoring case: its
// kind ("WifiBroadcast"), its plural slug ("wifi-broadcasts"), its singular,
// and its command, with spaces or dashes ("firewall policies",
// "firewall-policies").
func (registry Registry) Lookup(name string) (Descriptor, bool) {
	wanted := strings.TrimSpace(name)

	for _, descriptor := range registry.descriptors {
		if strings.EqualFold(string(descriptor.Kind), wanted) ||
			strings.EqualFold(descriptor.Plural, wanted) ||
			strings.EqualFold(descriptor.Singular, wanted) {
			return descriptor, true
		}
	}

	// Commands come second: "routes" is a command of one kind and could be
	// read as part of another's plural, and the names above are the more
	// specific ones.
	for _, descriptor := range registry.descriptors {
		// A command is the same name with spaces or dashes between its
		// words: "port forwards", "port-forwards", "firewall-policies".
		if descriptor.Command != "" && dashed(descriptor.Command) == dashed(wanted) {
			return descriptor, true
		}
	}

	// Last, the other names of the commands: "wan", "ssids", "pf".
	for _, descriptor := range registry.descriptors {
		if slices.ContainsFunc(descriptor.Aliases, func(alias string) bool { return dashed(alias) == dashed(wanted) }) {
			return descriptor, true
		}
	}

	return Descriptor{}, false
}

// KindNetworkConf is the lookup kind behind references into the internal
// API's network configuration: LANs, WANs and VPNs alike. It is not part of
// any catalog, so it has no command and is never exported or applied; it
// only resolves the identifiers other kinds hold to names.
const KindNetworkConf api.Kind = "NetworkConf"

// NetworkConf returns the descriptor of KindNetworkConf.
func NetworkConf() Descriptor {
	return Descriptor{
		Kind: KindNetworkConf, Plural: "network-configurations", Singular: "network configuration",
		Description: "Every network the internal API knows: LANs, WANs and VPNs",
		Family:      FamilyLegacy, Path: "rest/networkconf", IDField: "_id", NameField: "name",
		ReadOnly: true,
	}
}

// Reference finds the descriptor of a kind that other kinds refer to: a
// kind of the catalog, or a lookup kind such as KindNetworkConf.
func (registry Registry) Reference(kind api.Kind) (Descriptor, bool) {
	if descriptor, known := registry.Lookup(string(kind)); known {
		return descriptor, true
	}

	if kind == KindNetworkConf {
		return NetworkConf(), true
	}

	return Descriptor{}, false
}

// dashed folds a name for comparison: lower case, with dashes for spaces.
func dashed(name string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), " ", "-")
}

// Names returns the names kinds are asked for by, in catalog order: the
// command that manages each kind, with dashes for spaces.
func (registry Registry) Names() []string {
	names := make([]string, 0, len(registry.descriptors))
	for _, descriptor := range registry.descriptors {
		names = append(names, descriptor.Slug())
	}

	return names
}

// Kinds returns the kind names in catalog order.
func (registry Registry) Kinds() []string {
	kinds := make([]string, 0, len(registry.descriptors))
	for _, descriptor := range registry.descriptors {
		kinds = append(kinds, string(descriptor.Kind))
	}

	return kinds
}

// Builtin returns the catalog of kinds unifi-cli ships with. Kinds served by
// the official integration API come first; apply creates objects in this
// order so that references (a WiFi broadcast's network, a policy's zones)
// resolve.
func Builtin() Registry {
	integrationReadOnly := []string{"id", "metadata"}
	legacyReadOnly := []string{"_id", "site_id", "attr_hidden_id", "attr_no_delete", "attr_no_edit", "external_id"}

	return NewRegistry(
		Descriptor{
			Kind: KindNetwork, Plural: "networks", Singular: "network",
			Aliases:     []string{"network", "vlans", "vlan"},
			Fields:      []string{"enabled", "vlanId", "management", "default", "zoneId", "isolationEnabled", "internetAccessEnabled", "mdnsForwardingEnabled", "cellularBackupEnabled", "ipv4Configuration", "ipv6Configuration", "dhcpGuarding"},
			Labels:      map[string]string{"GATEWAY": "Gateway", "SWITCH": "Switch", "UNMANAGED": "Unmanaged", "SERVER": "Server", "RELAY": "Relay", "NONE": "None"},
			Command:     "networks",
			Description: "Networks and VLANs",
			Family:      FamilyIntegration, Path: "networks", IDField: "id", NameField: "name",
			ReadOnlyFields: integrationReadOnly,
			Columns: []Column{
				{Header: "VLAN", Path: "vlanId"},
				{Header: "Management", Path: "management"},
				{Header: "Subnet", Path: "ipv4Configuration.hostIpAddress", Join: "ipv4Configuration.prefixLength", Separator: "/", Alternates: []string{"ipv4Configuration.subnet"}},
				{Header: "Enabled", Path: "enabled"},
				{Header: "DHCP", Path: "ipv4Configuration.dhcpConfiguration.mode", Wide: true},
				{Header: "DHCP Range", Path: "ipv4Configuration.dhcpConfiguration.ipAddressRange.start", Join: "ipv4Configuration.dhcpConfiguration.ipAddressRange.stop", Separator: " - ", Wide: true},
				{Header: "Isolation", Path: "isolationEnabled", Wide: true},
				{Header: "Internet", Path: "internetAccessEnabled", Wide: true},
				{Header: "Zone", Path: "zoneId", Reference: KindFirewallZone, Wide: true},
			},
		},
		Descriptor{
			Kind: KindWifiBroadcast, Plural: "wifi-broadcasts", Singular: "WiFi network",
			Aliases: []string{"wlan", "ssids", "ssid"},
			Fields:  []string{"type", "enabled", "network", "securityConfiguration", "hotspotConfiguration", "broadcastingFrequenciesGHz", "broadcastingDeviceFilter", "hideName", "clientIsolationEnabled", "bandSteeringEnabled", "multicastToUnicastConversionEnabled", "uapsdEnabled"},
			Required: []Requirement{{
				Path: "securityConfiguration.passphrase", Label: "WiFi passphrase",
				WhenPath: "securityConfiguration.type", WhenSuffix: "_PERSONAL", MinLength: 8, MaxLength: 63,
			}},
			Labels:      map[string]string{"OPTIONAL": "Optional", "REQUIRED": "Required", "DISABLED": "Disabled", "ALL": "All", "CAPTIVE_PORTAL": "Captive portal", "STANDARD": "Standard", "IOT_OPTIMIZED": "IoT optimized", "OPEN": "Open", "WPA2_PERSONAL": "WPA2 Personal", "WPA3_PERSONAL": "WPA3 Personal", "WPA2_WPA3_PERSONAL": "WPA2/WPA3 Personal", "WPA2_ENTERPRISE": "WPA2 Enterprise", "WPA3_ENTERPRISE": "WPA3 Enterprise", "NATIVE": "Native", "SPECIFIC": "Specific"},
			Command:     "wifi",
			Description: "WiFi networks (SSIDs)",
			Family:      FamilyIntegration, Path: "wifi/broadcasts", IDField: "id", NameField: "name",
			ReadOnlyFields: integrationReadOnly,
			Columns: []Column{
				{Header: "Type", Path: "type"},
				{Header: "Security", Path: "securityConfiguration.type"},
				{Header: "Network", Path: "network.networkId", Alternates: []string{"network.type"}, Reference: KindNetwork},
				{Header: "Enabled", Path: "enabled"},
				{Header: "Hidden", Path: "hideName", Wide: true},
				{Header: "Client Isolation", Path: "clientIsolationEnabled", Wide: true},
			},
		},
		Descriptor{
			Kind: KindFirewallZone, Plural: "firewall-zones", Singular: "firewall zone",
			Aliases:     []string{"firewall zone", "fw zones", "fw zone"},
			Labels:      map[string]string{"USER_DEFINED": "User defined", "SYSTEM_DEFINED": "System defined"},
			Command:     "firewall zones",
			Description: "Firewall zones",
			Family:      FamilyIntegration, Path: "firewall/zones", IDField: "id", NameField: "name",
			ReadOnlyFields: integrationReadOnly,
			Columns: []Column{
				{Header: "Networks", Path: "networkIds", Reference: KindNetwork},
				{Header: "Origin", Path: "metadata.origin", Wide: true},
			},
		},
		Descriptor{
			Kind: KindFirewallPolicy, Plural: "firewall-policies", Singular: "firewall policy",
			Aliases:     []string{"firewall policy", "firewall rules", "fw policies", "fw policy", "fw rules"},
			Fields:      []string{"enabled", "description", "action", "source", "destination", "ipProtocolScope", "loggingEnabled", "reportFlowEnabled", "schedule", "connectionStateFilter", "ipsecFilter"},
			Labels:      map[string]string{"ALLOW": "Allow", "BLOCK": "Block", "REJECT": "Reject", "IPV4_AND_IPV6": "IPv4 and IPv6", "IPV4": "IPv4", "IPV6": "IPv6"},
			Command:     "firewall policies",
			Description: "Zone-based firewall policies",
			Family:      FamilyIntegration, Path: "firewall/policies", IDField: "id", NameField: "name",
			ReadOnlyFields: append(slices.Clone(integrationReadOnly), "index"),
			KeyFields:      []string{"source.zoneId", "destination.zoneId"},
			Columns: []Column{
				{Header: "Action", Path: "action.type"},
				{Header: "Source", Path: "source.zoneId", Reference: KindFirewallZone},
				{Header: "Destination", Path: "destination.zoneId", Reference: KindFirewallZone},
				{Header: "Enabled", Path: "enabled"},
				{Header: "Logging", Path: "loggingEnabled", Wide: true},
			},
		},
		Descriptor{
			Kind: KindACLRule, Plural: "acl-rules", Singular: "ACL rule",
			Aliases:     []string{"acl"},
			Labels:      map[string]string{"IPV4": "IPv4", "MAC": "MAC", "ALLOW": "Allow", "BLOCK": "Block"},
			Command:     "acls",
			Description: "Switch ACL rules",
			Family:      FamilyIntegration, Path: "acl-rules", IDField: "id", NameField: "name",
			ReadOnlyFields: append(slices.Clone(integrationReadOnly), "index"),
			Columns: []Column{
				{Header: "Type", Path: "type"},
				{Header: "Action", Path: "action"},
				{Header: "Enabled", Path: "enabled"},
			},
		},
		Descriptor{
			Kind: KindDNSPolicy, Plural: "dns-policies", Singular: "DNS policy",
			Aliases:     []string{"dns-records"},
			Labels:      map[string]string{"A_RECORD": "A", "AAAA_RECORD": "AAAA", "CNAME_RECORD": "CNAME", "MX_RECORD": "MX", "TXT_RECORD": "TXT", "SRV_RECORD": "SRV", "FORWARD_DOMAIN": "Forward domain"},
			Command:     "dns",
			Description: "Local DNS records and DNS policies",
			Family:      FamilyIntegration, Path: "dns/policies", IDField: "id", NameField: "domain",
			ReadOnlyFields: integrationReadOnly,
			KeyFields:      []string{"type"},
			Fields:         []string{"enabled", "ipv4Address", "ipv6Address", "targetDomain", "ipAddress", "ttlSeconds", "mailServerDomain", "priority", "text"},
			Columns: []Column{
				{Header: "Type", Path: "type"},
				{Header: "Value", Path: "ipv4Address", Alternates: []string{"ipv6Address", "targetDomain", "ipAddress"}},
				{Header: "TTL", Path: "ttlSeconds"},
				{Header: "Enabled", Path: "enabled"},
			},
		},
		Descriptor{
			Kind: KindTrafficMatchingList, Plural: "matching-lists", Singular: "traffic matching list",
			Aliases:     []string{"traffic list", "traffic matching-lists"},
			Labels:      map[string]string{"PORTS": "Ports", "IPV4_ADDRESSES": "IPv4 addresses", "IPV6_ADDRESSES": "IPv6 addresses"},
			Command:     "traffic lists",
			Description: "Port and IP address lists used by firewall policies",
			Family:      FamilyIntegration, Path: "traffic-matching-lists", IDField: "id", NameField: "name",
			ReadOnlyFields: integrationReadOnly,
			Columns: []Column{
				{Header: "Type", Path: "type"},
				{Header: "Items", Path: "items"},
			},
		},
		Descriptor{
			Kind: KindVoucher, Plural: "vouchers", Singular: "voucher",
			Aliases:     []string{"voucher"},
			Fields:      []string{"timeLimitMinutes", "authorizedGuestLimit", "dataUsageLimitMBytes", "rxRateLimitKbps", "txRateLimitKbps"},
			Command:     "vouchers",
			Description: "Hotspot vouchers",
			Family:      FamilyIntegration, Path: "hotspot/vouchers", IDField: "id", NameField: "name",
			Ephemeral:      true,
			ReadOnlyFields: []string{"id", "createdAt", "code", "authorizedGuestCount", "activatedAt", "expiresAt", "expired"},
			Columns: []Column{
				{Header: "Code", Path: "code", Format: FormatCode},
				{Header: "Duration", Path: "timeLimitMinutes", Format: FormatMinutes},
				{Header: "Guests", Path: "authorizedGuestLimit"},
				{Header: "Expired", Path: "expired", Inverted: true},
			},
		},
		Descriptor{
			Kind: KindFirewallGroup, Plural: "firewall-groups", Singular: "firewall group",
			Aliases:     []string{"firewall group", "fw groups", "fw group"},
			Labels:      map[string]string{"address-group": "Address group", "ipv6-address-group": "IPv6 address group", "port-group": "Port group"},
			Command:     "firewall groups",
			Description: "Legacy firewall address and port groups",
			Family:      FamilyLegacy, Path: "rest/firewallgroup", IDField: "_id", NameField: "name",
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Type", Path: "group_type"},
				{Header: "Members", Path: "group_members"},
			},
		},
		Descriptor{
			Kind: KindPortProfile, Plural: "port-profiles", Singular: "port profile",
			Aliases:     []string{"port-profile"},
			Fields:      []string{"forward", "native_networkconf_id", "poe_mode", "op_mode", "autoneg", "isolation", "stp_port_mode", "lldpmed_enabled", "port_security_enabled", "tagged_vlan_mgmt", "excluded_networkconf_ids"},
			Labels:      map[string]string{"all": "All", "native": "Native", "customize": "Custom", "disabled": "Disabled", "pasv24": "24v"},
			Command:     "port-profiles",
			Description: "Switch port profiles",
			Family:      FamilyLegacy, Path: "rest/portconf", IDField: "_id", NameField: "name",
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Forward", Path: "forward"},
				{Header: "PoE", Path: "poe_mode"},
				{Header: "Native Network", Path: "native_networkconf_id", Reference: KindNetworkConf, Wide: true},
				{Header: "Isolation", Path: "isolation", Wide: true},
			},
		},
		Descriptor{
			Kind: KindPortForward, Plural: "port-forwards", Singular: "port forward",
			Aliases:     []string{"pf", "port-forward"},
			Fields:      []string{"enabled", "proto", "src", "dst_port", "fwd", "fwd_port", "pfwd_interface", "log"},
			Labels:      map[string]string{"tcp": "TCP", "udp": "UDP", "tcp_udp": "TCP/UDP"},
			Command:     "port-forwards",
			Description: "Port forwarding rules",
			Family:      FamilyLegacy, Path: "rest/portforward", IDField: "_id", NameField: "name",
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Protocol", Path: "proto"},
				{Header: "WAN Port", Path: "dst_port"},
				{Header: "Forward To", Path: "fwd"},
				{Header: "Port", Path: "fwd_port"},
				{Header: "Enabled", Path: "enabled"},
			},
		},
		Descriptor{
			Kind: KindStaticRoute, Plural: "static-routes", Singular: "static route",
			Aliases:     []string{"route"},
			Fields:      []string{"enabled", "type", "static-route_network", "static-route_type", "static-route_nexthop", "static-route_distance", "static-route_interface"},
			Command:     "routes",
			Description: "Static routes",
			Family:      FamilyLegacy, Path: "rest/routing", IDField: "_id", NameField: "name",
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Destination", Path: "static-route_network"},
				{Header: "Next Hop", Path: "static-route_nexthop"},
				{Header: "Distance", Path: "static-route_distance"},
				{Header: "Enabled", Path: "enabled"},
			},
		},
		Descriptor{
			Kind: KindInternet, Plural: "internet-connections", Singular: "internet connection",
			Aliases:     []string{"wan"},
			Labels:      map[string]string{"dhcp": "DHCP", "static": "Static", "pppoe": "PPPoE", "failover-only": "Failover only", "weighted": "Weighted"},
			Command:     "internet",
			Description: "Internet (WAN) connections",
			Family:      FamilyLegacy, Path: "rest/networkconf", IDField: "_id", NameField: "name",
			Filter:         map[string]string{"purpose": "wan"},
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Type", Path: "wan_type"},
				{Header: "Group", Path: "wan_networkgroup"},
				{Header: "DNS", Path: "wan_dns1", Wide: true},
				{Header: "Load Balance", Path: "wan_load_balance_type", Wide: true},
			},
		},
		Descriptor{
			Kind: KindVPNServer, Plural: "vpn-servers", Singular: "VPN server",
			Aliases:     []string{"vpn server"},
			Labels:      map[string]string{"wireguard-server": "WireGuard server", "openvpn-server": "OpenVPN server", "l2tp-server": "L2TP server"},
			Command:     "vpn servers",
			Description: "VPN servers (WireGuard, OpenVPN, L2TP)",
			Family:      FamilyLegacy, Path: "rest/networkconf", IDField: "_id", NameField: "name",
			Filter:         map[string]string{"purpose": "remote-user-vpn"},
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Type", Path: "vpn_type"},
				{Header: "Subnet", Path: "ip_subnet"},
				{Header: "Port", Path: "local_port"},
				{Header: "Enabled", Path: "enabled"},
			},
		},
		Descriptor{
			Kind: KindVPNClient, Plural: "vpn-clients", Singular: "VPN client",
			Aliases:     []string{"vpn client"},
			Labels:      map[string]string{"wireguard-client": "WireGuard client", "openvpn-client": "OpenVPN client"},
			Command:     "vpn clients",
			Description: "VPN client tunnels",
			Family:      FamilyLegacy, Path: "rest/networkconf", IDField: "_id", NameField: "name",
			Filter:         map[string]string{"purpose": "vpn-client"},
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Type", Path: "vpn_type"},
				{Header: "Enabled", Path: "enabled"},
			},
		},
		Descriptor{
			Kind: KindSiteToSiteVPN, Plural: "site-to-site-vpns", Singular: "site-to-site VPN",
			Aliases:     []string{"vpn s2s", "vpn site-vpn"},
			Labels:      map[string]string{"ipsec-vpn": "IPsec", "openvpn-vpn": "OpenVPN"},
			Command:     "vpn site-to-site",
			Description: "Site-to-site VPN tunnels",
			Family:      FamilyLegacy, Path: "rest/networkconf", IDField: "_id", NameField: "name",
			Filter:         map[string]string{"purpose": "site-vpn"},
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Type", Path: "vpn_type"},
				{Header: "Peer", Path: "ipsec_peer_ip"},
				{Header: "Enabled", Path: "enabled"},
			},
		},
		Descriptor{
			Kind: KindRadiusProfile, Plural: "radius-profiles", Singular: "RADIUS profile",
			Command:     "radius",
			Description: "RADIUS profiles",
			Family:      FamilyLegacy, Path: "rest/radiusprofile", IDField: "_id", NameField: "name",
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Auth Servers", Path: "auth_servers"},
				{Header: "VLAN", Path: "vlan_enabled", Wide: true},
			},
		},
		Descriptor{
			Kind: KindDynamicDNS, Plural: "dynamic-dns", Singular: "dynamic DNS entry",
			Command:     "ddns",
			Description: "Dynamic DNS",
			Family:      FamilyLegacy, Path: "rest/dynamicdns", IDField: "_id", NameField: "host_name",
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Service", Path: "service"},
				{Header: "Interface", Path: "interface"},
			},
		},
		Descriptor{
			Kind: KindTrafficRule, Plural: "traffic-rules", Singular: "traffic rule",
			Aliases:     []string{"traffic rule"},
			Labels:      map[string]string{"BLOCK": "Block", "ALLOW": "Allow", "INTERNET": "Internet", "APP": "App", "APP_CATEGORY": "App category", "DOMAIN": "Domain", "IP": "IP address", "REGION": "Region", "LOCAL_NETWORK": "Local network"},
			Command:     "traffic rules",
			Description: "Policy engine traffic rules",
			Family:      FamilyV2, Path: "trafficrules", IDField: "_id", NameField: "description",
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Action", Path: "action"},
				{Header: "Matching", Path: "matching_target"},
				{Header: "Enabled", Path: "enabled"},
			},
		},
		Descriptor{
			Kind: KindTrafficRoute, Plural: "traffic-routes", Singular: "traffic route",
			Labels:      map[string]string{"INTERNET": "Internet", "DOMAIN": "Domain", "IP": "IP address", "REGION": "Region"},
			Command:     "traffic routes",
			Aliases:     []string{"traffic route"},
			Description: "Policy engine traffic routes",
			Family:      FamilyV2, Path: "trafficroutes", IDField: "_id", NameField: "description",
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Matching", Path: "matching_target"},
				{Header: "Interface", Path: "network_id", Reference: KindNetworkConf},
				{Header: "Enabled", Path: "enabled"},
			},
		},
		Descriptor{
			Kind: KindContentFilter, Plural: "content-filters", Singular: "content filter",
			Aliases:     []string{"content-filter", "content-filtering"},
			Fields:      []string{"enabled", "categories", "network_ids", "client_macs", "allow_list", "block_list", "safe_search", "schedule"},
			Labels:      map[string]string{"ALWAYS": "Always", "EVERY_DAY": "Every day", "EVERY_WEEK": "Every week"},
			Command:     "content-filters",
			Description: "Content filters: blocked categories, sites and ads per network or client",
			Family:      FamilyV2, Path: "content-filtering", IDField: "_id", NameField: "name",
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Categories", Path: "categories"},
				{Header: "Networks", Path: "network_ids", Reference: KindNetworkConf},
				{Header: "Schedule", Path: "schedule.mode", Wide: true},
				{Header: "Enabled", Path: "enabled"},
			},
		},
		Descriptor{
			Kind: KindQoSRule, Plural: "qos-rules", Singular: "QoS rule",
			Aliases:     []string{"traffic qos-rule"},
			Fields:      []string{"enabled", "index", "objective", "source", "destination", "schedule", "download_burst", "upload_burst", "download_limit_kbps", "upload_limit_kbps", "wan_or_vpn_network"},
			Labels:      map[string]string{"PRIORITIZE": "Prioritize", "LIMIT": "Limit", "PRIORITIZE_AND_LIMIT": "Prioritize and limit", "APP_CATEGORY": "App category", "APP": "App", "ANY": "Any", "ALWAYS": "Always", "EVERY_DAY": "Every day", "EVERY_WEEK": "Every week"},
			Command:     "traffic qos",
			Description: "Policy engine QoS rules",
			Family:      FamilyV2, Path: "qos-rules", IDField: "_id", NameField: "name",
			ReadOnlyFields: legacyReadOnly,
			Columns: []Column{
				{Header: "Objective", Path: "objective"},
				{Header: "Source", Path: "source.matching_target", Wide: true},
				{Header: "Destination", Path: "destination.matching_target"},
				{Header: "Schedule", Path: "schedule.mode"},
				{Header: "Enabled", Path: "enabled"},
			},
		},
		Descriptor{
			Kind: KindKnownClient, Plural: "known-clients", Singular: "known client",
			Aliases:     []string{"known-client"},
			Fields:      []string{"name", "fixed_ip", "use_fixedip", "note", "noted", "blocked"},
			Command:     "known-clients",
			Description: "Client records: aliases, fixed IPs and notes",
			Family:      FamilyLegacy, Path: "rest/user", IDField: "_id", NameField: "mac",
			ReadOnlyFields: append(slices.Clone(legacyReadOnly), "first_seen", "last_seen", "oui", "is_guest", "is_wired", "disconnect_timestamp",
				// Observed state the controller rewrites as the client moves;
				// keeping it out of manifests keeps exports stable.
				"hostname", "confidence", "dev_cat", "dev_family", "dev_id", "dev_vendor", "os_class", "os_name",
				"fingerprint_engine_version", "fingerprint_source", "last_1x_identity", "last_connection_network_id",
				"last_connection_network_name", "last_ip", "last_ipv6", "last_radio", "last_uplink_mac",
				"last_uplink_name", "last_uplink_remote_port", "wlanconf_id"),
			Columns: []Column{
				{Header: "Alias", Path: "name"},
				{Header: "Fixed IP", Path: "fixed_ip"},
				{Header: "Blocked", Path: "blocked", Inverted: true},
				{Header: "Note", Path: "note", Wide: true},
			},
		},
		Descriptor{
			Kind: KindDevice, Plural: "devices", Singular: "device",
			Aliases:     []string{"device"},
			Command:     "devices",
			Description: "Device configuration: IP settings, ports, radios, LEDs and cellular backup",
			Family:      FamilyLegacy, Path: "rest/device", ListPath: "stat/device", IDField: "_id", NameField: "name",
			Filter:         map[string]string{"adopted": "true"},
			ReadOnlyFields: legacyReadOnly,
			UpdateOnly:     true,
			Configurable: []string{
				"name", "config_network", "mgmt_network_id", "port_overrides", "radio_table", "mbb_overrides", "outlet_overrides",
				"led_override", "led_override_color", "led_override_color_brightness", "snmp_contact", "snmp_location",
				"jumboframe_enabled", "flowctrl_enabled", "stp_version", "stp_priority",
			},
			Fields: []string{
				"config_network", "mgmt_network_id", "port_overrides", "radio_table", "mbb_overrides", "outlet_overrides",
				"led_override", "led_override_color", "led_override_color_brightness", "snmp_contact", "snmp_location",
				"jumboframe_enabled", "flowctrl_enabled", "stp_version", "stp_priority",
			},
			KeyedLists: map[string]string{"port_overrides": "port_idx", "radio_table": "radio", "outlet_overrides": "index"},
			Columns: []Column{
				{Header: "IP Settings", Path: "config_network.type"},
				{Header: "IP Address", Path: "config_network.ip"},
			},
		},
		Descriptor{
			Kind: KindSetting, Plural: "settings", Singular: "setting",
			Aliases:     []string{"setting"},
			Command:     "settings",
			Description: "Controller and site settings (management, updates, CyberSecure, high availability, ...)",
			Family:      FamilyLegacy, Path: "rest/setting", IDField: "_id", NameField: "key",
			ReadOnlyFields: legacyReadOnly,
			Singleton:      true,
			Columns:        []Column{},
		},
	)
}
