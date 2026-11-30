package mocks

import (
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// The identifiers of the default data set, for tests that address an object.
const (
	// DefaultSiteID is the ID of the default data set's only site.
	DefaultSiteID = "88f7af54-98f8-306a-a1c7-c9349722b1f6"

	// GatewayMAC is the MAC address of the default data set's gateway.
	GatewayMAC = "02:15:6d:00:00:01"

	// SwitchMAC is the MAC address of the default data set's switch.
	SwitchMAC = "02:15:6d:00:00:02"

	// AccessPointMAC is the MAC address of the default data set's access point.
	AccessPointMAC = "02:15:6d:00:00:03"
)

// seriesPoints is the number of samples in each default time series.
const seriesPoints = 12

// ReferenceTime is the fixed instant every timestamp of the default data set
// derives from.
func ReferenceTime() time.Time {
	return time.Date(2026, time.March, 14, 20, 30, 0, 0, time.UTC)
}

// NewClient returns a mock pre-loaded with a small coherent data set: one
// site "Default" with a gateway, an 8-port switch, an access point, five
// clients, a few events, dashboard statistics, two administrators and a few
// manifests per configuration kind. Override any field after construction.
func NewClient() *Client {
	return &Client{
		InfoResult:    api.Info{ApplicationVersion: "10.0.160"},
		SitesResult:   []api.Site{DefaultSite()},
		DevicesResult: defaultDevices(),
		ClientsResult: defaultClients(),
		EventsResult:  defaultEvents(),
		StatsResult:   defaultStats(),
		AdminsResult:  defaultAdmins(),
		Resources:     defaultResources(),
	}
}

// DefaultSite returns the only site of the default data set.
func DefaultSite() api.Site {
	return api.Site{ID: DefaultSiteID, Name: "Default", InternalReference: "default"}
}

// defaultDevices returns the gateway, the switch and the access point.
func defaultDevices() []api.Device {
	return []api.Device{
		{
			ID: "d1a0c0de-0000-4000-8000-000000000001", LegacyID: "65f0a1b2c3d4e5f600000001",
			Name: "Dream Machine Pro Max", Model: "UDM Pro Max", Type: api.DeviceGateway,
			MAC: GatewayMAC, IP: "192.168.1.1", State: api.DeviceOnline,
			Version: "4.3.9", Uptime: 412 * time.Hour,
			CPUPercent: 12.4, MemoryPercent: 48.1, Clients: 5,
			TxBytes: 912_400_000_000, RxBytes: 2_310_000_000_000,
			TxRateBps: 18_400_000, RxRateBps: 142_700_000,
		},
		{
			ID: "d1a0c0de-0000-4000-8000-000000000002", LegacyID: "65f0a1b2c3d4e5f600000002",
			Name: "Core Switch", Model: "USW Lite 8 PoE", Type: api.DeviceSwitch,
			MAC: SwitchMAC, IP: "192.168.1.2", State: api.DeviceOnline,
			Version: "7.2.123", Upgradable: true, UpgradeVersion: "7.3.83", Uptime: 96 * time.Hour,
			CPUPercent: 6.2, MemoryPercent: 31.5, Clients: 2,
			TxBytes: 402_100_000_000, RxBytes: 388_900_000_000,
			TxRateBps: 9_200_000, RxRateBps: 61_300_000,
			Uplink: &api.Uplink{DeviceMAC: GatewayMAC, DeviceName: "Dream Machine Pro Max", PortIdx: 2, SpeedMbps: 1000},
			Ports:  defaultPorts(),
		},
		{
			ID: "d1a0c0de-0000-4000-8000-000000000003", LegacyID: "65f0a1b2c3d4e5f600000003",
			Name: "AP Living Room", Model: "U7 Pro", Type: api.DeviceAccessPoint,
			MAC: AccessPointMAC, IP: "192.168.1.3", State: api.DeviceOnline,
			Version: "8.0.49", Uptime: 96 * time.Hour,
			CPUPercent: 9.8, MemoryPercent: 42.0, Clients: 2,
			TxBytes: 188_300_000_000, RxBytes: 42_700_000_000,
			TxRateBps: 4_100_000, RxRateBps: 820_000,
			Uplink: &api.Uplink{DeviceMAC: SwitchMAC, DeviceName: "Core Switch", PortIdx: 2, SpeedMbps: 1000},
			Radios: []api.Radio{
				{Band: "2.4GHz", Channel: 6, ChannelWidthMHz: 20, TxPowerDBm: 17, Clients: 1, UtilizationPercent: 34, InterferencePercent: 12, Satisfaction: 91},
				{Band: "5GHz", Channel: 44, ChannelWidthMHz: 80, TxPowerDBm: 23, Clients: 1, UtilizationPercent: 11, InterferencePercent: 2, Satisfaction: 98},
			},
		},
	}
}

// defaultPorts returns the eight ports of the default switch.
func defaultPorts() []api.Port {
	return []api.Port{
		{
			Idx: 1, Name: "Uplink UDM", Up: true, Enabled: true, Connector: "RJ45",
			SpeedMbps: 1000, MaxSpeedMbps: 1000, FullDuplex: true,
			Profile: "All", NativeNetwork: "Default", Uplink: true,
			TxBytes: 388_900_000_000, RxBytes: 402_100_000_000, TxRateBps: 61_300_000, RxRateBps: 9_200_000,
			ConnectedTo: "Dream Machine Pro Max",
		},
		{
			Idx: 2, Name: "AP Living Room", Up: true, Enabled: true, Connector: "RJ45",
			SpeedMbps: 1000, MaxSpeedMbps: 1000, FullDuplex: true,
			PoECapable: true, PoEMode: api.PoEAuto, PoEActive: true, PoEWatts: 9.84,
			Profile: "All", NativeNetwork: "Default",
			TxBytes: 188_300_000_000, RxBytes: 42_700_000_000, TxRateBps: 4_100_000, RxRateBps: 820_000,
			ConnectedTo: "AP Living Room",
		},
		{
			Idx: 3, Name: "NAS", Up: true, Enabled: true, Connector: "RJ45",
			SpeedMbps: 1000, MaxSpeedMbps: 1000, FullDuplex: true,
			PoECapable: true, PoEMode: api.PoEOff,
			Profile: "Trusted", NativeNetwork: "Trusted",
			TxBytes: 96_200_000_000, RxBytes: 301_400_000_000, TxRateBps: 2_300_000, RxRateBps: 48_600_000,
			ConnectedTo: "nas",
		},
		{
			Idx: 4, Name: "Office Desk", Up: true, Enabled: true, Connector: "RJ45",
			SpeedMbps: 1000, MaxSpeedMbps: 1000, FullDuplex: true,
			PoECapable: true, PoEMode: api.PoEOff,
			Profile: "Trusted", NativeNetwork: "Trusted",
			TxBytes: 71_800_000_000, RxBytes: 12_900_000_000, TxRateBps: 1_900_000, RxRateBps: 310_000,
			ConnectedTo: "workstation",
		},
		{
			Idx: 5, Name: "Camera Driveway", Up: false, Enabled: true, Connector: "RJ45",
			MaxSpeedMbps: 1000, PoECapable: true, PoEMode: api.PoEAuto,
			Profile: "IoT", NativeNetwork: "IoT",
		},
		{
			Idx: 6, Name: "Port 6", Up: false, Enabled: true, Connector: "RJ45",
			MaxSpeedMbps: 1000, Profile: "All", NativeNetwork: "Default",
		},
		{
			Idx: 7, Name: "Port 7", Up: false, Enabled: true, Connector: "RJ45",
			MaxSpeedMbps: 1000, Profile: "All", NativeNetwork: "Default",
		},
		{
			Idx: 8, Name: "Spare", Up: false, Enabled: false, Connector: "RJ45",
			MaxSpeedMbps: 1000, Profile: "Disabled",
		},
	}
}

// defaultClients returns two wired clients, two wireless clients (one a
// guest) and one blocked, offline client.
func defaultClients() []api.Client {
	reference := ReferenceTime()

	return []api.Client{
		{
			ID: "c11e0000-0000-4000-8000-000000000001", Name: "nas", Hostname: "nas",
			MAC: "02:42:ac:10:00:0a", IP: "192.168.10.10", Type: api.ClientWired,
			Vendor: "Synology Incorporated", Network: "Trusted", VLAN: 10,
			ConnectedAt:     reference.Add(-96 * time.Hour),
			UplinkDeviceMAC: SwitchMAC, UplinkDeviceName: "Core Switch", UplinkPortIdx: 3,
			Experience: 100, TxBytes: 301_400_000_000, RxBytes: 96_200_000_000,
			TxRateBps: 48_600_000, RxRateBps: 2_300_000, Online: true,
		},
		{
			ID: "c11e0000-0000-4000-8000-000000000002", Name: "workstation", Hostname: "workstation",
			MAC: "02:42:ac:10:00:0b", IP: "192.168.10.21", Type: api.ClientWired,
			Vendor: "Intel Corporate", Network: "Trusted", VLAN: 10,
			ConnectedAt:     reference.Add(-9 * time.Hour),
			UplinkDeviceMAC: SwitchMAC, UplinkDeviceName: "Core Switch", UplinkPortIdx: 4,
			Experience: 100, TxBytes: 12_900_000_000, RxBytes: 71_800_000_000,
			TxRateBps: 310_000, RxRateBps: 1_900_000, Online: true,
		},
		{
			ID: "c11e0000-0000-4000-8000-000000000003", Name: "Pixel 9", Hostname: "pixel-9",
			MAC: "02:42:ac:10:00:0c", IP: "192.168.10.54", Type: api.ClientWireless,
			Vendor: "Google, Inc.", Network: "Trusted", VLAN: 10,
			ConnectedAt:     reference.Add(-3 * time.Hour),
			UplinkDeviceMAC: AccessPointMAC, UplinkDeviceName: "AP Living Room",
			SSID: "Nordlicht", Band: "5GHz", Channel: 44, SignalDBm: -52, Experience: 98,
			TxBytes: 4_200_000_000, RxBytes: 610_000_000,
			TxRateBps: 3_400_000, RxRateBps: 240_000, Online: true,
		},
		{
			ID: "c11e0000-0000-4000-8000-000000000004", Name: "Guest Laptop", Hostname: "guest-laptop",
			MAC: "02:42:ac:10:00:0d", IP: "192.168.30.17", Type: api.ClientWireless,
			Vendor: "Apple, Inc.", Network: "Guest", VLAN: 30,
			ConnectedAt:     reference.Add(-40 * time.Minute),
			UplinkDeviceMAC: AccessPointMAC, UplinkDeviceName: "AP Living Room",
			SSID: "Nordlicht Guest", Band: "2.4GHz", Channel: 6, SignalDBm: -67, Experience: 84,
			TxBytes: 310_000_000, RxBytes: 42_000_000,
			TxRateBps: 120_000, RxRateBps: 18_000, Guest: true, Online: true,
		},
		{
			ID: "c11e0000-0000-4000-8000-000000000005", Name: "Unknown Tablet", Hostname: "android-7f3a",
			MAC: "02:42:ac:10:00:0e", IP: "192.168.20.99", Type: api.ClientWireless,
			Vendor: "Shenzhen Example Co., Ltd.", Network: "IoT", VLAN: 20,
			ConnectedAt: reference.Add(-30 * time.Hour),
			SSID:        "Nordlicht IoT", Band: "2.4GHz",
			Blocked: true,
		},
	}
}

// defaultEvents returns a handful of events across the categories.
func defaultEvents() []api.Event {
	reference := ReferenceTime()

	return []api.Event{
		{
			ID: "evt-0001", Time: reference.Add(-4 * time.Minute), Category: api.CategoryClient,
			Severity: api.SeverityInfo, Key: "EVT_WU_Connected",
			Message: "Guest Laptop connected to Nordlicht Guest on AP Living Room.", Subject: "Guest Laptop",
		},
		{
			ID: "evt-0002", Time: reference.Add(-35 * time.Minute), Category: api.CategoryAdmin,
			Severity: api.SeverityInfo, Key: "EVT_AD_ClientBlocked",
			Message: "admin blocked Unknown Tablet.", Subject: "Unknown Tablet", Actor: "admin",
		},
		{
			ID: "evt-0003", Time: reference.Add(-2 * time.Hour), Category: api.CategorySecurity,
			Severity: api.SeverityCritical, Key: "EVT_IPS_IpsAlert",
			Message: "Blocked a threat from 203.0.113.44 targeting nas (ET SCAN Suspicious inbound).", Subject: "nas",
		},
		{
			ID: "evt-0004", Time: reference.Add(-5 * time.Hour), Category: api.CategoryDevice,
			Severity: api.SeverityWarning, Key: "EVT_SW_Lost_Contact",
			Message: "Core Switch was disconnected for 42 seconds.", Subject: "Core Switch",
		},
		{
			ID: "evt-0005", Time: reference.Add(-26 * time.Hour), Category: api.CategoryUpdate,
			Severity: api.SeverityInfo, Key: "EVT_SW_UpgradeAvailable",
			Message: "Firmware 7.3.83 is available for Core Switch.", Subject: "Core Switch",
		},
		{
			ID: "evt-0006", Time: reference.Add(-49 * time.Hour), Category: api.CategorySystem,
			Severity: api.SeverityInfo, Key: "EVT_SYS_BackupCreated",
			Message: "The scheduled backup completed.",
		},
	}
}

// defaultStats returns the dashboard data: health, one WAN and short series.
func defaultStats() api.SiteStats {
	return api.SiteStats{
		Health: []api.SubsystemHealth{
			{Subsystem: "wan", Status: "ok", Devices: 1},
			{Subsystem: "lan", Status: "ok", Devices: 1, Clients: 2},
			{Subsystem: "wlan", Status: "ok", Devices: 1, Clients: 2},
			{Subsystem: "vpn", Status: "ok"},
			{Subsystem: "www", Status: "ok"},
		},
		WANs: []api.WAN{
			{
				Name: "WAN", ISP: "Nordlicht Fiber", IP: "198.51.100.23", Up: true, Active: true,
				LatencyMs: 6, UptimePercent: 99.98, DownloadMbps: 942.6, UploadMbps: 478.3,
				TxRateBps: 18_400_000, RxRateBps: 142_700_000,
			},
		},
		Download:    series([]float64{38e6, 44e6, 61e6, 97e6, 142e6, 128e6, 88e6, 73e6, 110e6, 151e6, 139e6, 142.7e6}),
		Upload:      series([]float64{6e6, 7e6, 9e6, 14e6, 21e6, 17e6, 12e6, 10e6, 15e6, 22e6, 19e6, 18.4e6}),
		Latency:     series([]float64{6, 6, 7, 6, 8, 12, 7, 6, 6, 7, 6, 6}),
		ClientCount: series([]float64{3, 3, 3, 4, 4, 4, 4, 3, 4, 4, 4, 4}),
		TopApplications: []api.Usage{
			{Name: "Video Streaming", Bytes: 18_400_000_000},
			{Name: "Backup", Bytes: 9_700_000_000},
			{Name: "Web", Bytes: 3_100_000_000},
		},
	}
}

// series spaces the values five minutes apart, ending at the reference time.
func series(values []float64) []api.Point {
	reference := ReferenceTime()
	points := make([]api.Point, 0, seriesPoints)
	for index, value := range values {
		age := time.Duration(len(values)-1-index) * 5 * time.Minute
		points = append(points, api.Point{Time: reference.Add(-age), Value: value})
	}

	return points
}

// defaultAdmins returns the owner and a read-only administrator.
func defaultAdmins() []api.Admin {
	reference := ReferenceTime()

	return []api.Admin{
		{
			ID: "65f0a1b2c3d4e5f6000000a1", Name: "admin", Email: "admin@example.net",
			Role: "admin", SuperAdmin: true, LastLogin: reference.Add(-35 * time.Minute),
		},
		{
			ID: "65f0a1b2c3d4e5f6000000a2", Name: "viewer", Email: "viewer@example.net",
			Role: "readonly", LastLogin: reference.Add(-72 * time.Hour),
		},
	}
}

// manifest builds a manifest of the default site.
func manifest(kind api.Kind, id string, name string, spec specification) api.Manifest {
	return api.Manifest{
		APIVersion: api.APIVersion,
		Kind:       kind,
		Metadata:   api.Metadata{Name: name, Site: "Default", ID: id},
		Spec:       spec,
	}
}

// defaultResources returns a few manifests for a handful of kinds.
func defaultResources() map[api.Kind][]api.Manifest {
	return map[api.Kind][]api.Manifest{
		resource.KindNetwork:        defaultNetworks(),
		resource.KindWifiBroadcast:  defaultWifi(),
		resource.KindFirewallPolicy: defaultPolicies(),
		resource.KindPortProfile:    defaultPortProfiles(),
		resource.KindSetting:        defaultSettings(),
	}
}

// network builds the spec of an integration API network.
func network(name string, vlan int64, subnet string, isolated bool) map[string]any {
	return map[string]any{
		"name": name, "vlanId": vlan, "management": "GATEWAY", "enabled": true,
		"isolationEnabled": isolated, "internetAccessEnabled": true,
		"ipv4Configuration": map[string]any{"subnet": subnet},
	}
}

// defaultNetworks returns three networks.
func defaultNetworks() []api.Manifest {
	return []api.Manifest{
		manifest(resource.KindNetwork, "0e7a0000-0000-4000-8000-000000000001", "Default", network("Default", 1, "192.168.1.0/24", false)),
		manifest(resource.KindNetwork, "0e7a0000-0000-4000-8000-000000000010", "Trusted", network("Trusted", 10, "192.168.10.0/24", false)),
		manifest(resource.KindNetwork, "0e7a0000-0000-4000-8000-000000000020", "IoT", network("IoT", 20, "192.168.20.0/24", true)),
	}
}

// wifi builds the spec of an integration API WiFi broadcast.
func wifi(name string, security string, isolated bool) map[string]any {
	return map[string]any{
		"name": name, "type": "STANDARD", "enabled": true, "hideName": false,
		"clientIsolationEnabled": isolated,
		"securityConfiguration":  map[string]any{"type": security},
		"network":                map[string]any{"type": "SPECIFIC"},
	}
}

// defaultWifi returns two WiFi broadcasts.
func defaultWifi() []api.Manifest {
	return []api.Manifest{
		manifest(resource.KindWifiBroadcast, "31f10000-0000-4000-8000-000000000001", "Nordlicht", wifi("Nordlicht", "WPA3_PERSONAL", false)),
		manifest(resource.KindWifiBroadcast, "31f10000-0000-4000-8000-000000000002", "Nordlicht Guest", wifi("Nordlicht Guest", "OPEN", true)),
	}
}

// policy builds the spec of a zone-based firewall policy.
func policy(name string, action string, source string, destination string) map[string]any {
	return map[string]any{
		"name": name, "enabled": true, "loggingEnabled": false,
		"action":      map[string]any{"type": action},
		"source":      map[string]any{"zoneId": source},
		"destination": map[string]any{"zoneId": destination},
	}
}

// defaultPolicies returns two firewall policies.
func defaultPolicies() []api.Manifest {
	const (
		zoneInternal = "20e00000-0000-4000-8000-000000000001"
		zoneIoT      = "20e00000-0000-4000-8000-000000000002"
	)

	return []api.Manifest{
		manifest(resource.KindFirewallPolicy, "f1ee0000-0000-4000-8000-000000000001", "Block IoT to Internal", policy("Block IoT to Internal", "BLOCK", zoneIoT, zoneInternal)),
		manifest(resource.KindFirewallPolicy, "f1ee0000-0000-4000-8000-000000000002", "Allow Internal to IoT", policy("Allow Internal to IoT", "ALLOW", zoneInternal, zoneIoT)),
	}
}

// defaultPortProfiles returns three switch port profiles.
func defaultPortProfiles() []api.Manifest {
	return []api.Manifest{
		manifest(resource.KindPortProfile, "65f0a1b2c3d4e5f6000000b1", "All", map[string]any{"name": "All", "forward": "all", "poe_mode": "auto"}),
		manifest(resource.KindPortProfile, "65f0a1b2c3d4e5f6000000b2", "Trusted", map[string]any{"name": "Trusted", "forward": "native", "poe_mode": "auto"}),
		manifest(resource.KindPortProfile, "65f0a1b2c3d4e5f6000000b3", "Disabled", map[string]any{"name": "Disabled", "forward": "disabled", "poe_mode": "off"}),
	}
}

// defaultSettings returns two controller settings.
func defaultSettings() []api.Manifest {
	return []api.Manifest{
		manifest(resource.KindSetting, "65f0a1b2c3d4e5f6000000c1", "mgmt", map[string]any{
			"key": "mgmt", "auto_upgrade": true, "auto_upgrade_hour": int64(3), "led_enabled": true,
		}),
		manifest(resource.KindSetting, "65f0a1b2c3d4e5f6000000c2", "ntp", map[string]any{
			"key": "ntp", "ntp_server_1": "0.pool.ntp.org", "ntp_server_2": "1.pool.ntp.org",
		}),
	}
}
