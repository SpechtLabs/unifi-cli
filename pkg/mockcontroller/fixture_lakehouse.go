package mockcontroller

import (
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

const ssidLake = "Seeblick"

// lakeHouseSite builds the second demo site: a small weekend home.
func lakeHouseSite(now time.Time) *site {
	site := newSite(LakeHouseSiteRef, LakeHouseSiteName)
	site.wans = []*wan{{
		name: "WAN", ifname: "eth4", isp: "Seeblick DSL", ip: "198.51.100.23", up: true, active: true,
		latencyMs: 17, availability: 99.72, downMbps: 96.4, upMbps: 37.8, peakDownMbps: 34, peakUpMbps: 9,
	}}
	site.apps = []appUsage{
		{name: "Netflix", app: 94, cat: 4, txBytes: 210_000_000, rxBytes: 38_000_000_000},
		{name: "Spotify", app: 112, cat: 4, txBytes: 90_000_000, rxBytes: 6_100_000_000},
		{name: "IPsec", app: 178, cat: 9, txBytes: 2_400_000_000, rxBytes: 1_900_000_000},
	}

	gateway := newDevice("udm", "Lake House Gateway", "UCG Ultra", "UDRULT", "02:15:6d:00:02:01", "192.168.50.1", "4.1.13")
	gateway.features = []string{"switching", "gateway"}
	gateway.uptime, gateway.cpu, gateway.mem = 87*24*hour, 7.3, 54.2
	gateway.ports = []*port{
		ge(1, "Lake House Switch", 1000), ge(2, "", 0), ge(3, "", 0), ge(4, "", 0), mgig(5, "WAN DSL Modem", 1000),
	}

	lakeSwitch := newDevice("usw", "Lake House Switch", "USW Lite 8 PoE", "USL8LP", "02:15:6d:00:02:02", "192.168.50.2", "7.2.123").uplinkTo(gateway, 1, 1000)
	lakeSwitch.features = []string{"switching"}
	lakeSwitch.uptime, lakeSwitch.cpu, lakeSwitch.mem = 87*24*hour, 3.8, 27.1
	lakeSwitch.ports = []*port{
		ge(1, "AP Lake House", 1000).withPoE(8.64),
		ge(2, "Camera Jetty", 100).withPoE(4.02),
		ge(3, "", 0).withPoE(0),
		ge(4, "", 0).withPoE(0),
		ge(5, "TV", 1000),
		ge(6, "Heat Pump", 100),
		ge(7, "", 0),
		ge(8, "Uplink Gateway", 1000).asUplink(),
	}

	accessPoint := newDevice("uap", "AP Lake House", "U6+", "UAPL6", "02:15:6d:00:02:11", "192.168.50.11", "6.6.77").uplinkTo(lakeSwitch, 1, 1000)
	accessPoint.features = []string{"accessPoint"}
	accessPoint.uptime, accessPoint.cpu, accessPoint.mem = 87*24*hour, 5.2, 41.9
	accessPoint.radios = []*radio{
		{code: radio24, channel: 1, width: 20, txPower: 17, utilization: 9, interference: 4, satisfaction: 97},
		{code: radio5, channel: 36, width: 80, txPower: 22, utilization: 5, interference: 1, satisfaction: 98},
	}

	site.devices = []*device{gateway, lakeSwitch, accessPoint}
	site.clients = []*client{
		wiredClient("cam-jetty", "Camera Jetty", "192.168.50.31", "Reolink", netDefault, lakeSwitch, 2).traffic(900, 61_000, 30, 2_100, 2088),
		wiredClient("lake-tv", "TV", "192.168.50.21", "Samsung", netDefault, lakeSwitch, 5).traffic(52_000, 1_200, 0, 1, 40),
		wiredClient("heat-pump", "Heat Pump", "192.168.50.40", "Vaillant", netDefault, lakeSwitch, 6).fixed().traffic(140, 460, 1, 2, 2088),
		wifiClient("thermostat-lake", "Thermostat", "192.168.50.41", "tado", netDefault, accessPoint, ssidLake, radio24, -58, 96).traffic(60, 150, 1, 1, 2088),
		wifiClient("sonos-lake", "Sonos Lake House", "192.168.50.42", "Sonos", netDefault, accessPoint, ssidLake, radio24, -54, 97).traffic(7_400, 310, 0, 2, 912),
		wifiClient("water-sensor", "Water Leak Sensor", "192.168.50.43", "Espressif", netDefault, accessPoint, ssidLake, radio24, -72, 85).traffic(9, 33, 0, 0, 2088),
	}

	seedLakeHouseConfig(site)
	site.logEvents(now, []agedEvent{
		ago(4*time.Hour, categoryDevice, severityInfo, "EVT_GW_SpeedTest", "Speed test on WAN completed: 96.4 Mbps down, 37.8 Mbps up, 17 ms.").device("Lake House Gateway"),
		ago(26*time.Hour, categoryClient, severityInfo, "EVT_LU_Connected", "TV connected to port 5 of Lake House Switch.").client("TV").device("Lake House Switch"),
		ago(3*day, categorySecurity, severityWarning, "EVT_IPS_IpsAlert", "Detected ET SCAN Potential SSH scan from 192.0.2.99 to 198.51.100.23.").device("Lake House Gateway"),
		ago(6*day, categorySystem, severityWarning, "EVT_GW_WANTransition", "Internet on WAN (Seeblick DSL) was down for 11 minutes.").device("Lake House Gateway"),
		ago(19*day, categoryUpdate, severityInfo, "EVT_AP_Upgraded", "AP Lake House was updated from 6.6.74 to 6.6.77.").device("AP Lake House"),
		ago(40*day, categoryAdmin, severityInfo, "EVT_AD_ConfigChanged", "admin updated rest/networkconf \"Home\".").by(ownerName),
	})
	site.finalize()

	return site
}

func seedLakeHouseConfig(site *site) {
	seedNetworks(site, []network{
		{name: netDefault, zone: zoneInternal, vlan: 1, prefix: "192.168.50", purpose: "corporate", system: true, domain: "lake.home.arpa", leaseTime: 86400},
		{name: netGuest, zone: zoneHotspot, vlan: 30, prefix: "192.168.53", purpose: "guest", isolated: true, domain: "guest.lake.home.arpa", leaseTime: 7200},
	})

	site.seed(resource.FamilyIntegration, pathWifi, "name",
		object{
			"name": ssidLake, "type": "STANDARD", "enabled": true,
			"network":                    object{"type": "NATIVE"},
			"securityConfiguration":      object{"type": "WPA2_WPA3_PERSONAL", "passphrase": "demo-lake-passphrase", "pmfMode": "OPTIONAL", "fastRoamingEnabled": false},
			"broadcastingFrequenciesGHz": []any{2.4, 5}, "hideName": false, "clientIsolationEnabled": false,
			"bandSteeringEnabled": true, "multicastToUnicastConversionEnabled": false, "uapsdEnabled": false,
			"broadcastingDeviceFilter": object{"type": "ALL"},
		},
		object{
			"name": ssidLake + " Guest", "type": "STANDARD", "enabled": false,
			"network":                    object{"type": "SPECIFIC", "networkId": site.uuid(pathNetworks, netGuest)},
			"securityConfiguration":      object{"type": "WPA2_PERSONAL", "passphrase": "demo-lake-guest-passphrase", "pmfMode": "OPTIONAL", "fastRoamingEnabled": false},
			"broadcastingFrequenciesGHz": []any{2.4, 5}, "hideName": false, "clientIsolationEnabled": true,
			"bandSteeringEnabled": false, "multicastToUnicastConversionEnabled": false, "uapsdEnabled": false,
			"broadcastingDeviceFilter": object{"type": "ALL"},
		},
	)

	site.seed(resource.FamilyIntegration, pathZones, "name",
		systemDefined(object{"name": zoneInternal, "networkIds": []any{site.uuid(pathNetworks, netDefault)}}),
		systemDefined(object{"name": zoneExternal, "networkIds": []any{}}),
		systemDefined(object{"name": zoneGateway, "networkIds": []any{}}),
		systemDefined(object{"name": zoneVPN, "networkIds": []any{}}),
		systemDefined(object{"name": zoneHotspot, "networkIds": []any{site.uuid(pathNetworks, netGuest)}}),
		systemDefined(object{"name": zoneDMZ, "networkIds": []any{}}),
	)

	site.seed(resource.FamilyIntegration, pathPolicies, "name",
		object{
			"name": "Allow home site to cameras", "description": "The main site reaches the jetty camera through the tunnel.", "enabled": true, "index": 10000,
			"action":          object{"type": "ALLOW", "allowReturnTraffic": true},
			"source":          object{"zoneId": site.uuid(pathZones, zoneVPN)},
			"destination":     object{"zoneId": site.uuid(pathZones, zoneInternal)},
			"ipProtocolScope": object{"ipVersion": "IPV4"}, "loggingEnabled": false, "reportFlowEnabled": false,
		},
		object{
			"name": "Block Guests to Internal", "description": "Guests only get internet access.", "enabled": true, "index": 10001,
			"action":          object{"type": "BLOCK", "allowReturnTraffic": false},
			"source":          object{"zoneId": site.uuid(pathZones, zoneHotspot)},
			"destination":     object{"zoneId": site.uuid(pathZones, zoneInternal)},
			"ipProtocolScope": object{"ipVersion": "IPV4_AND_IPV6"}, "loggingEnabled": true, "reportFlowEnabled": false,
		},
	)

	site.seed(resource.FamilyIntegration, pathDNSPolicies, "domain",
		object{"type": "A_RECORD", "enabled": true, "domain": "camera.lake.home.arpa", "ipv4Address": "192.168.50.31", "ttlSeconds": 3600},
	)

	seedLakeHouseLegacy(site)
	seedSettings(site, "DE", "Europe/Berlin")
}

// seedLakeHouseLegacy stores the lake house's internal configuration.
func seedLakeHouseLegacy(site *site) {
	site.seed(resource.FamilyLegacy, pathPortProfiles, "name",
		object{"name": factoryProfile, "forward": "all", "poe_mode": "auto", "op_mode": "switch", "autoneg": true, "isolation": false, "native_networkconf_id": site.oid(pathNetworkConf, netDefault), "attr_no_delete": true},
		object{"name": profileDisabled, "forward": "disabled", "poe_mode": "off", "op_mode": "switch", "autoneg": true, "isolation": false, "attr_no_delete": true},
	)

	site.seed(resource.FamilyLegacy, pathNetworkConf, "name",
		object{
			"name": "Seeblick DSL", "purpose": "wan", "enabled": true, "wan_type": "pppoe", "wan_networkgroup": "WAN",
			"wan_dns1": "9.9.9.9", "wan_load_balance_type": "failover-only", "wan_load_balance_weight": 50, "wan_smartq_enabled": true,
			"wan_provider_capabilities": object{"download_kilobits_per_second": 100000, "upload_kilobits_per_second": 40000},
			"attr_no_delete":            true,
		},
		object{
			"name": "Home", "purpose": "site-vpn", "vpn_type": "ipsec-vpn", "enabled": true,
			"ipsec_peer_ip": "203.0.113.42", "ipsec_local_ip": "198.51.100.23", "ipsec_key_exchange": "ikev2",
			"ipsec_profile": "customized", "ipsec_encryption": "aes256", "ipsec_hash": "sha256", "ipsec_dh_group": 14,
			"ipsec_pfs": true, "ipsec_dynamic_routing": false,
			"remote_vpn_subnets": []any{"192.168.1.0/24", "192.168.10.0/24", "192.168.40.0/24"},
		},
	)

	site.seed(resource.FamilyLegacy, "rest/radiusprofile", "name", object{
		"name": "Default", "use_usg_auth_server": true, "vlan_enabled": false, "vlan_wlan_mode": "disabled",
		"interim_update_enabled": false, "attr_no_delete": true,
		"auth_servers": []any{object{"ip": "192.168.50.1", "port": 1812}}, "acct_servers": []any{},
	})
}
