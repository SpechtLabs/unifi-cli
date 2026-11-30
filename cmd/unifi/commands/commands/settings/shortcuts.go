package settings

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// The setting keys the shortcuts read and write.
const (
	keyManagement      = "mgmt"
	keySuperManagement = "super_mgmt"
	keyCyberSecure     = "ips"
	keyShadowMode      = "shadow_mode"
)

// fieldAutoUpgrade is the automatic update switch, which the device and the
// controller settings both have.
const fieldAutoUpgrade = "auto_upgrade"

// shortcuts returns the named areas of the settings.
func shortcuts() []resourcecmd.Shortcut {
	return []resourcecmd.Shortcut{updates(), cyberSecure(), highAvailability(), management()}
}

// updates covers the automatic updates of devices and of the controller.
func updates() resourcecmd.Shortcut {
	return resourcecmd.Shortcut{
		Use:     "updates",
		Aliases: []string{"update", "upgrades"},
		Short:   "Show or change automatic updates",
		Long: "Show or change how updates are installed: whether devices and the Network\n" +
			"application update themselves, at which hour, and from which release\n" +
			"channel. The values live in the settings `mgmt` (devices) and `super_mgmt`\n" +
			"(controller).",
		Title:      "Automatic updates",
		Noun:       "automatic updates",
		SetExample: "--devices=true --hour 3",
		Fields: []resourcecmd.ShortcutField{
			{Object: keyManagement, Path: fieldAutoUpgrade, Label: "Device auto-update", Flag: "devices", Type: resourcecmd.Bool, Usage: "whether devices install firmware updates on their own"},
			{Object: keyManagement, Path: "auto_upgrade_hour", Label: "Device update hour", Flag: "hour", Type: resourcecmd.Int, Range: resourcecmd.Between(0, 23), Usage: "hour of the day at which devices update"},
			{Object: keySuperManagement, Path: fieldAutoUpgrade, Label: "Controller auto-update", Flag: "controller", Type: resourcecmd.Bool, Usage: "whether the Network application updates on its own"},
			{Object: keySuperManagement, Path: "auto_upgrade_hour", Label: "Controller update hour", Flag: "controller-hour", Type: resourcecmd.Int, Range: resourcecmd.Between(0, 23), Usage: "hour of the day at which the application updates"},
			{Object: keySuperManagement, Path: "update_channel", Label: "Release channel", Flag: "channel", Usage: "release channel updates come from, such as release"},
		},
	}
}

// cyberSecure covers intrusion detection and prevention.
func cyberSecure() resourcecmd.Shortcut {
	return resourcecmd.Shortcut{
		Use:     "cybersecure",
		Aliases: []string{"ips", "ids"},
		Short:   "Show or change CyberSecure (IDS/IPS)",
		Long: "Show or change CyberSecure: intrusion detection (ids) and prevention\n" +
			"(ips), the threat categories it watches for, ad blocking, DNS filtering and\n" +
			"the honeypot. The values live in the setting `ips`.\n\n" +
			"The protected networks are a list of network IDs; change it with\n" +
			"`unifi settings edit ips`.",
		Title:      "CyberSecure",
		Noun:       "CyberSecure",
		SetExample: "--mode ips --ad-blocking=true",
		Fields: []resourcecmd.ShortcutField{
			{Object: keyCyberSecure, Path: "ips_mode", Label: "Mode", Flag: "mode", Usage: "detection mode", Enum: []string{"disabled", "ids", "ips", "ipsInline"}},
			{Object: keyCyberSecure, Path: "enabled_categories", Label: "Categories", Flag: "categories", Type: resourcecmd.StringList, Usage: "threat categories to watch for"},
			{Object: keyCyberSecure, Path: "enabled_networks", Label: "Protected networks", Reference: resource.KindNetworkConf},
			{Object: keyCyberSecure, Path: "ad_blocking_enabled", Label: "Ad blocking", Flag: "ad-blocking", Type: resourcecmd.Bool, Usage: "whether ads are blocked by DNS"},
			{Object: keyCyberSecure, Path: "dns_filtering", Label: "DNS filtering", Flag: "dns-filtering", Type: resourcecmd.Bool, Usage: "whether DNS content filtering is on"},
			{Object: keyCyberSecure, Path: "honeypot_enabled", Label: "Honeypot", Flag: "honeypot", Type: resourcecmd.Bool, Usage: "whether the internal honeypot is on"},
			{Object: keyCyberSecure, Path: "memory_optimized", Label: "Memory optimized", Flag: "memory-optimized", Type: resourcecmd.Bool, Usage: "whether a smaller signature set is used to save memory"},
		},
	}
}

// highAvailability covers shadow mode.
func highAvailability() resourcecmd.Shortcut {
	return resourcecmd.Shortcut{
		Use:     "ha",
		Aliases: []string{"high-availability", "shadow-mode"},
		Short:   "Show or change high availability (shadow mode)",
		Long: "Show or change high availability: shadow mode pairs two gateways so that\n" +
			"the secondary takes over when the primary fails. The values live in the\n" +
			"setting `shadow_mode`.",
		Title:      "High availability",
		Noun:       "high availability",
		SetExample: "--enabled=true --failover-delay 15",
		Fields: []resourcecmd.ShortcutField{
			{Object: keyShadowMode, Path: "enabled", Label: "Enabled", Flag: "enabled", Type: resourcecmd.Bool, Usage: "whether shadow mode is on"},
			{Object: keyShadowMode, Path: "role", Label: "Role", Flag: "role", Usage: "role of this gateway in the pair, such as primary"},
			{Object: keyShadowMode, Path: "peer_mac", Label: "Peer", Flag: "peer", Usage: "MAC address of the other gateway"},
			{Object: keyShadowMode, Path: "sync_interval_seconds", Label: "Sync interval (s)", Flag: "sync-interval", Type: resourcecmd.Int, Usage: "seconds between configuration syncs"},
			{Object: keyShadowMode, Path: "failover_delay_seconds", Label: "Failover delay (s)", Flag: "failover-delay", Type: resourcecmd.Int, Usage: "seconds the primary must be gone before the secondary takes over"},
			{Object: keyShadowMode, Path: "vrrp_id", Label: "VRRP ID", Flag: "vrrp-id", Type: resourcecmd.Int, Usage: "VRRP group the pair uses"},
		},
	}
}

// management covers how the controller manages devices.
func management() resourcecmd.Shortcut {
	return resourcecmd.Shortcut{
		Use:     "management",
		Aliases: []string{"mgmt"},
		Short:   "Show or change device management",
		Long: "Show or change how the controller manages the site's devices: status\n" +
			"LEDs, alerts, SSH access to the devices and optional features. The values\n" +
			"live in the setting `mgmt`.\n\n" +
			"The device SSH password is never passed as a flag; set it with\n" +
			"`unifi settings edit mgmt`.",
		Title:      "Device management",
		Noun:       "device management",
		SetExample: "--led=false --ssh=true",
		Fields: []resourcecmd.ShortcutField{
			{Object: keyManagement, Path: "led_enabled", Label: "Status LEDs", Flag: "led", Type: resourcecmd.Bool, Usage: "whether the devices' status LEDs are lit"},
			{Object: keyManagement, Path: "alert_enabled", Label: "Alerts", Flag: "alerts", Type: resourcecmd.Bool, Usage: "whether the controller raises alerts"},
			{Object: keyManagement, Path: "x_ssh_enabled", Label: "Device SSH", Flag: "ssh", Type: resourcecmd.Bool, Usage: "whether devices accept SSH"},
			{Object: keyManagement, Path: "x_ssh_username", Label: "SSH user", Flag: "ssh-username", Usage: "user name for SSH on the devices"},
			{Object: keyManagement, Path: "x_ssh_auth_password_enabled", Label: "SSH password login", Flag: "ssh-password-auth", Type: resourcecmd.Bool, Usage: "whether SSH accepts passwords, not only keys"},
			{Object: keyManagement, Path: fieldAutoUpgrade, Label: "Device auto-update"},
			{Object: keyManagement, Path: "advanced_feature_enabled", Label: "Advanced features", Flag: "advanced-features", Type: resourcecmd.Bool, Usage: "whether advanced features are shown and usable"},
			{Object: keyManagement, Path: "direct_connect_enabled", Label: "Direct remote connect", Flag: "direct-connect", Type: resourcecmd.Bool, Usage: "whether remote access may connect directly"},
			{Object: keyManagement, Path: "wifiman_enabled", Label: "WiFiman", Flag: "wifiman", Type: resourcecmd.Bool, Usage: "whether the WiFiman speed test server is on"},
			{Object: keyManagement, Path: "outdoor_mode_enabled", Label: "Outdoor mode", Flag: "outdoor-mode", Type: resourcecmd.Bool, Usage: "whether outdoor access points use outdoor channels"},
			{Object: keyManagement, Path: "boot_sound", Label: "Boot sound", Flag: "boot-sound", Type: resourcecmd.Bool, Usage: "whether devices play a sound when they boot"},
			{Object: keyManagement, Path: "debug_tools_enabled", Label: "Debug tools", Flag: "debug-tools", Type: resourcecmd.Bool, Usage: "whether the devices' debug tools are available"},
		},
	}
}
