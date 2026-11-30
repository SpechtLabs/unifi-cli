package mockcontroller

import "time"

const (
	minute = time.Minute
	day    = 24 * time.Hour
)

// defaultEvents is the system log of the main site, newest first.
func defaultEvents() []agedEvent {
	events := recentEvents()
	events = append(events, lastDayEvents()...)

	return append(events, olderEvents()...)
}

func recentEvents() []agedEvent {
	return []agedEvent{
		ago(3*minute, categoryClient, severityInfo, "EVT_WU_Connected", "iPad Air connected to Nordlicht on AP Living Room (5 GHz).").client("iPad Air").device("AP Living Room"),
		ago(11*minute, categorySecurity, severityCritical, "EVT_IPS_IpsAlert", "Blocked ET SCAN Suspicious inbound to MSSQL port 1433 from 198.51.100.77 to 203.0.113.42.").device("Dream Machine Pro Max"),
		ago(18*minute, categoryClient, severityInfo, "EVT_WG_Connected", "Guest DESKTOP-7Q2K4LM connected to Nordlicht Guest on AP Office.").client("DESKTOP-7Q2K4LM").device("AP Office"),
		ago(26*minute, categoryClient, severityInfo, "EVT_WU_Roam", "Pixel 9 Pro roamed from AP Hallway Mesh to AP Living Room.").client("Pixel 9 Pro").device("AP Living Room"),
		ago(35*minute, categoryAdmin, severityInfo, "EVT_AD_Login", "admin signed in from 192.168.10.20.").by(ownerName),
		ago(47*minute, categoryClient, severityInfo, "EVT_LU_Connected", "Pixel 9 Pro (WireGuard) connected to the WireGuard VPN server.").client("Pixel 9 Pro (WireGuard)"),
		ago(58*minute, categoryDevice, severityCritical, "EVT_AP_Lost_Contact", "AP Garden was disconnected.").device("AP Garden"),
		ago(59*minute, categoryDevice, severityWarning, "EVT_SW_PoeDisconnect", "Port 1 (AP Garden) of Garage Switch stopped supplying PoE.").device("Garage Switch"),
		ago(84*minute, categoryClient, severityInfo, "EVT_LU_Connected", "Nintendo Switch connected to Nordlicht IoT on AP Living Room.").client("Nintendo Switch").device("AP Living Room"),
		ago(102*minute, categorySecurity, severityWarning, "EVT_IPS_IpsAlert", "Detected ET INFO Observed DNS query to a dynamic DNS domain from Vacuum (192.168.20.55).").client("Vacuum"),
		ago(115*minute, categoryClient, severityInfo, "EVT_WG_Connected", "Guest Guest-iPhone connected to Nordlicht Guest on AP Living Room.").client("Guest-iPhone").device("AP Living Room"),
		ago(131*minute, categoryClient, severityInfo, "EVT_WG_AuthorizationEnded", "Voucher \"Weekend guests 1\" authorized Guest-iPhone for 2 days.").client("Guest-iPhone"),
		ago(160*minute, categoryAdmin, severityInfo, "EVT_AD_ConfigChanged", "admin updated firewall/policies \"Reject Cameras to Internet\".").by(ownerName),
		ago(205*minute, categoryClient, severityInfo, "EVT_LU_Connected", "TV Living Room connected to port 6 of Core Switch.").client("TV Living Room").device("Core Switch"),
		ago(250*minute, categorySystem, severityInfo, "EVT_GW_SpeedTest", "Speed test on WAN completed: 942.6 Mbps down, 471.3 Mbps up, 4 ms.").device("Dream Machine Pro Max"),
		ago(312*minute, categoryClient, severityInfo, "EVT_LU_Connected", "Gaming PC connected to port 19 of Core Switch.").client("Gaming PC").device("Core Switch"),
		ago(340*minute, categorySecurity, severityCritical, "EVT_IPS_IpsAlert", "Blocked ET EXPLOIT Possible router RCE attempt from 192.0.2.201 to 203.0.113.42:443.").device("Dream Machine Pro Max"),
		ago(395*minute, categoryClient, severityWarning, "EVT_WU_PoorExperience", "Weather Station has a weak signal (-78 dBm) on AP Living Room.").client("Weather Station").device("AP Living Room"),
		ago(430*minute, categoryUpdate, severityInfo, "EVT_SW_UpgradeAvailable", "Firmware 2.1.8 is available for Office Switch.").device("Office Switch"),
		ago(470*minute, categoryClient, severityInfo, "EVT_LU_Connected", "Workstation connected to port 1 of Office Switch.").client("Workstation").device("Office Switch"),
	}
}

func lastDayEvents() []agedEvent {
	return []agedEvent{
		ago(9*time.Hour, categoryDevice, severityInfo, "EVT_SW_DiscoveredPending", "USW Flex Mini is waiting for adoption.").device("USW Flex Mini"),
		ago(10*time.Hour, categorySystem, severityInfo, "EVT_GW_BackupCompleted", "The weekly configuration backup completed and was uploaded to the cloud."),
		ago(11*time.Hour, categorySecurity, severityWarning, "EVT_IPS_AdBlocked", "Ad blocking filtered 1,284 DNS queries on the Guest network in the last 24 hours."),
		ago(13*time.Hour, categoryClient, severityWarning, "EVT_WC_Blocked", "Unknown ESP Device was blocked from the network.").client("Unknown ESP Device"),
		ago(13*time.Hour+minute, categoryAdmin, severityInfo, "EVT_AD_ClientBlocked", "admin blocked Unknown ESP Device.").by(ownerName).device("Unknown ESP Device"),
		ago(13*time.Hour+9*minute, categorySecurity, severityWarning, "EVT_IPS_NewDevice", "A new device (Espressif, ESP-4F21C0) joined Nordlicht IoT.").client("Unknown ESP Device"),
		ago(15*time.Hour, categoryDevice, severityWarning, "EVT_AP_ChannelChanged", "AP Hallway Mesh changed its 2.4 GHz channel from 6 to 11 because of interference.").device("AP Hallway Mesh"),
		ago(17*time.Hour, categorySystem, severityInfo, "EVT_GW_NightlyBackup", "NAS off-site backup window: upload peaked at 71 Mbps on WAN.").device("Dream Machine Pro Max"),
		ago(17*time.Hour+30*minute, categoryUpdate, severityInfo, "EVT_AP_Upgraded", "AP Living Room was updated from 8.0.59 to 8.0.62.").device("AP Living Room"),
		ago(17*time.Hour+31*minute, categoryUpdate, severityInfo, "EVT_AP_Upgraded", "AP Office was updated from 8.0.59 to 8.0.62.").device("AP Office"),
		ago(17*time.Hour+34*minute, categoryUpdate, severityInfo, "EVT_AP_UpgradeScheduled", "Automatic updates started for 2 devices.").by("system"),
		ago(19*time.Hour, categoryClient, severityInfo, "EVT_WU_Disconnected", "Kindle disconnected from Nordlicht.").client("Kindle"),
		ago(20*time.Hour, categorySecurity, severityCritical, "EVT_IPS_IpsAlert", "Blocked ET TOR Known Tor exit node traffic from 192.0.2.14 to 203.0.113.42.").device("Dream Machine Pro Max"),
		ago(21*time.Hour, categoryAdmin, severityInfo, "EVT_AD_ConfigChanged", "admin created hotspot/vouchers \"Weekend guests 2\".").by(ownerName),
		ago(21*time.Hour+minute, categoryAdmin, severityInfo, "EVT_AD_ConfigChanged", "admin created hotspot/vouchers \"Weekend guests 1\".").by(ownerName),
		ago(22*time.Hour, categoryAdmin, severityInfo, "EVT_AD_Login", "admin signed in from 192.168.10.101.").by(ownerName),
		ago(23*time.Hour, categoryDevice, severityInfo, "EVT_SW_PoeOverload", "Core Switch uses 83.4 W of its 400 W PoE budget.").device("Core Switch"),
	}
}

func olderEvents() []agedEvent {
	return []agedEvent{
		ago(day+2*time.Hour, categorySystem, severityWarning, "EVT_GW_WANTransition", "Internet failed over from WAN (Nordlicht Fiber) to WAN2 (Polarnetz Mobile LTE).").device("Dream Machine Pro Max"),
		ago(day+2*time.Hour-4*minute, categorySystem, severityInfo, "EVT_GW_WANTransition", "Internet returned to WAN (Nordlicht Fiber) after 4 minutes on WAN2.").device("Dream Machine Pro Max"),
		ago(day+5*time.Hour, categoryAdmin, severityInfo, "EVT_AD_Login", "viewer signed in from 192.168.10.22.").by(viewerName),
		ago(day+8*time.Hour, categoryClient, severityInfo, "EVT_LU_Connected", "Raspberry Pi Lab connected to port 6 of Office Switch.").client("Raspberry Pi Lab").device("Office Switch"),
		ago(day+11*time.Hour, categorySecurity, severityWarning, "EVT_IPS_GeoBlocked", "Geo filtering blocked 312 connection attempts from 2 countries in the last 24 hours."),
		ago(2*day, categoryDevice, severityInfo, "EVT_AP_Connected", "AP Hallway Mesh connected wirelessly to AP Living Room.").device("AP Hallway Mesh"),
		ago(2*day+3*minute, categoryDevice, severityWarning, "EVT_AP_Lost_Contact", "AP Hallway Mesh was disconnected.").device("AP Hallway Mesh"),
		ago(2*day+6*time.Hour, categoryAdmin, severityInfo, "EVT_AD_SettingChanged", "admin changed the \"ips\" settings.").by(ownerName),
		ago(3*day, categoryUpdate, severityInfo, "EVT_GW_UpgradeAvailable", "UniFi Network 10.0.162 is available.").device("Dream Machine Pro Max"),
		ago(3*day+4*time.Hour, categorySecurity, severityCritical, "EVT_IPS_IpsAlert", "Blocked ET MALWARE Known command-and-control domain lookup from Vacuum (192.168.20.55).").client("Vacuum"),
		ago(4*day, categoryClient, severityInfo, "EVT_WU_Connected", "Echo Dot Bedroom connected to Nordlicht IoT on AP Hallway Mesh.").client("Echo Dot Bedroom").device("AP Hallway Mesh"),
		ago(5*day, categoryAdmin, severityInfo, "EVT_AD_ConfigChanged", "admin created hotspot/vouchers \"Babysitter\".").by(ownerName),
		ago(6*day, categoryDevice, severityInfo, "EVT_AP_Restarted", "AP Hallway Mesh was restarted by admin.").device("AP Hallway Mesh").by(ownerName),
		ago(6*day+minute, categoryAdmin, severityInfo, "EVT_AD_DeviceRestarted", "admin restarted AP Hallway Mesh.").by(ownerName).device("AP Hallway Mesh"),
		ago(8*day, categorySystem, severityInfo, "EVT_GW_BackupCompleted", "The weekly configuration backup completed and was uploaded to the cloud."),
		ago(9*day, categoryAdmin, severityInfo, "EVT_AD_ConfigChanged", "admin created hotspot/vouchers \"Craftsman\".").by(ownerName),
		ago(12*day, categoryDevice, severityInfo, "EVT_SW_Connected", "Office Switch was connected.").device("Office Switch"),
		ago(19*day, categoryUpdate, severityInfo, "EVT_SW_Upgraded", "Office Switch was updated from 2.1.4 to 2.1.6.").device("Office Switch"),
		ago(23*day, categoryUpdate, severityInfo, "EVT_AP_Upgraded", "AP Hallway Mesh was updated from 6.6.74 to 6.6.77.").device("AP Hallway Mesh"),
		ago(30*day, categoryAdmin, severityInfo, "EVT_AD_AdminInvited", "admin invited viewer as a view-only administrator.").by(ownerName).device(viewerName),
		ago(41*day, categoryUpdate, severityInfo, "EVT_GW_Upgraded", "Dream Machine Pro Max was updated to UniFi OS 4.1.13 and restarted.").device("Dream Machine Pro Max"),
		ago(41*day+10*minute, categoryDevice, severityWarning, "EVT_GW_Restarted", "Dream Machine Pro Max restarted to finish an update.").device("Dream Machine Pro Max"),
		ago(44*day, categorySecurity, severityWarning, "EVT_IPS_HoneypotTriggered", "Port scan from Camera Backyard (192.168.20.33) toward 192.168.20.1 was detected.").client("Camera Backyard"),
	}
}
