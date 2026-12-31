package mockcontroller

import (
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// Collection paths of the official API.
const (
	pathNetworks      = "networks"
	pathWifi          = "wifi/broadcasts"
	pathZones         = "firewall/zones"
	pathPolicies      = "firewall/policies"
	pathACLRules      = "acl-rules"
	pathDNSPolicies   = "dns/policies"
	pathMatchingLists = "traffic-matching-lists"
)

// Names of the firewall zones.
const (
	zoneInternal = "Internal"
	zoneExternal = "External"
	zoneGateway  = "Gateway"
	zoneVPN      = "VPN"
	zoneHotspot  = "Hotspot"
	zoneDMZ      = "DMZ"
	zoneIoT      = "IoT"
	zoneServers  = "Servers"
)

// network describes one LAN for both the official and the internal API.
type network struct {
	name      string
	vlan      int
	prefix    string
	purpose   string
	isolated  bool
	system    bool
	zone      string
	domain    string
	leaseTime int
}

func seedDefaultConfig(site *site, now time.Time) {
	seedNetworks(site, []network{
		{name: netDefault, zone: zoneInternal, vlan: 1, prefix: "192.168.1", purpose: "corporate", system: true, domain: "home.arpa", leaseTime: 86400},
		{name: netTrusted, zone: zoneInternal, vlan: 10, prefix: "192.168.10", purpose: "corporate", domain: "home.arpa", leaseTime: 86400},
		{name: netIoT, zone: zoneIoT, vlan: 20, prefix: "192.168.20", purpose: "corporate", isolated: true, domain: "iot.home.arpa", leaseTime: 43200},
		{name: netGuest, zone: zoneHotspot, vlan: 30, prefix: "192.168.30", purpose: "guest", isolated: true, domain: "guest.home.arpa", leaseTime: 7200},
		{name: netServers, zone: zoneServers, vlan: 40, prefix: "192.168.40", purpose: "corporate", domain: "srv.home.arpa", leaseTime: 86400},
		{name: netManagement, zone: zoneInternal, vlan: 99, prefix: "192.168.99", purpose: "corporate", domain: "mgmt.home.arpa", leaseTime: 86400},
	})
	seedDefaultWifi(site)
	seedDefaultFirewall(site)
	seedDefaultDNS(site)
	seedDefaultVouchers(site, now)
	seedDefaultLegacy(site)
	seedDefaultVPN(site)
	seedDefaultPolicyEngine(site)
	seedSettings(site, "DE", "Europe/Berlin")
}

// seedNetworks stores each network in the official and the internal API.
func seedNetworks(site *site, networks []network) {
	for _, entry := range networks {
		official := object{
			"name": entry.name, "management": "GATEWAY", "enabled": true, "vlanId": entry.vlan, "default": entry.system,
			"isolationEnabled": entry.isolated, "internetAccessEnabled": true, "mdnsForwardingEnabled": !entry.isolated,
			"cellularBackupEnabled": entry.purpose != "guest",
			"zoneId":                site.uuid(pathZones, entry.zone),
			"ipv4Configuration": object{
				"autoScaleEnabled": false, "hostIpAddress": entry.prefix + ".1", "prefixLength": 24,
				"dhcpConfiguration": object{
					"mode":                         "SERVER",
					"ipAddressRange":               object{"start": entry.prefix + ".100", "stop": entry.prefix + ".254"},
					"leaseTimeSeconds":             entry.leaseTime,
					"domainName":                   entry.domain,
					"pingConflictDetectionEnabled": true,
				},
			},
		}
		if entry.system {
			systemDefined(official)
		}

		site.seed(resource.FamilyIntegration, pathNetworks, "name", official)

		internal := object{
			"name": entry.name, "purpose": entry.purpose, "enabled": true, "vlan_enabled": entry.vlan != 1,
			"ip_subnet": entry.prefix + ".1/24", "networkgroup": "LAN", "domain_name": entry.domain,
			"dhcpd_enabled": true, "dhcpd_start": entry.prefix + ".100", "dhcpd_stop": entry.prefix + ".254",
			"dhcpd_leasetime": entry.leaseTime, "network_isolation_enabled": entry.isolated,
			"internet_access_enabled": true, "mdns_enabled": !entry.isolated, "igmp_snooping": true,
		}
		if entry.vlan != 1 {
			internal["vlan"] = entry.vlan
		}

		if entry.system {
			internal["attr_no_delete"] = true
			internal["attr_hidden_id"] = "LAN"
		}

		site.seed(resource.FamilyLegacy, pathNetworkConf, "name", internal)
	}
}

// The secrets of the demo configuration. They are obviously fake, and they
// are there so that redaction has something to redact on stock demo data:
// every one of them reads <redacted> unless --show-secrets asks for it.
const (
	demoWifiPassphrase = "demo-wifi-passphrase"
	demoRADIUSSecret   = "demo-radius-secret"
	demoDDNSPassword   = "demo-ddns-password"
	demoWireGuardKey   = "demo-wireguard-private-key"
)

func seedDefaultWifi(site *site) {
	site.seed(resource.FamilyIntegration, pathWifi, "name",
		object{
			"name": ssidMain, "type": "STANDARD", "enabled": true,
			"network":                    object{"type": "SPECIFIC", "networkId": site.uuid(pathNetworks, netTrusted)},
			"securityConfiguration":      object{"type": "WPA3_PERSONAL", "passphrase": demoWifiPassphrase, "pmfMode": "REQUIRED", "fastRoamingEnabled": true},
			"broadcastingFrequenciesGHz": []any{2.4, 5, 6}, "hideName": false, "clientIsolationEnabled": false,
			"bandSteeringEnabled": true, "multicastToUnicastConversionEnabled": true, "uapsdEnabled": true,
			"broadcastingDeviceFilter": object{"type": "ALL"},
		},
		object{
			"name": ssidIoT, "type": "STANDARD", "enabled": true,
			"network":                    object{"type": "SPECIFIC", "networkId": site.uuid(pathNetworks, netIoT)},
			"securityConfiguration":      object{"type": "WPA2_PERSONAL", "passphrase": "demo-iot-passphrase", "pmfMode": "OPTIONAL", "fastRoamingEnabled": false},
			"broadcastingFrequenciesGHz": []any{2.4}, "hideName": false, "clientIsolationEnabled": false,
			"bandSteeringEnabled": false, "multicastToUnicastConversionEnabled": false, "uapsdEnabled": false,
			"broadcastingDeviceFilter": object{"type": "ALL"},
		},
		object{
			"name": ssidGuest, "type": "STANDARD", "enabled": true,
			"network":                    object{"type": "SPECIFIC", "networkId": site.uuid(pathNetworks, netGuest)},
			"securityConfiguration":      object{"type": "OPEN", "pmfMode": "DISABLED", "fastRoamingEnabled": false},
			"hotspotConfiguration":       object{"type": "CAPTIVE_PORTAL"},
			"broadcastingFrequenciesGHz": []any{2.4, 5}, "hideName": false, "clientIsolationEnabled": true,
			"bandSteeringEnabled": true, "multicastToUnicastConversionEnabled": false, "uapsdEnabled": false,
			"broadcastingDeviceFilter": object{"type": "ALL"},
		},
	)
}

func seedDefaultFirewall(site *site) {
	networks := func(names ...string) []any {
		ids := make([]any, 0, len(names))
		for _, name := range names {
			ids = append(ids, site.uuid(pathNetworks, name))
		}

		return ids
	}

	site.seed(resource.FamilyIntegration, pathZones, "name",
		systemDefined(object{"name": zoneInternal, "networkIds": networks(netDefault, netTrusted, netManagement)}),
		systemDefined(object{"name": zoneExternal, "networkIds": []any{}}),
		systemDefined(object{"name": zoneGateway, "networkIds": []any{}}),
		systemDefined(object{"name": zoneVPN, "networkIds": []any{}}),
		systemDefined(object{"name": zoneHotspot, "networkIds": networks(netGuest)}),
		systemDefined(object{"name": zoneDMZ, "networkIds": []any{}}),
		object{"name": zoneIoT, "networkIds": networks(netIoT)},
		object{"name": zoneServers, "networkIds": networks(netServers)},
	)

	policy := func(index int, name, description, action, from, to string, logging bool) object {
		return object{
			"name": name, "description": description, "enabled": true, "index": index,
			"action":          object{"type": action, "allowReturnTraffic": action == "ALLOW"},
			"source":          object{"zoneId": site.uuid(pathZones, from)},
			"destination":     object{"zoneId": site.uuid(pathZones, to)},
			"ipProtocolScope": object{"ipVersion": "IPV4_AND_IPV6"},
			"loggingEnabled":  logging, "reportFlowEnabled": false,
		}
	}

	// The controller's own policies between zones all carry the same name
	// and are told apart by their zones only.
	builtin := func(index int, name, action, from, to string) object {
		return managed(policy(index, name, "", action, from, to, false))
	}

	homeAssistant := policy(10002, "Allow Home Assistant to IoT", "Home Assistant controls smart home devices.", "ALLOW", zoneServers, zoneIoT, false)
	homeAssistant["source"] = object{
		"zoneId":        site.uuid(pathZones, zoneServers),
		"trafficFilter": object{"type": "IP_ADDRESS", "ipAddressFilter": object{"type": "IP_ADDRESSES", "matchOpposite": false, "items": []any{object{"type": "IP_ADDRESS", "value": "192.168.40.20"}}}},
	}

	site.seed(resource.FamilyIntegration, pathPolicies, "name",
		policy(10000, "Allow Trusted to IoT", "Phones and laptops may reach smart home devices.", "ALLOW", zoneInternal, zoneIoT, false),
		policy(10001, "Allow Trusted to Servers", "Full access to the NAS and the lab.", "ALLOW", zoneInternal, zoneServers, false),
		homeAssistant,
		policy(10003, "Block IoT to Internal", "IoT devices never start connections into the trusted networks.", "BLOCK", zoneIoT, zoneInternal, true),
		policy(10004, "Block IoT to Servers", "IoT devices cannot reach the servers.", "BLOCK", zoneIoT, zoneServers, true),
		policy(10005, "Block Guests to Internal", "Guests only get internet access.", "BLOCK", zoneHotspot, zoneInternal, true),
		policy(10006, "Allow VPN to Servers", "Road warriors reach the NAS and Home Assistant.", "ALLOW", zoneVPN, zoneServers, false),
		policy(10007, "Reject Cameras to Internet", "Cameras stay local; recordings go to the NAS.", "REJECT", zoneIoT, zoneExternal, true),
		builtin(2147483640, "Allow All Traffic", "ALLOW", zoneInternal, zoneExternal),
		builtin(2147483641, "Allow All Traffic", "ALLOW", zoneInternal, zoneGateway),
		builtin(2147483642, "Allow All Traffic", "ALLOW", zoneGateway, zoneExternal),
		builtin(2147483643, "Block All Traffic", "BLOCK", zoneExternal, zoneInternal),
		builtin(2147483644, "Block All Traffic", "BLOCK", zoneExternal, zoneGateway),
	)

	seedDefaultACLs(site, networks)
}

// seedDefaultACLs stores the switch ACL rules and the traffic matching lists.
func seedDefaultACLs(site *site, networks func(names ...string) []any) {
	site.seed(resource.FamilyIntegration, pathACLRules, "name",
		object{
			"name": "Isolate cameras", "description": "Cameras may only talk to the NAS.", "type": "IPV4", "enabled": true,
			"action": "BLOCK", "index": 0, "protocolFilter": []any{"TCP", "UDP"},
			"sourceFilter":      object{"type": "IP_ADDRESSES_OR_SUBNETS", "ipAddressesOrSubnets": []any{"192.168.20.31", "192.168.20.32", "192.168.20.33", "192.168.20.35"}},
			"destinationFilter": object{"type": "NETWORKS", "networkIds": networks(netIoT)},
		},
		object{
			"name": "Printer only from Trusted", "description": "Keeps the printer out of reach of other VLANs at the switch.", "type": "IPV4", "enabled": true,
			"action": "ALLOW", "index": 1, "protocolFilter": []any{"TCP"},
			"sourceFilter":      object{"type": "NETWORKS", "networkIds": networks(netTrusted)},
			"destinationFilter": object{"type": "IP_ADDRESSES_OR_SUBNETS", "ipAddressesOrSubnets": []any{"192.168.10.40"}, "portFilter": []any{631, 9100}},
		},
		object{
			"name": "Block unknown lab MAC", "description": "A test device that must not use the lab ports.", "type": "MAC", "enabled": false,
			"action": "BLOCK", "index": 2,
			"sourceFilter":      object{"type": "MAC_ADDRESSES", "macAddresses": []any{"02:de:ad:be:ef:01"}},
			"destinationFilter": object{"type": "ANY"},
		},
	)

	site.seed(resource.FamilyIntegration, pathMatchingLists, "name",
		object{"name": "Web Ports", "type": "PORTS", "items": []any{
			object{"type": "PORT_NUMBER", "value": 80}, object{"type": "PORT_NUMBER", "value": 443}, object{"type": "PORT_NUMBER_RANGE", "start": 8080, "stop": 8090},
		}},
		object{"name": "Media Servers", "type": "IPV4_ADDRESSES", "items": []any{
			object{"type": "IP_ADDRESS", "value": "192.168.40.10"}, object{"type": "IP_ADDRESS", "value": "192.168.40.11"},
		}},
		object{"name": "Management Ports", "type": "PORTS", "items": []any{
			object{"type": "PORT_NUMBER", "value": 22}, object{"type": "PORT_NUMBER", "value": 8006}, object{"type": "PORT_NUMBER", "value": 8443},
		}},
	)
}

func seedDefaultDNS(site *site) {
	record := func(domain, address string) object {
		return object{"type": "A_RECORD", "enabled": true, "domain": domain, "ipv4Address": address, "ttlSeconds": 3600}
	}

	site.seed(resource.FamilyIntegration, pathDNSPolicies, "domain",
		record("nas.home.arpa", "192.168.40.10"),
		object{"type": "AAAA_RECORD", "enabled": true, "domain": "nas.home.arpa", "ipv6Address": "fd00:40::10", "ttlSeconds": 3600},
		record("home-assistant.home.arpa", "192.168.40.20"),
		record("pve1.home.arpa", "192.168.40.11"),
		record("pve2.home.arpa", "192.168.40.12"),
		record("printer.home.arpa", "192.168.10.40"),
		object{"type": "CNAME_RECORD", "enabled": true, "domain": "photos.home.arpa", "targetDomain": "nas.home.arpa", "ttlSeconds": 3600},
		object{"type": "FORWARD_DOMAIN", "enabled": true, "domain": "lake.home.arpa", "ipAddress": "192.168.50.1"},
	)
}

func seedDefaultVouchers(site *site, now time.Time) {
	voucher := func(name, code string, minutes, used int, age time.Duration) object {
		created := now.UTC().Add(-age).Truncate(time.Minute)
		entry := object{
			"name": name, "code": code, "createdAt": created.Format(time.RFC3339), "timeLimitMinutes": minutes,
			"authorizedGuestLimit": 1, "authorizedGuestCount": used, "expired": false,
		}

		if used > 0 {
			entry["activatedAt"] = created.Add(20 * time.Minute).Format(time.RFC3339)
			entry["expiresAt"] = created.Add(20*time.Minute + time.Duration(minutes)*time.Minute).Format(time.RFC3339)
			entry["expired"] = created.Add(20*time.Minute + time.Duration(minutes)*time.Minute).Before(now)
		}

		return entry
	}

	site.seed(resource.FamilyIntegration, pathVouchers, "name",
		voucher("Weekend guests 1", "4861409510", 2880, 1, 26*time.Hour),
		voucher("Weekend guests 2", "0937215648", 2880, 1, 26*time.Hour),
		voucher("Babysitter", "7720316495", 480, 0, 5*24*time.Hour),
		voucher("Craftsman", "1853097264", 240, 1, 9*24*time.Hour),
	)
}

func seedDefaultLegacy(site *site) {
	profile := func(name, forward, native, poeMode string) object {
		entry := object{
			"name": name, "forward": forward, "poe_mode": poeMode, "op_mode": "switch", "autoneg": true,
			"isolation": false, "stp_port_mode": true, "lldpmed_enabled": true, "port_security_enabled": false,
		}
		if native != "" {
			entry["native_networkconf_id"] = site.oid(pathNetworkConf, native)
		}

		return entry
	}

	all := profile(factoryProfile, "all", netDefault, "auto")
	all["attr_no_delete"] = true
	disabled := profile(profileDisabled, "disabled", "", "off")
	disabled["attr_no_delete"] = true

	site.seed(resource.FamilyLegacy, pathPortProfiles, "name",
		all,
		profile(profileTrusted, "native", netTrusted, "auto"),
		profile(profileIoT, "native", netIoT, "auto"),
		profile(profileTrunk, "all", netManagement, "auto"),
		disabled,
	)

	site.seed(resource.FamilyLegacy, "rest/firewallgroup", "name",
		object{"name": "RFC1918", "group_type": "address-group", "group_members": []any{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}},
		object{"name": "Cameras", "group_type": "address-group", "group_members": []any{"192.168.20.31", "192.168.20.32", "192.168.20.33", "192.168.20.35"}},
		object{"name": "Web Ports", "group_type": "port-group", "group_members": []any{"80", "443"}},
	)

	forward := func(name, proto, port, target, targetPort string, enabled bool) object {
		return object{
			"name": name, "enabled": enabled, "proto": proto, "src": "any", "dst_port": port,
			"fwd": target, "fwd_port": targetPort, "pfwd_interface": "wan", "log": false,
		}
	}

	site.seed(resource.FamilyLegacy, "rest/portforward", "name",
		forward("HTTPS to reverse proxy", "tcp", "443", "192.168.40.11", "443", true),
		forward("WireGuard to Proxmox lab", "udp", "51821", "192.168.40.12", "51820", true),
		forward("Minecraft", "tcp_udp", "25565", "192.168.40.30", "25565", false),
	)

	site.seed(resource.FamilyLegacy, "rest/routing", "name", object{
		"name": "Lab behind Proxmox", "enabled": true, "type": "static-route",
		"static-route_network": "10.99.0.0/24", "static-route_type": "nexthop-route",
		"static-route_nexthop": "192.168.40.11", "static-route_distance": 1,
	})

	site.seed(resource.FamilyLegacy, "rest/radiusprofile", "name", object{
		"name": "Default", "use_usg_auth_server": true, "vlan_enabled": true, "vlan_wlan_mode": "optional",
		"interim_update_enabled": false, "attr_no_delete": true,
		"auth_servers": []any{object{"ip": "192.168.1.1", "port": 1812, "x_secret": demoRADIUSSecret}},
		"acct_servers": []any{},
	})

	site.seed(resource.FamilyLegacy, "rest/dynamicdns", "host_name", object{
		"host_name": "home.example.net", "service": "cloudflare", "interface": "wan", "login": "home.example.net", "x_password": demoDDNSPassword, "server": "",
	})
}

func seedDefaultVPN(site *site) {
	site.seed(resource.FamilyLegacy, pathNetworkConf, "name",
		object{
			"name": "Nordlicht Fiber", "purpose": "wan", "enabled": true, "wan_type": "pppoe", "wan_networkgroup": "WAN",
			"wan_dns1": "9.9.9.9", "wan_dns2": "149.112.112.112", "wan_load_balance_type": "failover-only",
			"wan_load_balance_weight": 99, "wan_smartq_enabled": false, "wan_vlan_enabled": true, "wan_vlan": 7,
			"wan_provider_capabilities": object{"download_kilobits_per_second": 1000000, "upload_kilobits_per_second": 500000},
			"attr_no_delete":            true,
		},
		object{
			"name": "LTE Backup", "purpose": "wan", "enabled": true, "wan_type": "dhcp", "wan_networkgroup": "WAN2",
			"wan_dns1": "1.1.1.1", "wan_load_balance_type": "failover-only", "wan_load_balance_weight": 1,
			"wan_smartq_enabled": false, "wan_vlan_enabled": false,
			"wan_provider_capabilities": object{"download_kilobits_per_second": 50000, "upload_kilobits_per_second": 10000},
		},
		object{
			"name": "WireGuard", "purpose": "remote-user-vpn", "vpn_type": "wireguard-server", "enabled": true,
			"ip_subnet": "192.168.60.1/24", "local_port": 51820, "wireguard_interface": "wan", "dhcpd_dns_enabled": true,
			"dhcpd_dns_1": "192.168.1.1", "x_wireguard_private_key": demoWireGuardKey,
		},
		object{
			"name": "OpenVPN Legacy", "purpose": "remote-user-vpn", "vpn_type": "openvpn-server", "enabled": false,
			"ip_subnet": "192.168.61.1/24", "local_port": 1194, "openvpn_mode": "server", "openvpn_encryption_cipher": "AES_256_GCM",
		},
		object{
			"name": "Lake House", "purpose": "site-vpn", "vpn_type": "ipsec-vpn", "enabled": true,
			"ipsec_peer_ip": "198.51.100.23", "ipsec_local_ip": "203.0.113.42", "ipsec_key_exchange": "ikev2",
			"ipsec_profile": "customized", "ipsec_encryption": "aes256", "ipsec_hash": "sha256", "ipsec_dh_group": 14,
			"ipsec_pfs": true, "ipsec_dynamic_routing": false, "remote_vpn_subnets": []any{"192.168.50.0/24"},
		},
		object{
			"name": "Privacy VPN", "purpose": "vpn-client", "vpn_type": "wireguard-client", "enabled": true,
			"ip_subnet": "10.14.0.2/32", "wireguard_client_mode": "file", "wireguard_client_peer_ip": "192.0.2.77",
			"wireguard_client_peer_port": 51820,
		},
	)
}

func seedDefaultPolicyEngine(site *site) {
	site.seed(resource.FamilyV2, "trafficrules", "description",
		object{
			"description": "Block social media on IoT", "enabled": true, "action": "BLOCK", "matching_target": "APP_CATEGORY",
			"app_category_ids": []any{24}, "target_devices": []any{object{"type": "NETWORK", "network_id": site.oid(pathNetworkConf, netIoT)}},
			"schedule": object{"mode": "ALWAYS"},
		},
		object{
			"description": "Limit guest bandwidth", "enabled": true, "action": "ALLOW", "matching_target": "INTERNET",
			"target_devices":  []any{object{"type": "NETWORK", "network_id": site.oid(pathNetworkConf, netGuest)}},
			"bandwidth_limit": object{"enabled": true, "download_limit_kbps": 50000, "upload_limit_kbps": 10000},
			"schedule":        object{"mode": "ALWAYS"},
		},
		object{
			"description": "Kids bedtime", "enabled": false, "action": "BLOCK", "matching_target": "INTERNET",
			"target_devices": []any{object{"type": "CLIENT", "client_mac": macFor("Nintendo-Switch")}},
			"schedule":       object{"mode": "EVERY_DAY", "time_range_start": "21:00", "time_range_end": "06:30"},
		},
	)

	site.seed(resource.FamilyV2, "trafficroutes", "description",
		object{
			"description": "Streaming via Privacy VPN", "enabled": true, "matching_target": "DOMAIN",
			"domains":    []any{object{"domain": "streaming.example.com"}, object{"domain": "video.example.org"}},
			"network_id": site.oid(pathNetworkConf, "Privacy VPN"), "kill_switch_enabled": true,
			"target_devices": []any{object{"type": "CLIENT", "client_mac": macFor("LGwebOSTV")}},
		},
		object{
			"description": "Backups over fiber only", "enabled": true, "matching_target": "IP",
			"ip_addresses": []any{object{"ip_or_subnet": "192.0.2.0/24"}},
			"network_id":   site.oid(pathNetworkConf, "Nordlicht Fiber"), "kill_switch_enabled": false,
			"target_devices": []any{object{"type": "CLIENT", "client_mac": macFor("nas")}},
		},
	)

	site.seed(resource.FamilyV2, "content-filtering", "name",
		object{
			"name": "Ad Blocking", "enabled": true, "categories": []any{"ADVERTISEMENT"},
			"network_ids": []any{site.oid(pathNetworkConf, netDefault), site.oid(pathNetworkConf, netGuest)}, "client_macs": []any{},
			"allow_list": []any{}, "block_list": []any{}, "safe_search": []any{}, "schedule": object{"mode": "ALWAYS"},
		},
	)

	site.seed(resource.FamilyV2, "qos-rules", "name",
		object{
			"name": "Prioritize video calls", "enabled": true, "index": 10000, "objective": "PRIORITIZE",
			"source":         object{"matching_target": "ANY", "port_matching_type": "ANY"},
			"destination":    object{"matching_target": "APP_CATEGORY", "app_category_ids": []any{3}, "port_matching_type": "ANY"},
			"schedule":       object{"mode": "ALWAYS"},
			"download_burst": "OFF", "upload_burst": "OFF",
		},
	)
}

// seedSettings stores the site and controller settings, one object per key.
func seedSettings(site *site, country, timezone string) {
	site.seed(resource.FamilyLegacy, pathSettings, "key",
		object{
			"key": "mgmt", "auto_upgrade": true, "auto_upgrade_hour": 3, "advanced_feature_enabled": true,
			"led_enabled": true, "alert_enabled": true, "unifi_idp_enabled": true, "outdoor_mode_enabled": true,
			"direct_connect_enabled": false, "boot_sound": false, "debug_tools_enabled": false, "wifiman_enabled": true,
			"x_ssh_enabled": true, "x_ssh_username": "ubnt", "x_ssh_auth_password_enabled": false,
		},
		object{
			"key": "super_mgmt", "auto_upgrade": false, "auto_upgrade_hour": 3, "autobackup_enabled": true,
			"autobackup_cron_expr": "0 4 * * 1", "autobackup_max_files": 7, "autobackup_timezone": timezone,
			"backup_to_cloud_enabled": true, "data_retention_time_enabled": true, "data_retention_time_in_hours_for_5minutes_scale": 24,
			"data_retention_time_in_hours_for_hourly_scale": 720, "data_retention_time_in_hours_for_daily_scale": 2160,
			"discoverable": true, "live_chat": "super-only", "store_enabled": "super-only", "update_channel": "release",
		},
		object{
			"key": "ips", "ips_mode": "ips", "enabled_networks": []any{site.oid(pathNetworkConf, netDefault), site.oid(pathNetworkConf, netIoT), site.oid(pathNetworkConf, netGuest)},
			"enabled_categories":  []any{"emerging-malware", "emerging-exploit", "emerging-scan", "botcc", "tor", "ciarmy", "dshield"},
			"ad_blocking_enabled": true, "ad_blocking_configurations": []any{object{"network_id": site.oid(pathNetworkConf, netGuest)}},
			"dns_filtering": false, "honeypot_enabled": false, "memory_optimized": false,
			"suppression": object{"alerts": []any{}, "whitelist": []any{}},
		},
		object{"key": "auto_speedtest", "enabled": true, "cron_expr": "0 13 * * *"},
		object{"key": "connectivity", "enabled": true, "uplink_type": "gateway", "uplink_host": "1.1.1.1"},
		object{"key": "country", "code": country},
		object{"key": "locale", "timezone": timezone},
		object{"key": "ntp", "setting_preference": "manual", "ntp_server_1": "ptbtime1.ptb.de", "ntp_server_2": "pool.ntp.org", "ntp_server_3": "", "ntp_server_4": ""},
		object{
			"key": "usg", "mdns_enabled": true, "upnp_enabled": false, "upnp_nat_pmp_enabled": false, "geo_ip_filtering_enabled": true,
			"geo_ip_filtering_block": "block", "geo_ip_filtering_countries": "KP,RU", "geo_ip_filtering_traffic_direction": "both",
			"offload_accounting": true, "offload_sch": true, "tcp_timeouts": object{"established": 7440, "close": 10}, "dns_verification": object{"setting_preference": "auto"},
		},
		object{"key": "dpi", "enabled": true, "fingerprintingEnabled": true},
		object{
			"key": "guest_access", "portal_enabled": true, "auth": "voucher", "portal_customized": true, "portal_customized_title": "Welcome to Nordlicht",
			"portal_customized_tos_enabled": true, "expire": 480, "expire_number": 8, "expire_unit": 60, "redirect_enabled": false, "voucher_enabled": true,
			"template_engine": "angular", "restricted_subnet_1": "192.168.0.0/16", "restricted_subnet_2": "172.16.0.0/12", "restricted_subnet_3": "10.0.0.0/8",
		},
		object{"key": "radius", "enabled": false, "auth_port": 1812, "acct_port": 1813, "accounting_enabled": false, "interim_update_interval": 3600, "configure_whole_network": true},
		object{"key": "global_ap", "ap_exclusions": []any{}, "na_channel_size": 80, "ng_channel_size": 20, "6e_channel_size": 160, "na_tx_power_mode": "auto", "ng_tx_power_mode": "auto"},
		object{"key": "teleport", "enabled": true, "subnet_cidr": "192.168.2.1/24"},
		object{"key": "magic_site_to_site_vpn", "enabled": false},
		object{"key": "shadow_mode", "enabled": false, "role": "primary", "peer_mac": "", "sync_interval_seconds": 30, "failover_delay_seconds": 15, "vrrp_id": 1},
		object{"key": "snmp", "enabled": false, "enabledV3": false, "community": "public"},
		object{"key": "rsyslogd", "enabled": false, "ip": "", "port": 514, "this_controller": false, "netconsole_enabled": false},
	)
}
