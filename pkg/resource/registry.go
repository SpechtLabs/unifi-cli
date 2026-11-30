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
	KindKnownClient         api.Kind = "KnownClient"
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

// Lookup finds a descriptor by kind, plural or singular, ignoring case.
func (registry Registry) Lookup(name string) (Descriptor, bool) {
	for _, descriptor := range registry.descriptors {
		if strings.EqualFold(string(descriptor.Kind), name) ||
			strings.EqualFold(descriptor.Plural, name) ||
			strings.EqualFold(descriptor.Singular, name) {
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
			Command:     "dns",
			Description: "Local DNS records and DNS policies",
			Family:      FamilyIntegration, Path: "dns/policies", IDField: "id", NameField: "domain",
			ReadOnlyFields: integrationReadOnly,
			KeyFields:      []string{"type"},
			Columns: []Column{
				{Header: "Type", Path: "type"},
				{Header: "Value", Path: "ipv4Address", Alternates: []string{"ipv6Address", "targetDomain", "ipAddress"}},
				{Header: "TTL", Path: "ttlSeconds"},
				{Header: "Enabled", Path: "enabled"},
			},
		},
		Descriptor{
			Kind: KindTrafficMatchingList, Plural: "matching-lists", Singular: "traffic matching list",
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
			Command:     "vouchers",
			Description: "Hotspot vouchers",
			Family:      FamilyIntegration, Path: "hotspot/vouchers", IDField: "id", NameField: "name",
			Ephemeral:      true,
			ReadOnlyFields: []string{"id", "createdAt", "code", "authorizedGuestCount", "activatedAt", "expiresAt", "expired"},
			Columns: []Column{
				{Header: "Code", Path: "code"},
				{Header: "Minutes", Path: "timeLimitMinutes"},
				{Header: "Guests", Path: "authorizedGuestLimit"},
				{Header: "Expired", Path: "expired", Inverted: true},
			},
		},
		Descriptor{
			Kind: KindFirewallGroup, Plural: "firewall-groups", Singular: "firewall group",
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
			Command:     "traffic routes",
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
			Kind: KindKnownClient, Plural: "known-clients", Singular: "known client",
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
			Kind: KindSetting, Plural: "settings", Singular: "setting",
			Command:     "settings",
			Description: "Controller and site settings (management, updates, CyberSecure, high availability, ...)",
			Family:      FamilyLegacy, Path: "rest/setting", IDField: "_id", NameField: "key",
			ReadOnlyFields: legacyReadOnly,
			Singleton:      true,
			Columns:        []Column{},
		},
	)
}
