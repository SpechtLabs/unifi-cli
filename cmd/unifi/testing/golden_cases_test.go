package golden_test

import (
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

const (
	// contextReadOnly is the context cases add to reach the controller with
	// the read-only API key.
	contextReadOnly = "readonly"

	// contextUnreachable is the context cases add for a controller nothing
	// listens on.
	contextUnreachable = "unreachable"

	// unreachableAddress is a loopback port that refuses connections.
	unreachableAddress = "http://127.0.0.1:1"

	coreSwitch = "Core Switch"
)

// goldenCases returns every golden case, grouped by the part of the command
// tree it pins.
func goldenCases() []goldenCase {
	groups := [][]goldenCase{
		helpCases(),
		errorCases(),
		validationCases(),
		newBehaviorCases(),
		clientCases(),
		deviceCases(),
		portCases(),
		eventCases(),
		monitoringCases(),
		resourceReadCases(),
		resourceWriteCases(),
		settingsCases(),
		manifestCases(),
		contextCases(),
		cliCases(),
		shellCases(),
		colorCases(),
	}

	cases := []goldenCase{}
	for _, group := range groups {
		cases = append(cases, group...)
	}

	return cases
}

// stem turns a command path into the stem of a golden file name.
func stem(path []string) string {
	return strings.Join(path, "-")
}

func helpCases() []goldenCase {
	return []goldenCase{
		{name: "help-root", args: []string{"--help"}},
		{name: "help-no-arguments", args: []string{}},
		{name: "help-clients", args: []string{"clients", "--help"}},
		{name: "help-clients-get", args: []string{"clients", "get", "--help"}},
		{name: "help-ports-set", args: []string{"ports", "set", "--help"}},
		{name: "help-buckle-serve", args: []string{"buckle", "serve", "--help"}},
		{name: "help-networks-create", args: []string{"networks", "create", "--help"}},
		{name: "help-apply", args: []string{"apply", "--help"}},
		{name: "help-login", args: []string{"login", "--help"}},
		{name: "help-command", args: []string{"help", "events", "get"}},
	}
}

func errorCases() []goldenCase {
	readOnly := func(_ *testing.T, env *clitest.Env) { env.AddReadOnlyContext(contextReadOnly) }
	unreachable := func(_ *testing.T, env *clitest.Env) {
		env.AddLocalContext(contextUnreachable, unreachableAddress, "demo-api-key")
	}

	return []goldenCase{
		{name: "error-unknown-command", args: []string{"clinets", "get"}},
		{name: "error-unknown-verb", args: []string{"clients", "gte"}},
		{name: "error-unknown-nested-verb", args: []string{"firewall", "zones", "bogus"}},
		{name: "error-unknown-nested-subject", args: []string{"firewall", "walls", "get"}},
		{name: "error-unknown-flag", args: []string{"clients", "get", "--wirless"}},
		{name: "error-unknown-context", args: []string{"clients", "get", "--context", "nowhere"}},
		{name: "error-unknown-site", args: []string{"clients", "get", "--site", "Mars Base"}},
		{name: "error-bad-filter-field", args: []string{"clients", "get", "--filter", `shape == "round"`}},
		{name: "error-bad-filter-syntax", steps: []step{
			run("clients", "get", "--filter", "type=WIRELESS"),
			run("clients", "get", "--filter", `name ~ "phone"`),
		}},
		{name: "error-bad-sort-key", args: []string{"clients", "get", "--sort", "shoe-size"}},
		{name: "error-bad-output-format", args: []string{"clients", "get", "--output", "xml"}},
		{name: "error-bad-theme", args: []string{"clients", "get", "--theme", "vaporwave"}},
		{name: "error-ambiguous-client", args: []string{"clients", "describe", "Camera"}},
		{name: "error-ambiguous-device", args: []string{"devices", "describe", "AP"}},
		{name: "error-ambiguous-resource", args: []string{"dns", "describe", "nas.home.arpa"}},
		{name: "error-client-not-found", args: []string{"clients", "describe", "Toaster"}},
		{name: "error-device-not-found", args: []string{"devices", "describe", "Attic Switch"}},
		{name: "error-port-not-found", args: []string{"ports", "get", coreSwitch, "Jacuzzi"}},
		{name: "error-port-out-of-range", args: []string{"ports", "get", coreSwitch, "99"}},
		{name: "error-network-not-found", args: []string{"networks", "describe", "Basement"}},
		{name: "error-setting-not-found", args: []string{"settings", "describe", "warp_drive"}},
		{name: "error-missing-argument", args: []string{"clients", "describe"}},
		{name: "error-missing-port-arguments", args: []string{"ports", "rename", coreSwitch}},
		{name: "error-too-many-arguments", args: []string{"version", "please"}},
		{name: "error-apply-without-file", args: []string{"apply"}},
		{name: "error-bad-since", args: []string{"events", "get", "--since", "yesterday-ish"}},
		{name: "error-bad-poe-mode", args: []string{"ports", "poe", coreSwitch, "9", "maybe"}},
		{name: "error-duplicate-network", args: []string{"networks", "create", "IoT", "--vlan", "21", "--subnet", "192.168.21.1/24"}},
		{name: "error-confirmation-without-terminal", args: []string{"devices", "restart", "AP Office"}},
		{name: "error-read-only-key", setup: readOnly, context: contextReadOnly, steps: []step{
			run("clients", "get", "--limit", "3"),
			run("ports", "rename", coreSwitch, "8", "Aquarium"),
			run("networks", "create", "Lab", "--vlan", "50", "--subnet", "192.168.50.1/24"),
			run("devices", "restart", "AP Office", "--yes"),
			run("settings", "set", "mgmt", "--set", "led_enabled=false"),
		}},
		{name: "error-unreachable-controller", setup: unreachable, context: contextUnreachable, steps: []step{
			run("clients", "get"),
		}},
		{name: "error-controller-failure", args: []string{"devices", "get"}, setup: func(_ *testing.T, env *clitest.Env) {
			env.Controller.InjectFailure("/integration/v1/sites/", 500)
		}},
		{name: "error-missing-credentials", args: []string{"clients", "get"}, setup: func(t *testing.T, env *clitest.Env) {
			t.Helper()

			if deleteErr := env.Credentials.Delete(t.Context(), "local"); deleteErr != nil {
				t.Fatalf("remove the stored API key: %v", deleteErr)
			}
		}},
		{name: "error-wrong-api-key", setup: func(_ *testing.T, env *clitest.Env) {
			env.AddLocalContext("stale", env.URL, "revoked-key")
		}, context: "stale", args: []string{"clients", "get"}},
	}
}

// validationCases pin the mistakes the commands catch before anything is
// sent to the controller.
func validationCases() []goldenCase {
	unreachable := func(_ *testing.T, env *clitest.Env) {
		env.AddLocalContext(contextUnreachable, unreachableAddress, "demo-api-key")
	}

	return []goldenCase{
		{name: "error-bad-color-scheme", args: []string{"sites", "get", "--color-scheme", "sepia"}},
		{name: "error-bad-filter-function", steps: []step{
			run("clients", "get", "--filter", `rxBytes > bytes("1GB")`),
			run("clients", "get", "--filter", `rxBytes > size("1GB", "2GB")`),
		}},
		{name: "error-value-out-of-range", steps: []step{
			run("networks", "create", "Too Big", "--vlan", "5000", "--subnet", "192.168.77.1/24"),
			run("settings", "updates", "set", "--hour", "25"),
			run("settings", "cybersecure", "set", "--mode", "paranoid"),
			run("networks", "get"),
		}},
		{name: "error-unknown-field", steps: []step{
			run("networks", "set", "Guest", "--set", "noSuchField=1", "--dry-run"),
		}},
		{name: "error-port-name-taken", steps: []step{
			run("ports", "rename", coreSwitch, "8", "NAS"),
			run("ports", "get", coreSwitch, "NAS", "-o", "yaml"),
		}},
		{name: "error-default-network-is-protected", steps: []step{
			run("networks", "delete", "Default", "--yes"),
			{args: []string{"diff", "-f", "-", "--prune"}, stdin: manifestLab},
			{args: []string{"apply", "-f", "-", "--prune", "--yes"}, stdin: manifestLab},
			run("networks", "get"),
		}},
		{name: "error-manifest-field-type", steps: []step{
			{args: []string{"apply", "-f", "-"}, stdin: "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Network\nmetadata:\n  name: Lab\nspec:\n  vlanId: seventy\n"},
			run("networks", "get", "Lab"),
		}},
		{name: "ctx-describe-unreachable", setup: unreachable, args: []string{"ctx", "describe", contextUnreachable}},
		{name: "settings-unset", steps: []step{
			run("settings", "set", "ntp", "--unset", "ntp_server_2"),
			run("settings", "get", "ntp", "-o", "yaml"),
		}},
		{name: "shell-help", steps: []step{
			run("shell", "-c", "?"),
			run("shell", "-c", "show ?"),
			run("shell", "-c", "conf t", "-c", "?"),
		}},
	}
}

// newBehaviorCases pin behavior that arrived after the first goldens were
// recorded.
func newBehaviorCases() []goldenCase {
	const wifiManifest = "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: WifiBroadcast\nmetadata:\n  name: Nordlicht Shed\nspec:\n" +
		"  type: STANDARD\n  enabled: true\n  network:\n    type: NATIVE\n  securityConfiguration:\n    type: WPA2_PERSONAL\n"

	asciiGlyphs := func(t *testing.T, env *clitest.Env) {
		t.Helper()

		if result := env.Run(t, "config", "set", "glyphs", "ascii"); result.Code != 0 {
			t.Fatalf("select the ASCII glyph set: %s", result.Stderr)
		}
	}

	return []goldenCase{
		{name: "shell-secrets-stay-hidden", steps: []step{
			run("shell", "-c", "configure terminal", "-c", "wifi 'Nordlicht IoT'", "-c", "show"),
			run("shell", "-c", "configure terminal", "-c", "wifi 'Nordlicht IoT'", "-c", "?"),
			run("shell", "-c", "show wifi"),
			run("shell", "-c", "show running-config | include passphrase"),
		}},
		{name: "shell-commit-and-discard", steps: []step{
			{args: []string{"shell"}, stdin: "conf t\nnetwork IoT\nvlan 31\nshow\ncommit\nend\n"},
			run("networks", "get", "IoT"),
			{args: []string{"shell"}, stdin: "conf t\nnetwork IoT\nvlan 32\nabort\nend\n"},
			{args: []string{"shell"}, stdin: "conf t\nnetwork IoT\nvlan 33\nexit\n"},
			{args: []string{"shell"}, stdin: "conf t\nnetwork IoT\nvlan 34\n"},
			run("networks", "get", "IoT"),
		}},
		{name: "shell-json-filter", steps: []step{
			run("shell", "-c", "show clients > clients.txt"),
			run("shell", "-c", "show clients | json", "-o", "json"),
			run("shell", "-c", "show sites | json"),
		}},
		{name: "apply-kind-must-be-singular", steps: []step{
			{args: []string{"apply", "-f", "-"}, stdin: "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: networks\nmetadata:\n  name: Lab\nspec:\n  vlanId: 50\n"},
		}},
		{name: "export-dir-name-collisions", workdir: true, steps: []step{
			run("export", "dns", "--dir", "site"),
			run("diff", "-f", "site", "-R"),
			run("export", "dns", "known-clients", "vouchers", "--dir", "site2"),
		}},
		{name: "unknown-field-and-force", steps: []step{
			run("networks", "set", "Guest", "--set", "isolationEnabld=true"),
			run("networks", "set", "Guest", "--set", "futureField=1", "--force"),
			run("networks", "create", "Lab", "--vlan", "50", "--subnet", "192.168.50.1/24", "--set", "vlanID=51"),
			{args: []string{"apply", "-f", "-"}, stdin: "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Network\nmetadata:\n  name: IoT\nspec:\n  vlanID: 21\n"},
			{args: []string{"apply", "-f", "-", "--force"}, stdin: "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Network\nmetadata:\n  name: IoT\nspec:\n  futureField: 1\n"},
		}},
		{name: "wifi-passphrase-required", steps: []step{
			{args: []string{"apply", "-f", "-"}, stdin: wifiManifest},
			{args: []string{"apply", "-f", "-"}, stdin: wifiManifest + "    passphrase: correct-horse-battery\n"},
			run("wifi", "get", "Nordlicht Shed", "-o", "yaml"),
			run("wifi", "create", "Nordlicht Typed", "--security", "WPA2_PERSONAL", "--set", "securityConfiguration.passphrase=on-the-command-line"),
		}},
		{name: "secret-inside-a-list-refused", steps: []step{
			run("radius", "set", "Default", "--set", "auth_servers.0.x_secret=on-the-command-line"),
			{args: []string{"radius", "set", "Default", "--set-stdin", "auth_servers.0.x_secret"}, stdin: "from-standard-input\n"},
			run("radius", "get", "Default", "-o", "yaml", "--show-secrets"),
		}},
		{name: "ports-huge-range", steps: []step{
			run("ports", "disable", coreSwitch, "1-100000", "--yes"),
			run("ports", "enable", coreSwitch, "0-3"),
			run("ports", "enable", coreSwitch, "5-2"),
			run("ports", "get", coreSwitch, "--filter", "!enabled"),
		}},
		{name: "bool-flag-with-separate-value", steps: []step{
			run("networks", "create", "Lab", "--vlan", "50", "--subnet", "192.168.50.1/24", "--enabled", "false"),
			run("networks", "create", "Lab", "--vlan", "50", "--subnet", "192.168.50.1/24", "--enabled=false"),
			run("networks", "get", "Lab"),
		}},
		{name: "theme-create-edit-delete", themes: true, environ: map[string]string{"EDITOR": "true"}, steps: []step{
			run("theme", "create", "homelab", "--extends", "nord"),
			run("theme", "get"),
			run("theme", "path"),
			run("theme", "create", "homelab"),
			run("theme", "create", "nord"),
			run("theme", "edit", "homelab"),
			run("theme", "use", "homelab"),
			run("theme", "delete", "homelab"),
			run("theme", "delete", "homelab", "--yes"),
			run("theme", "delete", "nord", "--yes"),
			run("theme", "get"),
		}},
		{name: "ctx-rename-entries", steps: []step{
			run("login", "--local", "--address", "<url>", "--api-key", "demo-api-key", "--name", "office"),
			run("ctx", "get"),
			run("ctx", "rename", "office", "work", "--entries"),
			run("ctx", "get"),
			run("sites", "get"),
			run("ctx", "rename", "home", "house", "--entries"),
			run("ctx", "get"),
		}},
		{name: "events-bare", steps: []step{
			run("events"),
			run("events", "--limit", "3"),
		}},
		{name: "ports-get-poe-site-wide", args: []string{"ports", "get", "--poe"}},
		{name: "ports-get-poe-site-wide-json", steps: []step{{args: []string{"ports", "get", "--poe", "-o", "json"}, head: 30}}},
		{name: "devices-restart-several", steps: []step{
			run("devices", "restart", "AP Office", "AP Living Room", "--yes"),
			run("devices", "restart", "AP Office", "Attic Switch", "--yes"),
			run("devices", "restart", "AP Office", "AP Garden", "--yes"),
			run("devices", "restart", "AP Office", "AP Living Room", "--yes", "-o", "json"),
		}},
		{name: "clients-get-wide-columns-100", args: []string{"clients", "get", "-o", "wide", "--limit", "5"}, columns: 100},
		{name: "devices-get-wide-piped", args: []string{"devices", "get", "-o", "wide"}},
		{name: "ascii-ports-get", setup: asciiGlyphs, args: []string{"ports", "get"}, columns: 100},
		{name: "ascii-ports-get-device", setup: asciiGlyphs, args: []string{"ports", "get", "Garage Switch"}},
		{name: "ascii-topology", setup: asciiGlyphs, args: []string{"topology", "--clients"}, columns: 140},
		{name: "ascii-topology-tree", setup: asciiGlyphs, args: []string{"topology", "--layout", "tree"}},
		{name: "ascii-dashboard-once", setup: asciiGlyphs, args: []string{"dashboard", "--once"}, columns: 120},
		{name: "ascii-devices-get", setup: asciiGlyphs, args: []string{"devices", "get"}},
	}
}

func clientCases() []goldenCase {
	return []goldenCase{
		{name: "clients-get", args: []string{"clients", "get"}},
		{name: "clients-get-wide", args: []string{"clients", "get", "-o", "wide"}},
		{name: "clients-get-columns-80", args: []string{"clients", "get"}, columns: 80},
		{name: "clients-get-json", args: []string{"clients", "get", "--limit", "2", "-o", "json"}},
		{name: "clients-get-yaml", args: []string{"clients", "get", "--wired", "--limit", "2", "-o", "yaml"}},
		{name: "clients-get-wireless-by-signal", args: []string{"clients", "get", "--wireless", "--sort", "signal"}},
		{name: "clients-get-network-wide", args: []string{"clients", "get", "--network", "IoT", "-o", "wide"}},
		{name: "clients-get-filter", args: []string{"clients", "get", "--filter", "experience < 90"}},
		{name: "clients-get-filter-contains", args: []string{"clients", "get", "--filter", `name contains "camera"`}},
		{name: "clients-get-usage-top", args: []string{"clients", "get", "--sort", "usage", "--limit", "5"}},
		{name: "clients-get-reverse", args: []string{"clients", "get", "--sort", "name", "--reverse", "--limit", "5"}},
		{name: "clients-get-guests", args: []string{"clients", "get", "--guests"}},
		{name: "clients-get-blocked-empty", args: []string{"clients", "get", "--blocked"}},
		{name: "clients-get-one", args: []string{"clients", "get", "NAS"}},
		{name: "clients-get-one-yaml", args: []string{"clients", "get", "NAS", "-o", "yaml"}},
		{name: "clients-describe-wired", args: []string{"clients", "describe", "NAS"}},
		{name: "clients-describe-wireless", args: []string{"clients", "describe", "Galaxy S25"}},
		{name: "clients-describe-by-ip", args: []string{"clients", "describe", "192.168.20.22"}},
		{name: "clients-describe-json", args: []string{"clients", "describe", "Apple TV", "-o", "json"}},
		{name: "clients-block-unblock", steps: []step{
			run("clients", "block", "Apple TV", "--yes"),
			run("clients", "get", "--blocked"),
			run("clients", "describe", "Apple TV"),
			run("clients", "unblock", "Apple TV"),
			run("clients", "get", "--blocked"),
		}},
		{name: "clients-reconnect", args: []string{"clients", "reconnect", "Galaxy S25"}},
		{name: "clients-forget", steps: []step{
			run("clients", "forget", "Dishwasher", "--yes"),
			run("clients", "get", "Dishwasher"),
		}},
		{name: "clients-lake", context: clitest.ContextLake, args: []string{"clients", "get"}},
		{name: "clients-cloud", context: clitest.ContextCloud, args: []string{"clients", "get", "--limit", "5"}},
		{name: "clients-site-flag", args: []string{"clients", "get", "--site", "Lake House"}},
	}
}

func deviceCases() []goldenCase {
	return []goldenCase{
		{name: "devices-get", args: []string{"devices", "get"}},
		{name: "devices-get-wide", args: []string{"devices", "get", "-o", "wide"}},
		{name: "devices-get-json", args: []string{"devices", "get", "--type", "gateway", "-o", "json"}},
		{name: "devices-get-switches", args: []string{"devices", "get", "--type", "switch"}},
		{name: "devices-get-offline", args: []string{"devices", "get", "--offline"}},
		{name: "devices-get-pending", args: []string{"devices", "get", "--pending"}},
		{name: "devices-get-upgradable-wide", args: []string{"devices", "get", "--upgradable", "-o", "wide"}},
		{name: "devices-get-sort-cpu", args: []string{"devices", "get", "--sort", "cpu", "--limit", "3"}},
		{name: "devices-get-filter", args: []string{"devices", "get", "--filter", "clients > 5"}},
		{name: "devices-get-one-yaml", args: []string{"devices", "get", "AP Office", "-o", "yaml"}},
		{name: "devices-describe-gateway", args: []string{"devices", "describe", "Dream Machine Pro Max"}},
		{name: "devices-describe-switch", args: []string{"devices", "describe", coreSwitch}},
		{name: "devices-describe-ap", args: []string{"devices", "describe", "AP Living Room"}},
		{name: "devices-describe-offline", args: []string{"devices", "describe", "AP Garden"}},
		{name: "devices-describe-by-ip-json", args: []string{"devices", "describe", "192.168.1.1", "-o", "json"}},
		{name: "devices-restart", args: []string{"devices", "restart", "AP Office", "--yes"}},
		{name: "devices-locate", steps: []step{
			run("devices", "locate", "Office Switch"),
			run("devices", "locate", "Office Switch", "--off"),
		}},
		{name: "devices-adopt", steps: []step{
			run("devices", "adopt", "USW Flex Mini"),
			run("devices", "get", "--pending"),
		}},
		{name: "devices-forget", steps: []step{
			run("devices", "forget", "AP Garden", "--yes"),
			run("devices", "get", "--type", "ap"),
		}},
		{name: "devices-upgrade", steps: []step{
			run("devices", "upgrade", "Office Switch", "--yes"),
			run("devices", "upgrade", "AP Office", "--yes"),
			run("devices", "upgrade"),
		}},
		{name: "devices-upgrade-all", args: []string{"devices", "upgrade", "--all", "--yes"}},
		{name: "devices-lake", context: clitest.ContextLake, args: []string{"devices", "get"}},
	}
}

func portCases() []goldenCase {
	return []goldenCase{
		{name: "ports-get", args: []string{"ports", "get"}},
		{name: "ports-get-columns-80", args: []string{"ports", "get"}, columns: 80},
		{name: "ports-get-device", args: []string{"ports", "get", coreSwitch}},
		{name: "ports-get-device-wide", args: []string{"ports", "get", coreSwitch, "-o", "wide"}},
		{name: "ports-get-device-poe", args: []string{"ports", "get", coreSwitch, "--poe"}},
		{name: "ports-get-device-down", args: []string{"ports", "get", coreSwitch, "--down"}},
		{name: "ports-get-device-filter", args: []string{"ports", "get", coreSwitch, "--filter", "speedMbps < 1000 && up"}},
		{name: "ports-get-gateway", args: []string{"ports", "get", "Dream Machine Pro Max"}},
		{name: "ports-get-one", args: []string{"ports", "get", coreSwitch, "NAS"}},
		{name: "ports-get-one-by-number-yaml", args: []string{"ports", "get", coreSwitch, "17", "-o", "yaml"}},
		{name: "ports-get-poe-json", args: []string{"ports", "get", "Garage Switch", "--poe", "-o", "json"}},
		{name: "ports-get-access-point", args: []string{"ports", "get", "AP Office"}},
		{name: "ports-rename", steps: []step{
			run("ports", "rename", coreSwitch, "8", "Aquarium"),
			run("ports", "get", coreSwitch, "Aquarium"),
			run("ports", "rename", coreSwitch, "Aquarium", "Port 8"),
		}},
		{name: "ports-poe", steps: []step{
			run("ports", "poe", coreSwitch, "Camera Driveway", "off", "--yes"),
			run("ports", "get", coreSwitch, "--filter", `name contains "Camera"`),
			run("ports", "poe", coreSwitch, "9-11", "auto"),
			run("ports", "poe", coreSwitch, "Intercom", "cycle", "--yes"),
			run("ports", "poe", coreSwitch, "NAS", "off"),
		}},
		{name: "ports-poe-needs-confirmation", args: []string{"ports", "poe", coreSwitch, "Camera Driveway", "off"}},
		{name: "ports-cycle", args: []string{"ports", "cycle", coreSwitch, "9-11", "--yes"}},
		{name: "ports-disable-enable", steps: []step{
			run("ports", "disable", coreSwitch, "20,22", "--yes"),
			run("ports", "get", coreSwitch, "--filter", "!enabled"),
			run("ports", "enable", coreSwitch, "20,22,Spare"),
			run("ports", "get", coreSwitch, "--filter", "!enabled"),
		}},
		{name: "ports-disable-uplink-refused", steps: []step{
			run("ports", "disable", coreSwitch, "Uplink UDM", "--yes"),
			run("ports", "disable", coreSwitch, "24-26", "--yes"),
			run("ports", "set", coreSwitch, "25", "--disable", "--yes"),
			run("ports", "get", coreSwitch, "25"),
		}},
		{name: "ports-set", steps: []step{
			run("ports", "set", coreSwitch, "8", "--name", "Camera Porch", "--profile", "IoT", "--poe", "auto"),
			run("ports", "get", coreSwitch, "Camera Porch"),
			run("ports", "set", "Office Switch", "7", "--network", "Trusted"),
			run("ports", "set", coreSwitch, "8"),
			run("ports", "set", coreSwitch, "8", "--profile", "Nonexistent"),
			run("ports", "set", coreSwitch, "8", "--enable", "--disable"),
		}},
	}
}

func eventCases() []goldenCase {
	return []goldenCase{
		{name: "events-get", args: []string{"events", "get"}},
		{name: "events-get-wide", args: []string{"events", "get", "--limit", "10", "-o", "wide"}},
		{name: "events-get-json", args: []string{"events", "get", "--limit", "3", "-o", "json"}},
		{name: "events-get-columns-80", args: []string{"events", "get", "--limit", "10"}, columns: 80},
		{name: "events-get-security", args: []string{"events", "get", "--category", "security", "--limit", "10"}},
		{name: "events-get-audit", args: []string{"events", "get", "--audit", "--since", "7d"}},
		{name: "events-get-since-severity", args: []string{"events", "get", "--since", "2h", "--severity", "warning"}},
		{name: "events-get-since-date", args: []string{"events", "get", "--since", "2026-03-10", "--limit", "5"}},
		{name: "events-get-filter", args: []string{"events", "get", "--filter", `subject == "AP Garden"`, "-o", "wide"}},
		{name: "events-get-critical", args: []string{"events", "get", "--severity", "critical"}},
		{name: "events-get-empty", args: []string{"events", "get", "--since", "1s"}},
		{name: "events-lake", context: clitest.ContextLake, args: []string{"events", "get", "--limit", "5"}},
	}
}

func monitoringCases() []goldenCase {
	return []goldenCase{
		{name: "dashboard-once-120", args: []string{"dashboard", "--once"}, columns: 120},
		{name: "dashboard-once-80", args: []string{"dashboard", "--once"}, columns: 80},
		{name: "dashboard-once-piped", args: []string{"dashboard"}},
		{name: "dashboard-widgets", args: []string{"dashboard", "--once", "--widget", "traffic", "--widget", "clients"}, columns: 100},
		{name: "dashboard-other-widgets", columns: 120, args: []string{
			"dashboard", "--once", "--widget", "wans", "--widget", "poe", "--widget", "networks",
			"--widget", "wifi-experience", "--widget", "top-apps", "--widget", "ports",
		}},
		{name: "dashboard-unknown-widget", args: []string{"dashboard", "--once", "--widget", "weather"}},
		{name: "dashboard-list-widgets", args: []string{"dashboard", "--list-widgets"}},
		{name: "dashboard-json", steps: []step{{args: []string{"dashboard", "-o", "json"}, head: 80}}},
		{name: "dashboard-watch-without-terminal", args: []string{"dashboard", "--watch"}},
		{name: "dashboard-lake", context: clitest.ContextLake, args: []string{"dashboard", "--once"}, columns: 120},
		{name: "dashboard-cloud", context: clitest.ContextCloud, args: []string{"dashboard", "--once", "--widget", "isp"}, columns: 120},
		{name: "topology", args: []string{"topology"}, columns: 140},
		{name: "topology-clients", args: []string{"topology", "--clients"}, columns: 200},
		{name: "topology-tree", args: []string{"topology", "--layout", "tree"}},
		{name: "topology-tree-clients", args: []string{"topology", "--layout", "tree", "--clients"}},
		{name: "topology-narrow", args: []string{"topology"}, columns: 60},
		{name: "topology-piped", args: []string{"topology"}},
		{name: "topology-yaml", steps: []step{{args: []string{"topology", "-o", "yaml"}, head: 80}}},
		{name: "topology-lake", context: clitest.ContextLake, args: []string{"topology", "--clients"}, columns: 120},
	}
}

// resourceSubjects are the command paths of the configuration kinds that all
// share the get/describe/create/set/delete verbs.
func resourceSubjects() [][]string {
	return [][]string{
		{"acls"}, {"ddns"}, {"dns"},
		{"firewall", "groups"}, {"firewall", "policies"}, {"firewall", "zones"},
		{"internet"}, {"known-clients"}, {"networks"}, {"port-forwards"}, {"port-profiles"},
		{"radius"}, {"routes"}, {"settings"},
		{"traffic", "lists"}, {"traffic", "routes"}, {"traffic", "rules"},
		{"vouchers"},
		{"vpn", "clients"}, {"vpn", "servers"}, {"vpn", "site-to-site"},
		{"wifi"},
	}
}

func resourceReadCases() []goldenCase {
	cases := []goldenCase{}

	for _, subject := range resourceSubjects() {
		cases = append(cases,
			goldenCase{name: stem(subject) + "-get", args: append(clonePath(subject), "get")},
			goldenCase{name: stem(subject) + "-get-wide", args: append(clonePath(subject), "get", "-o", "wide")},
		)
	}

	return append(cases,
		goldenCase{name: "networks-get-yaml", args: []string{"networks", "get", "-o", "yaml"}},
		goldenCase{name: "networks-get-one-json", args: []string{"networks", "get", "IoT", "-o", "json"}},
		goldenCase{name: "networks-get-filter-sort", args: []string{"networks", "get", "--filter", "vlanId >= 20", "--sort", "vlan", "--reverse"}},
		goldenCase{name: "networks-describe", args: []string{"networks", "describe", "IoT"}},
		goldenCase{name: "networks-lake", context: clitest.ContextLake, args: []string{"networks", "get"}},
		goldenCase{name: "wifi-describe", args: []string{"wifi", "describe", "Nordlicht"}},
		goldenCase{name: "wifi-get-yaml-redacted", args: []string{"wifi", "get", "Nordlicht", "-o", "yaml"}},
		goldenCase{name: "wifi-get-yaml-show-secrets", args: []string{"wifi", "get", "Nordlicht", "-o", "yaml", "--show-secrets"}},
		goldenCase{name: "wifi-describe-show-secrets-text", args: []string{"wifi", "describe", "Nordlicht IoT", "--show-secrets"}},
		goldenCase{name: "firewall-policies-describe", args: []string{"firewall", "policies", "get", "-o", "yaml", "--filter", "!enabled"}},
		goldenCase{name: "firewall-zones-describe", args: []string{"firewall", "zones", "describe", "Internal"}},
		goldenCase{name: "port-profiles-describe-json", args: []string{"port-profiles", "describe", "IoT", "-o", "json"}},
		goldenCase{name: "traffic-rules-describe", args: []string{"traffic", "rules", "describe", "Kids bedtime"}},
		goldenCase{name: "dns-describe-by-id", steps: []step{
			run("dns", "get", "--filter", `name == "nas.home.arpa"`, "-o", "wide"),
		}},
		goldenCase{name: "vpn-servers-get-yaml", args: []string{"vpn", "servers", "get", "-o", "yaml"}},
		goldenCase{name: "radius-get-json-show-secrets", args: []string{"radius", "get", "-o", "json", "--show-secrets"}},
		goldenCase{name: "vouchers-describe", args: []string{"vouchers", "describe", "Babysitter"}},
		goldenCase{name: "known-clients-describe", args: []string{"known-clients", "describe", "02:1e:5d:cc:03:57"}},
		goldenCase{name: "internet-describe", args: []string{"internet", "describe", "Nordlicht Fiber"}},
		goldenCase{name: "users-get", args: []string{"users", "get"}},
		goldenCase{name: "users-get-wide", args: []string{"users", "get", "-o", "wide"}},
		goldenCase{name: "users-get-one-yaml", args: []string{"users", "get", "admin", "-o", "yaml"}},
		goldenCase{name: "users-describe", args: []string{"users", "describe", "viewer@example.net"}},
		goldenCase{name: "resources-get", args: []string{"resources", "get"}},
		goldenCase{name: "resources-get-wide", args: []string{"resources", "get", "-o", "wide"}},
		goldenCase{name: "resources-get-official", args: []string{"resources", "get", "--api", "official"}},
		goldenCase{name: "resources-get-one-yaml", args: []string{"resources", "get", "Network", "-o", "yaml"}},
		goldenCase{name: "resources-get-by-plural", args: []string{"resources", "get", "wifi-broadcasts"}},
	)
}

// clonePath copies a command path so that appending to it never aliases the
// table it came from.
func clonePath(path []string) []string {
	return append([]string{}, path...)
}

func resourceWriteCases() []goldenCase {
	return []goldenCase{
		{name: "networks-create-set-delete", steps: []step{
			run("networks", "create", "Lab", "--vlan", "50", "--subnet", "192.168.50.1/24"),
			run("networks", "get", "Lab", "-o", "yaml"),
			run("networks", "set", "Lab", "--vlan", "51", "--dry-run"),
			run("networks", "set", "Lab", "--vlan", "51", "--set", "isolationEnabled=true"),
			run("networks", "set", "Lab", "--vlan", "51"),
			run("networks", "disable", "Lab"),
			run("networks", "disable", "Lab", "--yes"),
			run("networks", "disable", "Lab", "--yes"),
			run("networks", "get"),
			run("networks", "enable", "Lab"),
			run("networks", "delete", "Lab"),
			run("networks", "delete", "Lab", "--yes"),
			run("networks", "delete", "Lab", "--yes"),
			run("networks", "get"),
		}},
		{name: "networks-create-from-stdin", steps: []step{
			{args: []string{"networks", "create", "-f", "-"}, stdin: "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Network\nmetadata:\n  name: Workshop\nspec:\n  vlanId: 60\n  management: GATEWAY\n  enabled: true\n  ipv4Configuration:\n    hostIpAddress: 192.168.60.1\n    prefixLength: 24\n"},
			run("networks", "describe", "Workshop"),
		}},
		{name: "networks-set-unset", steps: []step{
			run("networks", "set", "Guest", "--set", "isolationEnabled=false", "--set", "internetAccessEnabled=false"),
			run("networks", "set", "Guest", "--unset", "isolationEnabled"),
			run("networks", "get", "Guest", "-o", "wide"),
			run("networks", "set", "Guest", "--set", "missing-equals"),
			run("networks", "set", "Guest"),
		}},
		{name: "networks-delete-several", steps: []step{
			run("networks", "delete", "Guest", "Basement", "--yes"),
			run("networks", "delete", "Guest", "Servers", "--yes"),
			run("networks", "get"),
		}},
		{name: "wifi-create-disable", steps: []step{
			run("wifi", "create", "Nordlicht Lab", "--security", "WPA2_PERSONAL", "--network", "Trusted"),
			{args: []string{"wifi", "create", "Nordlicht Lab", "--security", "WPA2_PERSONAL", "--network", "Trusted", "--passphrase-stdin"}, stdin: "short\n"},
			{args: []string{"wifi", "create", "Nordlicht Lab", "--security", "WPA2_PERSONAL", "--network", "Trusted", "--passphrase-stdin"}, stdin: "correct-horse-battery\n"},
			run("wifi", "create", "Nordlicht Open", "--security", "OPEN", "--network", "Guest"),
			run("wifi", "describe", "Nordlicht Lab"),
			run("wifi", "disable", "Nordlicht Guest"),
			run("wifi", "disable", "Nordlicht Guest", "--yes"),
			run("wifi", "get"),
		}},
		{name: "port-profiles-crud", steps: []step{
			run("port-profiles", "create", "Cameras", "--set", "forward=native", "--set", "poe_mode=auto"),
			run("port-profiles", "set", "Cameras", "--set", "poe_mode=off"),
			run("port-profiles", "get"),
			run("port-profiles", "delete", "Cameras", "--yes"),
		}},
		{name: "traffic-rules-crud", steps: []step{
			run("traffic", "rules", "enable", "Kids bedtime"),
			run("traffic", "rules", "create", "Block gaming at night", "--set", "action=BLOCK", "--set", "matching_target=INTERNET"),
			run("traffic", "rules", "get"),
			run("traffic", "rules", "delete", "Block gaming at night", "--yes"),
			run("traffic", "rules", "disable", "Kids bedtime", "--yes"),
		}},
		{name: "dns-ambiguous-with-id", steps: []step{
			run("dns", "disable", "nas.home.arpa"),
			run("dns", "delete", "nas.home.arpa", "--yes"),
		}},
		{name: "vouchers-create-delete", steps: []step{
			run("vouchers", "create", "Party", "--set", "timeLimitMinutes=600"),
			run("vouchers", "get"),
			run("vouchers", "delete", "Craftsman", "--yes"),
		}},
		{name: "known-clients-set", steps: []step{
			run("known-clients", "set", "02:1e:5d:cc:03:57", "--set", "note=Zigbee and Hue lights"),
			run("known-clients", "describe", "02:1e:5d:cc:03:57", "-o", "yaml"),
		}},
		{name: "secrets-redacted", steps: []step{
			run("wifi", "set", "Nordlicht IoT", "--set", "securityConfiguration.passphrase=on-the-command-line"),
			{args: []string{"wifi", "set", "Nordlicht IoT", "--passphrase-stdin"}, stdin: "correct-horse-battery\n"},
			run("wifi", "get", "Nordlicht IoT", "-o", "yaml"),
			run("wifi", "get", "Nordlicht IoT", "-o", "json", "--show-secrets"),
			run("wifi", "describe", "Nordlicht IoT", "--show-secrets"),
			{args: []string{"export", "wifi-broadcasts"}, save: true},
			{args: []string{"apply", "-f", "-"}, pipe: true},
			run("export", "wifi-broadcasts", "--show-secrets"),
			run("settings", "set", "mgmt", "--set", "x_ssh_password=on-the-command-line"),
			{args: []string{"settings", "set", "mgmt", "--set-stdin", "x_ssh_password"}, stdin: "tr0ub4dor\n"},
			run("settings", "get", "mgmt", "-o", "yaml"),
			run("settings", "describe", "mgmt", "-o", "json", "--show-secrets"),
		}},
		{name: "resource-edit-without-changes", environ: map[string]string{"EDITOR": "true"}, args: []string{"networks", "edit", "IoT"}},
	}
}

func settingsCases() []goldenCase {
	return []goldenCase{
		{name: "settings-get-one-yaml", args: []string{"settings", "get", "mgmt", "-o", "yaml"}},
		{name: "settings-get-one-show-secrets", args: []string{"settings", "get", "mgmt", "-o", "yaml", "--show-secrets"}},
		{name: "settings-describe", args: []string{"settings", "describe", "mgmt"}},
		{name: "settings-describe-json", args: []string{"settings", "describe", "ips", "-o", "json"}},
		{name: "settings-set", steps: []step{
			run("settings", "set", "mgmt", "--set", "led_enabled=false", "--dry-run"),
			run("settings", "set", "mgmt", "--set", "led_enabled=false"),
			run("settings", "set", "mgmt", "--set", "led_enabled=false"),
			run("settings", "management", "get"),
			run("settings", "set", "ntp", "--set", "ntp_server_1=pool.ntp.org", "--set", "ntp_server_3=time.cloudflare.com"),
			run("settings", "describe", "ntp"),
		}},
		{name: "settings-management", steps: []step{
			run("settings", "management", "get"),
			run("settings", "management", "get", "-o", "wide"),
			run("settings", "management", "get", "-o", "json"),
			run("settings", "management", "set", "--led=false", "--ssh=true", "--dry-run"),
			run("settings", "management", "set", "--led=false", "--ssh-username", "ops"),
			run("settings", "management", "set"),
		}},
		{name: "settings-updates", steps: []step{
			run("settings", "updates", "get"),
			run("settings", "updates", "get", "-o", "wide"),
			run("settings", "updates", "set", "--devices=true", "--hour", "3"),
			run("settings", "updates", "set", "--hour", "4", "--controller=true"),
			run("settings", "updates", "get", "-o", "yaml"),
		}},
		{name: "settings-cybersecure", steps: []step{
			run("settings", "cybersecure", "get"),
			run("settings", "cybersecure", "set", "--mode", "ips", "--ad-blocking=true"),
			run("settings", "cybersecure", "set", "--mode", "ids", "--honeypot=true"),
			run("settings", "cybersecure", "get", "-o", "wide"),
		}},
		{name: "settings-ha", steps: []step{
			run("settings", "ha", "get"),
			run("settings", "ha", "set", "--enabled=true", "--failover-delay", "15"),
			run("settings", "ha", "get", "-o", "yaml"),
		}},
		{name: "settings-lake", context: clitest.ContextLake, args: []string{"settings", "management", "get"}},
	}
}

const manifestLab = `apiVersion: network.unifi.specht-labs.de/v1alpha1
kind: Network
metadata:
  name: Lab
spec:
  vlanId: 50
  management: GATEWAY
  enabled: true
  ipv4Configuration:
    hostIpAddress: 192.168.50.1
    prefixLength: 24
---
apiVersion: network.unifi.specht-labs.de/v1alpha1
kind: Network
metadata:
  name: IoT
spec:
  vlanId: 21
`

func manifestCases() []goldenCase {
	return []goldenCase{
		{name: "export", args: []string{"export"}},
		{name: "export-networks-json", args: []string{"export", "networks", "-o", "json"}},
		{name: "export-kinds", args: []string{"export", "wifi-broadcasts", "PortProfile", "Setting"}},
		{name: "export-keep-ids-system", args: []string{"export", "firewall-zones", "--keep-ids", "--include-system"}},
		{name: "export-show-secrets", args: []string{"export", "wifi-broadcasts", "radius-profiles", "--show-secrets"}},
		{name: "export-all-sites", args: []string{"export", "networks", "--all-sites"}},
		{name: "export-vouchers", args: []string{"export", "vouchers"}},
		{name: "export-unknown-kind", args: []string{"export", "toasters"}},
		{name: "export-lake", context: clitest.ContextLake, args: []string{"export", "networks", "wifi-broadcasts"}},
		{name: "export-file-and-dir", workdir: true, steps: []step{
			run("export", "networks", "--file", "site.yaml"),
			run("diff", "-f", "site.yaml"),
			run("export", "networks", "port-profiles", "--dir", "config"),
			run("diff", "-f", "config", "-R", "-o", "wide"),
			run("diff", "-f", "config"),
		}},
		{name: "export-apply-is-a-no-op", steps: []step{
			{args: []string{"export"}, head: 4, save: true},
			{args: []string{"apply", "-f", "-"}, pipe: true},
			{args: []string{"export"}, head: 4, save: true},
			{args: []string{"diff", "-f", "-"}, pipe: true},
			{args: []string{"export"}, head: 4, save: true},
			{args: []string{"apply", "-f", "-", "--prune", "--yes", "-o", "wide"}, pipe: true},
		}},
		{name: "export-apply-other-site", steps: []step{
			{args: []string{"export", "networks"}, head: 4, save: true},
			{args: []string{"diff", "-f", "-", "--site", "Lake House"}, pipe: true},
			{args: []string{"export", "networks"}, head: 4, save: true},
			{args: []string{"apply", "-f", "-", "--site", "Lake House"}, pipe: true},
			run("networks", "get", "--site", "Lake House"),
		}},
		{name: "diff-apply", steps: []step{
			{args: []string{"diff", "-f", "-"}, stdin: manifestLab},
			{args: []string{"apply", "-f", "-", "--dry-run"}, stdin: manifestLab},
			{args: []string{"apply", "-f", "-"}, stdin: manifestLab},
			{args: []string{"diff", "-f", "-"}, stdin: manifestLab},
			{args: []string{"apply", "-f", "-", "-o", "wide"}, stdin: manifestLab},
			run("networks", "get"),
		}},
		{name: "diff-apply-json", steps: []step{
			{args: []string{"diff", "-f", "-", "-o", "json"}, stdin: manifestLab},
			{args: []string{"apply", "-f", "-", "-o", "json"}, stdin: manifestLab},
			{args: []string{"apply", "-f", "-", "-o", "yaml"}, stdin: manifestLab},
		}},
		{name: "apply-prune", steps: []step{
			{args: []string{"export", "port-profiles"}, head: 4, save: true},
			run("port-profiles", "create", "Cameras", "--set", "forward=native", "--set", "poe_mode=auto"),
			{args: []string{"diff", "-f", "-"}, pipe: true},
			{args: []string{"diff", "-f", "-", "--prune"}, pipe: true},
			{args: []string{"apply", "-f", "-", "--prune"}, pipe: true},
			{args: []string{"apply", "-f", "-", "--prune", "--dry-run"}, pipe: true},
			{args: []string{"apply", "-f", "-", "--prune", "--yes"}, pipe: true},
			{args: []string{"apply", "-f", "-", "--prune", "--yes"}, pipe: true},
			run("port-profiles", "get"),
		}},
		{name: "apply-invalid-manifests", workdir: true, steps: []step{
			{args: []string{"apply", "-f", "-"}, stdin: "kind: Network\nmetadata:\n  name: [not, a, name\n"},
			{args: []string{"apply", "-f", "-"}, stdin: "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Toaster\nmetadata:\n  name: Breakfast\nspec: {}\n"},
			{args: []string{"apply", "-f", "-"}, stdin: "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Network\nspec:\n  vlanId: 50\n"},
			{args: []string{"apply", "-f", "-"}, stdin: "apiVersion: v9\nkind: Network\nmetadata:\n  name: Lab\nspec:\n  vlanId: 50\n"},
			{args: []string{"apply", "-f", "-"}, stdin: ""},
			run("apply", "-f", "missing.yaml"),
			{args: []string{"diff", "-f", "-"}, stdin: "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Network\nmetadata:\n  name: Lab\n  site: Mars Base\nspec:\n  vlanId: 50\n"},
		}},
	}
}

func contextCases() []goldenCase {
	return []goldenCase{
		{name: "ctx-get", args: []string{"ctx", "get"}},
		{name: "ctx-get-wide", args: []string{"ctx", "get", "-o", "wide"}},
		{name: "ctx-get-json", args: []string{"ctx", "get", "-o", "json"}},
		{name: "ctx-get-one", args: []string{"ctx", "get", "lake"}},
		{name: "ctx-current", steps: []step{
			run("ctx", "current"),
			run("ctx", "current", "-o", "json"),
			run("ctx", "current", "--context", "lake"),
		}},
		{name: "ctx-describe", args: []string{"ctx", "describe"}},
		{name: "ctx-describe-offline-yaml", args: []string{"ctx", "describe", "lake", "--offline", "-o", "yaml"}},
		{name: "ctx-describe-cloud", args: []string{"ctx", "describe", "cloud"}},
		{name: "ctx-use", steps: []step{
			run("ctx", "use", "lake"),
			run("ctx", "get"),
			run("clients", "get"),
			run("ctx", "use", "lake"),
			run("ctx", "use", "nowhere"),
			run("ctx", "use"),
		}},
		{name: "ctx-set", steps: []step{
			run("ctx", "set", "--site", "Lake House"),
			run("ctx", "set", "--site", "Mars Base"),
			run("ctx", "set", "lake", "--name", "cabin"),
			run("ctx", "set", "cabin", "--controller", "udm-cloud", "--account", "demo", "--offline"),
			run("ctx", "set", "cabin", "--controller", "nonexistent"),
			run("ctx", "set"),
			run("ctx", "get"),
		}},
		{name: "ctx-rename", steps: []step{
			run("ctx", "rename", "home", "house"),
			run("ctx", "current"),
			run("ctx", "rename", "house", "lake"),
			run("ctx", "rename", "nowhere", "somewhere"),
			run("ctx", "get"),
		}},
		{name: "ctx-delete", steps: []step{
			run("ctx", "delete", "lake"),
			run("ctx", "delete", "lake", "--yes"),
			run("ctx", "delete", "cloud", "--yes"),
			run("ctx", "delete", "home", "--yes"),
			run("ctx", "get"),
			run("clients", "get"),
			run("prompt"),
			run("prompt", "--check"),
		}},
		{name: "logout", steps: []step{
			run("logout"),
			run("logout", "--yes"),
			run("ctx", "get"),
			run("logout", "nowhere", "--yes"),
			run("logout", "--all", "--yes"),
			run("ctx", "get"),
			run("logout", "--yes"),
		}},
		{name: "sites-get", args: []string{"sites", "get"}},
		{name: "sites-get-wide", args: []string{"sites", "get", "-o", "wide"}},
		{name: "sites-get-one-json", args: []string{"sites", "get", "Lake House", "-o", "json"}},
		{name: "sites-get-lake", context: clitest.ContextLake, args: []string{"sites", "get"}},
		{name: "sites-use", steps: []step{
			run("sites", "use", "lakehouse"),
			run("sites", "get"),
			run("ctx", "get"),
			run("sites", "use", "default", "--context", "lake"),
			run("sites", "use", "Mars Base"),
		}},
		{name: "consoles-local-account", args: []string{"consoles", "get"}},
		{name: "consoles-get", context: clitest.ContextCloud, args: []string{"consoles", "get"}},
		{name: "consoles-get-wide", context: clitest.ContextCloud, args: []string{"consoles", "get", "-o", "wide"}},
		{name: "consoles-get-json", context: clitest.ContextCloud, args: []string{"consoles", "get", "-o", "json"}},
		{name: "consoles-describe", context: clitest.ContextCloud, args: []string{"consoles", "describe", "Dream Machine Pro Max"}},
		{name: "cloud-devices-and-writes", context: clitest.ContextCloud, steps: []step{
			run("devices", "get"),
			run("ports", "rename", coreSwitch, "8", "Aquarium"),
			run("networks", "get"),
			run("sites", "get"),
		}},
		{name: "login-non-interactive", steps: []step{
			run("login", "--local", "--address", "<url>", "--api-key", "demo-api-key", "--name", "second", "--site", "Lake House"),
			run("ctx", "get"),
			run("login", "--local", "--address", "<url>", "--api-key", "wrong-key", "--name", "third"),
			{args: []string{"login", "--cloud-address", "<url>/cloud", "--api-key-stdin", "--console", "Dream Machine Pro Max", "--name", "via-cloud", "--no-switch"}, stdin: "demo-api-key\n"},
			run("login", "--local"),
			run("login"),
			run("ctx", "get", "-o", "wide"),
		}},
	}
}

func cliCases() []goldenCase {
	return []goldenCase{
		{name: "version", args: []string{"version"}},
		{name: "version-json", args: []string{"version", "-o", "json"}},
		{name: "version-flag", args: []string{"--version"}},
		{name: "prompt", steps: []step{
			run("prompt"),
			run("prompt", "show"),
			run("prompt", "--format", "{context} · {site} @ {controller} as {account}"),
			run("prompt", "show", "--context", "lake", "--format", "{context}/{site}"),
			run("prompt", "show", "-o", "json"),
			run("prompt", "--check"),
			run("prompt", "--format", "{nonsense}"),
		}},
		{name: "prompt-init-starship", args: []string{"prompt", "init", "starship"}},
		{name: "prompt-init-zsh", args: []string{"prompt", "init", "zsh"}},
		{name: "prompt-init-unknown", args: []string{"prompt", "init", "tcsh"}},
		{name: "completion-bash", steps: []step{{args: []string{"completion", "bash"}, head: 3}}},
		{name: "completion-zsh", steps: []step{{args: []string{"completion", "zsh"}, head: 3}}},
		{name: "completion-fish", steps: []step{{args: []string{"completion", "fish"}, head: 3}}},
		{name: "completion-unknown-shell", args: []string{"completion", "tcsh"}},
		{name: "complete-names", steps: []step{
			run("__complete", "clients", "describe", "Ca"),
			run("__complete", "devices", "describe", ""),
			run("__complete", "ports", "set", coreSwitch, "N"),
			run("__complete", "networks", "describe", ""),
			run("__complete", "--context", ""),
			run("__complete", "--site", ""),
			run("__complete", "--theme", ""),
			run("__complete", "--output", ""),
			run("__complete", "clients", "get", "--sort", ""),
			run("__complete", "ctx", "use", ""),
			run("__complete", "settings", "describe", "m"),
			run("__complete", "export", ""),
		}},
		{name: "config-get", args: []string{"config", "get"}},
		{name: "config-get-json", args: []string{"config", "get", "-o", "json"}},
		{name: "config-get-set", steps: []step{
			run("config", "get", "theme"),
			run("config", "set", "theme", "nord"),
			run("config", "get", "theme"),
			run("config", "set", "theme", "vaporwave"),
			run("config", "set", "output", "xml"),
			run("config", "set", "dashboard.refresh", "soon"),
			run("config", "set", "dashboard.refresh", "10s"),
			run("config", "set", "prompt.format", "{context} · {site}"),
			run("config", "set", "telemetry.otlpEndpoint", ""),
			run("config", "set", "favorite.color", "blue"),
			run("config", "get", "favorite.color"),
			run("config", "get", "log.level", "-o", "json"),
			run("config", "get"),
			run("prompt"),
		}},
		{name: "config-output-preference", steps: []step{
			run("config", "set", "output", "json"),
			run("sites", "get"),
			run("sites", "get", "-o", "text"),
		}},
		{name: "config-view", args: []string{"config", "view"}},
		{name: "config-view-json", args: []string{"config", "view", "-o", "json"}},
		{name: "config-path", args: []string{"config", "path"}},
		{name: "config-path-json", args: []string{"config", "path", "-o", "json"}},
		{name: "config-schema-config", args: []string{"config", "schema", "config"}},
		{name: "config-schema-theme", steps: []step{{args: []string{"config", "schema", "theme"}, head: 12}}},
		{name: "config-schema-unknown", args: []string{"config", "schema", "manifest"}},
		{name: "theme-get", args: []string{"theme", "get"}},
		{name: "theme-get-json", args: []string{"theme", "get", "-o", "json"}},
		{name: "theme-get-one", args: []string{"theme", "get", "nord"}},
		{name: "theme-path", args: []string{"theme", "path"}},
		{name: "theme-use", steps: []step{
			run("theme", "use", "nord"),
			run("theme", "get"),
			run("theme", "use", "vaporwave"),
			run("config", "get", "theme"),
		}},
		{name: "theme-preview", args: []string{"theme", "preview", "nord"}, columns: 120},
		{name: "theme-preview-all", args: []string{"theme", "preview", "--all"}, columns: 120},
	}
}

func shellCases() []goldenCase {
	return []goldenCase{
		{name: "shell-show", args: []string{"shell", "-c", "show interfaces 'Core Switch'"}},
		{name: "shell-exec-commands", steps: []step{
			run("shell", "-c", "show version"),
			run("shell", "-c", "show clients"),
			run("shell", "-c", "sh dev"),
			run("shell", "-c", "show networks"),
			{args: []string{"shell", "-c", "show running-config"}, head: 60},
		}},
		{name: "shell-configure-port", steps: []step{
			run("shell", "-c", "conf t", "-c", "interface 'Core Switch' NAS", "-c", "poe off"),
			run("shell", "-c", "configure terminal", "-c", "interface 'Core Switch' 8", "-c", "name Aquarium", "-c", "end", "-c", "show interfaces 'Core Switch' Aquarium"),
			run("ports", "get", coreSwitch, "Aquarium"),
		}},
		{name: "shell-script-on-stdin", steps: []step{
			{args: []string{"shell"}, stdin: "conf t\nnetwork IoT\nvlan 30\ncommit\nend\nshow networks\n"},
			run("networks", "get", "IoT"),
		}},
		{name: "shell-script-stops-at-failure", steps: []step{
			{args: []string{"shell"}, stdin: "show clock\nfrobnicate the widgets\nshow version\n"},
			run("shell", "-c", "conf t", "-c", "interface 'Core Switch' Jacuzzi", "-c", "poe off"),
			run("shell", "-c", "sh"),
			run("shell", "-c", "s"),
		}},
		{name: "shell-needs-confirmation", steps: []step{
			run("shell", "-c", "reload 'AP Office'"),
			run("shell", "--yes", "-c", "reload 'AP Office'"),
		}},
		{name: "shell-lake", context: clitest.ContextLake, args: []string{"shell", "-c", "show devices"}},
	}
}

func colorCases() []goldenCase {
	return []goldenCase{
		{name: "color-devices-get", ansi: true, args: []string{"devices", "get"}},
		{name: "color-ports-get-device", ansi: true, args: []string{"ports", "get", "Garage Switch"}, columns: 100},
		{name: "color-clients-nord-light", ansi: true, args: []string{"clients", "get", "--wireless", "--limit", "6", "--theme", "nord", "--color-scheme", "light"}},
		{name: "color-error", ansi: true, args: []string{"clients", "describe", "Toaster"}},
		{name: "color-dashboard-dracula", ansi: true, args: []string{"dashboard", "--once", "--widget", "health", "--widget", "devices", "--theme", "dracula"}, columns: 100},
		{name: "color-no-color-wins", environ: map[string]string{"NO_COLOR": "1"}, args: []string{"devices", "get", "--type", "ap"}},
		{name: "color-json-stays-plain", ansi: true, args: []string{"sites", "get", "-o", "json"}},
	}
}
