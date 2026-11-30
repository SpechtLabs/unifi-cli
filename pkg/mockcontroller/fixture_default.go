package mockcontroller

import "time"

// Names of the networks and WiFi broadcasts of the main demo site.
const (
	netDefault    = "Default"
	netTrusted    = "Trusted"
	netIoT        = "IoT"
	netGuest      = "Guest"
	netServers    = "Servers"
	netManagement = "Management"

	ssidMain  = "Nordlicht"
	ssidIoT   = "Nordlicht IoT"
	ssidGuest = "Nordlicht Guest"
)

// Names of the port profiles.
const (
	profileTrusted  = "Trusted"
	profileIoT      = "IoT"
	profileTrunk    = "Trunk"
	profileDisabled = "Disabled"
)

// defaultDevices is the hardware of the main demo site.
type defaultDevices struct {
	gateway    *device
	core       *device
	office     *device
	garage     *device
	livingRoom *device
	officeAP   *device
	mesh       *device
	garden     *device
	pending    *device
}

// defaultSite builds the main demo site: a prosumer home network.
func defaultSite(now time.Time) *site {
	site := newSite(DefaultSiteRef, DefaultSiteName)
	site.wans = []*wan{
		{
			name: "WAN", ifname: "eth9", isp: "Nordlicht Fiber", ip: "203.0.113.42", up: true, active: true,
			latencyMs: 4, availability: 99.98, downMbps: 942.6, upMbps: 471.3, peakDownMbps: 260, peakUpMbps: 120,
		},
		{
			name: "WAN2", ifname: "eth8", isp: "Polarnetz Mobile LTE", ip: "100.64.18.7", up: true,
			latencyMs: 38, availability: 99.41, downMbps: 48.2, upMbps: 11.7,
		},
	}
	site.apps = defaultApps()

	hardware := defaultHardware()
	site.devices = []*device{
		hardware.gateway, hardware.core, hardware.office, hardware.garage,
		hardware.livingRoom, hardware.officeAP, hardware.mesh, hardware.garden, hardware.pending,
	}
	site.clients = defaultClients(hardware)

	seedDefaultConfig(site, now)
	site.logEvents(now, defaultEvents())
	site.finalize()

	return site
}

func defaultHardware() defaultDevices {
	gateway := newDevice("udm", "Dream Machine Pro Max", "UDM Pro Max", "UDMPROMAX", "02:15:6d:00:01:01", "192.168.1.1", "4.1.13")
	gateway.features = []string{"switching", "gateway"}
	gateway.uptime, gateway.cpu, gateway.mem = 41*24*hour+5*hour, 14.2, 61.8
	gateway.ports = []*port{
		ge(1, "", 0), ge(2, "", 0), ge(3, "", 0), ge(4, "", 0), ge(5, "", 0), ge(6, "", 0), ge(7, "", 0),
		ge(8, "", 0),
		mgig(9, "WAN2 LTE Modem", 1000),
		sfpPlus(10, "WAN Fiber", 10000),
		sfpPlus(11, "Core Switch", 10000).withProfile(profileTrunk),
	}

	core := newDevice("usw", "Core Switch", "USW Pro Max 24 PoE", "USPM24P", "02:15:6d:00:01:02", "192.168.99.2", "7.2.123").uplinkTo(gateway, 11, 10000)
	core.features = []string{"switching"}
	core.uptime, core.cpu, core.mem = 41*24*hour+4*hour, 9.6, 38.4
	core.ports = corePorts()

	office := newDevice("usw", "Office Switch", "USW Flex 2.5G 8 PoE", "USWED76", "02:15:6d:00:01:03", "192.168.99.3", "2.1.6").uplinkTo(core, 18, 2500)
	office.features = []string{"switching"}
	office.upgradeTo = "2.1.8"
	office.uptime, office.cpu, office.mem = 19*24*hour+7*hour, 6.1, 44.0
	office.ports = []*port{
		mgig(1, "Workstation", 2500).on(netTrusted).withProfile(profileTrusted).withPoE(0),
		mgig(2, "AP Office", 2500).withProfile(profileTrunk).withPoE(17.84),
		mgig(3, "MacBook Dock", 1000).on(netTrusted).withProfile(profileTrusted).withPoE(0),
		mgig(4, "Work Laptop Dock", 1000).on(netTrusted).withProfile(profileTrusted).withPoE(0),
		mgig(5, "Desk Phone", 100).on(netTrusted).withPoE(3.42),
		mgig(6, "Raspberry Pi Lab", 1000).on(netServers).withPoE(4.93),
		mgig(7, "", 0).withPoE(0),
		mgig(8, "", 0).withPoE(0),
		tengig(9, "Uplink Core", 2500).withProfile(profileTrunk).asUplink(),
		sfpPlus(10, "", 0),
	}

	garage := newDevice("usw", "Garage Switch", "USW Lite 8 PoE", "USL8LP", "02:15:6d:00:01:04", "192.168.99.4", "7.2.123").uplinkTo(core, 13, 1000)
	garage.features = []string{"switching"}
	garage.uptime, garage.cpu, garage.mem = 41*24*hour+4*hour, 4.3, 29.5
	garage.ports = []*port{
		ge(1, "AP Garden", 0).withProfile(profileTrunk).withPoE(0),
		ge(2, "Camera Garage", 100).on(netIoT).withProfile(profileIoT).withPoE(4.41),
		ge(3, "", 0).withPoE(0),
		ge(4, "", 0).withPoE(0),
		ge(5, "Wallbox", 100).on(netIoT).withProfile(profileIoT),
		ge(6, "Garage Door", 100).on(netIoT).withProfile(profileIoT),
		ge(7, "Old Printer", 0).off(),
		ge(8, "Uplink Core", 1000).withProfile(profileTrunk).asUplink(),
	}

	hardware := defaultDevices{gateway: gateway, core: core, office: office, garage: garage}
	addAccessPoints(&hardware)

	return hardware
}

func corePorts() []*port {
	return []*port{
		ge(1, "Home Assistant", 1000).on(netServers).withPoE(0),
		ge(2, "Proxmox Node 1", 1000).on(netServers).withPoE(0),
		ge(3, "Proxmox Node 2", 1000).on(netServers).withPoE(0),
		ge(4, "Printer", 100).on(netTrusted).withProfile(profileTrusted).withPoE(0),
		ge(5, "Hue Bridge", 100).on(netIoT).withProfile(profileIoT).withPoE(0),
		ge(6, "TV Living Room", 1000).on(netIoT).withProfile(profileIoT).withPoE(0),
		ge(7, "Apple TV", 1000).on(netIoT).withProfile(profileIoT).withPoE(0),
		ge(8, "", 0).withPoE(0),
		ge(9, "Camera Front Door", 100).on(netIoT).withProfile(profileIoT).withPoE(4.12),
		ge(10, "Camera Driveway", 100).on(netIoT).withProfile(profileIoT).withPoE(5.31),
		ge(11, "Camera Backyard", 100).on(netIoT).withProfile(profileIoT).withPoE(3.94),
		ge(12, "Intercom", 100).on(netIoT).withProfile(profileIoT).withPoE(2.77),
		ge(13, "Garage Switch", 1000).withProfile(profileTrunk).withPoE(0),
		ge(14, "", 0).withPoE(0),
		ge(15, "", 0).withPoE(0),
		ge(16, "", 0).withPoE(0),
		mgig(17, "AP Living Room", 2500).withProfile(profileTrunk).withPoE(14.22),
		mgig(18, "Office Switch", 2500).withProfile(profileTrunk).withPoE(38.5),
		mgig(19, "Gaming PC", 2500).on(netTrusted).withProfile(profileTrusted).withPoE(0),
		mgig(20, "", 0).withPoE(0),
		mgig(21, "Solar Inverter", 100).on(netIoT).withProfile(profileIoT).withPoE(0),
		mgig(22, "", 0).withPoE(0),
		mgig(23, "Spare", 0).withProfile(profileDisabled).withPoE(0),
		mgig(24, "", 0).withPoE(0),
		sfpPlus(25, "Uplink UDM", 10000).withProfile(profileTrunk).asUplink(),
		sfpPlus(26, "NAS", 10000).on(netServers),
	}
}

func addAccessPoints(hardware *defaultDevices) {
	livingRoom := newDevice("uap", "AP Living Room", "U7 Pro", "U7PRO", "02:15:6d:00:01:11", "192.168.99.11", "8.0.62").uplinkTo(hardware.core, 17, 2500)
	livingRoom.uptime, livingRoom.cpu, livingRoom.mem = 23*24*hour+2*hour, 11.8, 47.3
	livingRoom.radios = []*radio{
		{code: radio24, channel: 6, width: 20, txPower: 17, utilization: 34, interference: 21, satisfaction: 93},
		{code: radio5, channel: 44, width: 80, txPower: 23, utilization: 18, interference: 6, satisfaction: 97},
		{code: radio6, channel: 37, width: 160, txPower: 24, utilization: 4, interference: 1, satisfaction: 99},
	}

	officeAP := newDevice("uap", "AP Office", "U7 Pro Max", "U7PROMAX", "02:15:6d:00:01:12", "192.168.99.12", "8.0.62").uplinkTo(hardware.office, 2, 2500)
	officeAP.uptime, officeAP.cpu, officeAP.mem = 19*24*hour+7*hour, 8.4, 45.1
	officeAP.radios = []*radio{
		{code: radio24, channel: 1, width: 20, txPower: 16, utilization: 22, interference: 14, satisfaction: 96},
		{code: radio5, channel: 149, width: 80, txPower: 24, utilization: 11, interference: 3, satisfaction: 98},
		{code: radio6, channel: 101, width: 160, txPower: 24, utilization: 3, interference: 1, satisfaction: 99},
	}

	mesh := newDevice("uap", "AP Hallway Mesh", "U6 Mesh", "U6M", "02:15:6d:00:01:13", "192.168.99.13", "6.6.77")
	mesh.uplinkMAC, mesh.wireless, mesh.speed = livingRoom.mac, true, 866
	mesh.uptime, mesh.cpu, mesh.mem = 6*24*hour+11*hour, 16.9, 52.6
	mesh.radios = []*radio{
		{code: radio24, channel: 11, width: 20, txPower: 18, utilization: 41, interference: 27, satisfaction: 88},
		{code: radio5, channel: 44, width: 80, txPower: 22, utilization: 29, interference: 9, satisfaction: 91},
	}

	garden := newDevice("uap", "AP Garden", "U7 Outdoor", "U7OUTDOOR", "02:15:6d:00:01:14", "192.168.99.14", "8.0.62").uplinkTo(hardware.garage, 1, 0)
	garden.state = stateOffline
	garden.radios = []*radio{
		{code: radio24, channel: 1, width: 20, txPower: 20},
		{code: radio5, channel: 100, width: 80, txPower: 26},
	}

	pending := newDevice("usw", "", "USW Flex Mini", "USMINI", "02:15:6d:00:01:20", "192.168.1.47", "2.1.2")
	pending.state = statePending
	pending.ports = []*port{ge(1, "", 1000).asUplink(), ge(2, "", 0), ge(3, "", 0), ge(4, "", 0), ge(5, "", 0)}

	for _, accessPoint := range []*device{livingRoom, officeAP, mesh, garden} {
		accessPoint.features = []string{"accessPoint"}
	}

	pending.features = []string{"switching"}

	hardware.livingRoom, hardware.officeAP, hardware.mesh, hardware.garden, hardware.pending = livingRoom, officeAP, mesh, garden, pending
}

// defaultClients lists the clients of the main site. Traffic follows a long
// tail: a few heavy hitters, many chatty-but-small IoT devices.
func defaultClients(hardware defaultDevices) []*client {
	clients := wiredDefaultClients(hardware)
	clients = append(clients, wirelessDefaultClients(hardware)...)

	blocked := wifiClient("ESP-4F21C0", "Unknown ESP Device", "192.168.20.199", "Espressif", netIoT, hardware.mesh, ssidIoT, radio24, -81, 40)
	blocked.online, blocked.blocked = false, true
	blocked.note = "Showed up unannounced; blocked until identified."

	roadWarrior := &client{
		id: uuidFor("client", "vpn-pixel-9-pro"), legacyID: objectIDFor("client", "vpn-pixel-9-pro"),
		hostname: "pixel-9-pro", alias: "Pixel 9 Pro (WireGuard)", ip: "192.168.60.2", network: "WireGuard",
		vpn: true, online: true, uptime: 47 * 60,
	}

	return append(clients, blocked, roadWarrior)
}

func wiredDefaultClients(hardware defaultDevices) []*client {
	core, office, garage := hardware.core, hardware.office, hardware.garage

	return []*client{
		wiredClient("nas", "NAS", "192.168.40.10", "Synology", netServers, core, 26).fixed().traffic(1_840_000, 912_000, 38_400, 4_200, 984),
		wiredClient("homeassistant", "Home Assistant", "192.168.40.20", "Raspberry Pi", netServers, core, 1).fixed().traffic(18_400, 22_900, 96, 140, 984),
		wiredClient("pve1", "Proxmox Node 1", "192.168.40.11", "Intel", netServers, core, 2).fixed().traffic(412_000, 388_000, 5_200, 3_900, 984),
		wiredClient("pve2", "Proxmox Node 2", "192.168.40.12", "Intel", netServers, core, 3).fixed().traffic(96_500, 74_200, 820, 610, 612),
		wiredClient("BRN3C2AF4", "Printer", "192.168.10.40", "Brother", netTrusted, core, 4).fixed().traffic(310, 95, 2, 1, 984),
		wiredClient("hue-bridge", "Hue Bridge", "192.168.20.10", "Signify", netIoT, core, 5).traffic(820, 1_150, 6, 9, 984),
		wiredClient("LGwebOSTV", "TV Living Room", "192.168.20.21", "LG Electronics", netIoT, core, 6).traffic(684_000, 9_800, 24_600, 310, 3.4),
		wiredClient("apple-tv", "Apple TV", "192.168.20.22", "Apple", netIoT, core, 7).traffic(238_000, 4_100, 12, 8, 212),
		wiredClient("cam-front-door", "Camera Front Door", "192.168.20.31", "Reolink", netIoT, core, 9).traffic(2_100, 148_000, 38, 2_800, 984),
		wiredClient("cam-driveway", "Camera Driveway", "192.168.20.32", "Reolink", netIoT, core, 10).traffic(2_300, 171_000, 41, 3_100, 984),
		wiredClient("cam-backyard", "Camera Backyard", "192.168.20.33", "Reolink", netIoT, core, 11).traffic(1_900, 139_000, 36, 2_600, 720),
		wiredClient("intercom", "Intercom", "192.168.20.34", "Akuvox", netIoT, core, 12).traffic(640, 2_900, 4, 12, 984),
		wiredClient("gaming-pc", "Gaming PC", "192.168.10.30", "ASUSTek", netTrusted, core, 19).traffic(523_000, 31_400, 61_500, 2_400, 5.2),
		wiredClient("fronius-symo", "Solar Inverter", "192.168.20.40", "Fronius", netIoT, core, 21).traffic(410, 1_920, 3, 14, 984),
		wiredClient("workstation", "Workstation", "192.168.10.20", "Gigabyte", netTrusted, office, 1).fixed().traffic(291_000, 84_300, 8_900, 1_700, 11.6),
		wiredClient("macbook-pro", "MacBook Pro (Dock)", "192.168.10.21", "Apple", netTrusted, office, 3).traffic(74_200, 21_800, 1_450, 380, 8.1),
		wiredClient("work-laptop", "Work Laptop", "192.168.10.22", "Lenovo", netTrusted, office, 4).traffic(41_700, 12_600, 2_200, 940, 9.4),
		wiredClient("SIP-T54W", "Desk Phone", "192.168.10.45", "Yealink", netTrusted, office, 5).traffic(190, 240, 2, 2, 463),
		wiredClient("pi-lab", "Raspberry Pi Lab", "192.168.40.30", "Raspberry Pi", netServers, office, 6).traffic(6_300, 2_800, 18, 11, 463),
		wiredClient("cam-garage", "Camera Garage", "192.168.20.35", "Reolink", netIoT, garage, 2).traffic(1_700, 96_400, 33, 2_300, 984),
		wiredClient("go-eCharger", "Wallbox", "192.168.20.41", "go-e", netIoT, garage, 5).traffic(120, 310, 1, 2, 984),
		wiredClient("garage-door", "Garage Door", "192.168.20.42", "Meross", netIoT, garage, 6).traffic(64, 88, 1, 1, 984),
	}
}

func wirelessDefaultClients(hardware defaultDevices) []*client {
	living, office, mesh := hardware.livingRoom, hardware.officeAP, hardware.mesh

	return []*client{
		wifiClient("Pixel-9-Pro", "Pixel 9 Pro", "192.168.10.101", "Google", netTrusted, living, ssidMain, radio6, -52, 98).traffic(38_400, 6_200, 4_800, 620, 6.3),
		wifiClient("iPhone", "iPhone 16", "192.168.10.102", "Apple", netTrusted, living, ssidMain, radio5, -58, 96).traffic(29_100, 4_700, 1_900, 240, 4.8),
		wifiClient("iPad", "iPad Air", "192.168.10.103", "Apple", netTrusted, living, ssidMain, radio5, -61, 95).traffic(112_000, 3_900, 9_400, 180, 2.1),
		wifiClient("MacBook-Air", "MacBook Air", "192.168.10.104", "Apple", netTrusted, office, ssidMain, radio6, -49, 99).traffic(58_600, 14_300, 3_300, 870, 7.7),
		wifiClient("ThinkPad-X1", "ThinkPad X1", "192.168.10.105", "Lenovo", netTrusted, office, ssidMain, radio5, -55, 97).traffic(22_400, 8_100, 640, 210, 3.2),
		wifiClient("Galaxy-S25", "Galaxy S25", "192.168.10.106", "Samsung", netTrusted, mesh, ssidMain, radio5, -64, 91).traffic(17_800, 2_600, 1_100, 96, 5.5),
		wifiClient("Apple-Watch", "Apple Watch", "192.168.10.107", "Apple", netTrusted, living, ssidMain, radio24, -59, 94).traffic(410, 130, 2, 1, 13.9),
		wifiClient("kindle", "Kindle", "192.168.10.108", "Amazon", netTrusted, mesh, ssidMain, radio24, -67, 89).traffic(980, 60, 0, 0, 41),
		wifiClient("Nintendo-Switch", "Nintendo Switch", "192.168.20.50", "Nintendo", netIoT, living, ssidIoT, radio24, -60, 92).traffic(46_300, 1_800, 0, 0, 1.4),
		wifiClient("Sonos-Living-Room", "Sonos Living Room", "192.168.20.51", "Sonos", netIoT, living, ssidIoT, radio24, -48, 99).traffic(31_200, 940, 320, 6, 512),
		wifiClient("Sonos-Kitchen", "Sonos Kitchen", "192.168.20.52", "Sonos", netIoT, mesh, ssidIoT, radio24, -57, 95).traffic(14_800, 610, 0, 2, 512),
		wifiClient("Sonos-Office", "Sonos Office", "192.168.20.53", "Sonos", netIoT, office, ssidIoT, radio24, -51, 98).traffic(9_700, 480, 256, 4, 463),
		wifiClient("echo-dot-bedroom", "Echo Dot Bedroom", "192.168.20.54", "Amazon", netIoT, mesh, ssidIoT, radio24, -63, 93).traffic(3_900, 720, 4, 3, 155),
		wifiClient("roborock-s8", "Vacuum", "192.168.20.55", "Roborock", netIoT, living, ssidIoT, radio24, -66, 90).traffic(540, 1_260, 2, 5, 98),
		wifiClient("shellyplug-washer", "Shelly Plug Washer", "192.168.20.60", "Espressif", netIoT, mesh, ssidIoT, radio24, -71, 86).traffic(38, 71, 0, 1, 155),
		wifiClient("shellyplug-dryer", "Shelly Plug Dryer", "192.168.20.61", "Espressif", netIoT, mesh, ssidIoT, radio24, -73, 84).traffic(36, 69, 0, 1, 155),
		wifiClient("esp-weather", "Weather Station", "192.168.20.62", "Espressif", netIoT, living, ssidIoT, radio24, -78, 71).traffic(22, 190, 0, 1, 37),
		wifiClient("tado-bridge", "Thermostat", "192.168.20.63", "tado", netIoT, living, ssidIoT, radio24, -62, 93).traffic(96, 210, 1, 1, 512),
		wifiClient("dishwasher", "Dishwasher", "192.168.20.64", "BSH Hausgeraete", netIoT, mesh, ssidIoT, radio24, -69, 88).traffic(41, 58, 0, 0, 155),
		wifiClient("esp-smartmeter", "Smart Meter Reader", "192.168.20.65", "Espressif", netIoT, living, ssidIoT, radio24, -75, 79).traffic(18, 420, 0, 2, 512),
		wifiClient("oven", "Oven", "192.168.20.66", "Miele", netIoT, mesh, ssidIoT, radio24, -70, 87).traffic(29, 44, 0, 0, 155),
		wifiClient("Guest-iPhone", "", "192.168.30.21", "Apple", netGuest, living, ssidGuest, radio5, -65, 90).asGuest().traffic(2_900, 310, 1_400, 85, 2.6),
		wifiClient("Pixel-8a", "", "192.168.30.22", "Google", netGuest, mesh, ssidGuest, radio5, -70, 83).asGuest().traffic(1_300, 240, 220, 31, 2.4),
		wifiClient("DESKTOP-7Q2K4LM", "", "192.168.30.23", "Intel", netGuest, office, ssidGuest, radio5, -62, 92).asGuest().traffic(4_600, 890, 3_100, 410, 1.9),
	}
}

func defaultApps() []appUsage {
	return []appUsage{
		{name: "Netflix", app: 94, cat: 4, txBytes: 1_300_000_000, rxBytes: 412_000_000_000},
		{name: "YouTube", app: 5, cat: 4, txBytes: 2_900_000_000, rxBytes: 287_000_000_000},
		{name: "Steam", app: 64, cat: 8, txBytes: 1_100_000_000, rxBytes: 196_000_000_000},
		{name: "Backblaze", app: 221, cat: 3, txBytes: 164_000_000_000, rxBytes: 2_200_000_000},
		{name: "Apple iCloud", app: 49, cat: 3, txBytes: 31_000_000_000, rxBytes: 58_000_000_000},
		{name: "Spotify", app: 112, cat: 4, txBytes: 640_000_000, rxBytes: 44_000_000_000},
		{name: "Microsoft Teams", app: 189, cat: 6, txBytes: 14_000_000_000, rxBytes: 22_000_000_000},
		{name: "GitHub", app: 250, cat: 13, txBytes: 3_800_000_000, rxBytes: 19_000_000_000},
		{name: "Home Assistant Cloud", app: 301, cat: 20, txBytes: 2_100_000_000, rxBytes: 1_700_000_000},
		{name: "WireGuard", app: 177, cat: 9, txBytes: 4_400_000_000, rxBytes: 6_900_000_000},
	}
}
