package resources_test

import (
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/resources"
)

const (
	zoneInternal = "zone-internal"
	zoneIoT      = "zone-iot"
)

func descriptorOf(t *testing.T, kind api.Kind) resource.Descriptor {
	t.Helper()

	descriptor, known := resource.Builtin().Lookup(string(kind))
	if !known {
		t.Fatalf("kind %s is not registered", kind)
	}

	return descriptor
}

func manifestOf(kind api.Kind, name, id string, spec map[string]any) api.Manifest {
	return api.Manifest{
		APIVersion: api.APIVersion, Kind: kind,
		Metadata: api.Metadata{Name: name, Site: "Default", ID: id},
		Spec:     spec,
	}
}

func policies() []api.Manifest {
	policy := func(name, id, action, from, to string, enabled, logging bool) api.Manifest {
		return manifestOf(resource.KindFirewallPolicy, name, id, map[string]any{
			"name": name, "enabled": enabled, "loggingEnabled": logging,
			"action":      map[string]any{"type": action, "allowReturnTraffic": action == "ALLOW"},
			"source":      map[string]any{"zoneId": from},
			"destination": map[string]any{"zoneId": to},
		})
	}

	return []api.Manifest{
		policy("Allow Trusted to IoT", "6f3ae397-d318-428d-a5b7-a589a0ff340e", "ALLOW", zoneInternal, zoneIoT, true, false),
		policy("Block IoT to Internal", "0b4d2d0c-5a53-4d5c-9d0e-1f2a3b4c5d6e", "BLOCK", zoneIoT, zoneInternal, true, true),
		policy("Reject Cameras to Internet", "9c8b7a65-4321-4fed-cba9-876543210fed", "REJECT", zoneIoT, "zone-deleted", false, true),
	}
}

func zoneNames() map[api.Kind]map[string]string {
	return map[api.Kind]map[string]string{
		resource.KindFirewallZone: {zoneInternal: "Internal", zoneIoT: "IoT"},
	}
}

func network() api.Manifest {
	return manifestOf(resource.KindNetwork, "IoT", "58aa7221-fd83-4c68-afe4-d7f9a7cd00cf", map[string]any{
		"name": "IoT", "enabled": true, "vlanId": int64(20), "management": "GATEWAY", "isolationEnabled": true,
		"internetAccessEnabled": true,
		"ipv4Configuration": map[string]any{
			"hostIpAddress": "192.168.20.1", "prefixLength": int64(24),
			"dhcpConfiguration": map[string]any{
				"mode": "SERVER", "leaseTimeSeconds": int64(43200),
				"ipAddressRange": map[string]any{"start": "192.168.20.100", "stop": "192.168.20.254"},
				"dnsServers":     []any{"192.168.20.1", "9.9.9.9"},
			},
		},
	})
}

func voucher() api.Manifest {
	document := manifestOf(resource.KindVoucher, "Babysitter", "c1", map[string]any{
		"name": "Babysitter", "timeLimitMinutes": int64(480), "authorizedGuestLimit": int64(1),
	})
	document.Status = map[string]any{"code": "7720316495", "expired": true, "createdAt": "2026-03-09T20:30:00Z", "authorizedGuestCount": int64(0)}

	return document
}

func TestList(t *testing.T) {
	t.Parallel()

	settings := []api.Manifest{
		manifestOf(resource.KindSetting, "ips", "a1", map[string]any{"key": "ips", "ips_mode": "ips", "honeypot_enabled": false}),
		manifestOf(resource.KindSetting, "mgmt", "a2", map[string]any{"key": "mgmt", "auto_upgrade": true}),
		manifestOf(resource.KindSetting, "x_custom", "a3", map[string]any{"key": "x_custom"}),
	}
	matchingLists := []api.Manifest{
		manifestOf(resource.KindTrafficMatchingList, "Web Ports", "b1", map[string]any{"name": "Web Ports", "type": "PORTS", "items": []any{
			map[string]any{"type": "PORT_NUMBER", "value": int64(80)}, map[string]any{"type": "PORT_NUMBER", "value": int64(443)},
			map[string]any{"type": "PORT_NUMBER_RANGE", "start": int64(8080), "stop": int64(8090)}, map[string]any{"type": "PORT_NUMBER", "value": int64(8443)},
			map[string]any{"type": "PORT_NUMBER", "value": int64(9443)},
		}}),
		manifestOf(resource.KindTrafficMatchingList, "Empty", "b2", map[string]any{"name": "Empty", "type": "IPV4_ADDRESSES", "items": []any{}}),
	}

	vouchers := []api.Manifest{voucher()}
	networkNames := map[api.Kind]map[string]string{resource.KindNetwork: {"net-lan": "LAN", "net-iot": "IoT"}}
	zones := []api.Manifest{
		manifestOf(resource.KindFirewallZone, "Internal", "z1", map[string]any{"name": "Internal", "networkIds": []any{"net-lan", "net-iot"}}),
		manifestOf(resource.KindFirewallZone, "External", "z2", map[string]any{"name": "External", "networkIds": []any{"6f3ae397-wan1", "0b4d2d0c-wan2", "9c8b7a65-wan3"}}),
		manifestOf(resource.KindFirewallZone, "Mixed", "z3", map[string]any{"name": "Mixed", "networkIds": []any{"net-lan", "6f3ae397-wan1", "0b4d2d0c-wan2"}}),
		manifestOf(resource.KindFirewallZone, "Lonely", "z4", map[string]any{"name": "Lonely", "networkIds": []any{"6f3ae397-wan1"}}),
		manifestOf(resource.KindFirewallZone, "Empty", "z5", map[string]any{"name": "Empty", "networkIds": []any{}}),
	}
	networks := []api.Manifest{network(), manifestOf(resource.KindNetwork, "Bridge", "n2", map[string]any{"name": "Bridge", "vlanId": int64(5), "management": "UNMANAGED", "enabled": false})}

	cases := []struct {
		name      string
		theme     theme.Theme
		kind      api.Kind
		manifests []api.Manifest
		width     int
		options   resources.Options
	}{
		{name: "list", theme: tuitest.Theme(), kind: resource.KindFirewallPolicy, manifests: policies(), options: resources.Options{References: zoneNames()}},
		{name: "list-wide", theme: tuitest.Theme(), kind: resource.KindFirewallPolicy, manifests: policies(), options: resources.Options{Wide: true, References: zoneNames()}},
		{name: "list-narrow", theme: tuitest.Theme(), kind: resource.KindFirewallPolicy, manifests: policies(), width: 52, options: resources.Options{References: zoneNames()}},
		{name: "list-ascii", theme: tuitest.ASCIITheme(), kind: resource.KindFirewallPolicy, manifests: policies(), width: 52, options: resources.Options{References: zoneNames()}},
		{name: "list-unresolved", theme: tuitest.Theme(), kind: resource.KindFirewallPolicy, manifests: policies()},
		{name: "list-empty", theme: tuitest.Theme(), kind: resource.KindNetwork},
		{name: "list-nested-lists", theme: tuitest.Theme(), kind: resource.KindTrafficMatchingList, manifests: matchingLists},
		{name: "list-joined-columns", theme: tuitest.Theme(), kind: resource.KindNetwork, manifests: networks},
		{name: "list-joined-columns-wide", theme: tuitest.Theme(), kind: resource.KindNetwork, manifests: networks, options: resources.Options{Wide: true}},
		{name: "list-unresolved-references", theme: tuitest.Theme(), kind: resource.KindFirewallZone, manifests: zones, options: resources.Options{References: networkNames}},
		{name: "list-unresolved-references-wide", theme: tuitest.Theme(), kind: resource.KindFirewallZone, manifests: zones, options: resources.Options{Wide: true, References: networkNames}},
		{name: "list-empty-human-plural", theme: tuitest.Theme(), kind: resource.KindVPNServer},
		{name: "list-status-columns", theme: tuitest.Theme(), kind: resource.KindVoucher, manifests: vouchers},
		{name: "list-settings", theme: tuitest.Theme(), kind: resource.KindSetting, manifests: settings, options: resources.Options{
			NameHeader:   "Key",
			Descriptions: map[string]string{"ips": "CyberSecure: intrusion detection and prevention", "mgmt": "Device management, SSH, auto-updates"},
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tuitest.Golden(t, tc.name, resources.List(tc.theme, descriptorOf(t, tc.kind), tc.manifests, tc.width, tc.options))
		})
	}
}

func TestDescribe(t *testing.T) {
	t.Parallel()

	portForward := manifestOf(resource.KindPortForward, "Minecraft", "65f0c1d2e3a4b5c6d7e8f901", map[string]any{
		"name": "Minecraft", "enabled": false, "proto": "tcp_udp", "dst_port": "25565", "fwd": "192.168.40.30", "note": "",
	})
	radius := manifestOf(resource.KindRadiusProfile, "Default", "65f0c1d2e3a4b5c6d7e8f902", map[string]any{
		"name": "Default", "vlan_enabled": true,
		"auth_servers": []any{map[string]any{"ip": "192.168.1.1", "port": int64(1812)}, map[string]any{"ip": "192.168.1.2", "port": int64(1812)}},
		"acct_servers": []any{},
	})

	cases := []struct {
		name     string
		theme    theme.Theme
		kind     api.Kind
		manifest api.Manifest
		width    int
		options  resources.Options
	}{
		{name: "describe", theme: tuitest.Theme(), kind: resource.KindNetwork, manifest: network()},
		{name: "describe-narrow", theme: tuitest.Theme(), kind: resource.KindNetwork, manifest: network(), width: 44},
		{name: "describe-ascii", theme: tuitest.ASCIITheme(), kind: resource.KindNetwork, manifest: network(), width: 60},
		{name: "describe-internal", theme: tuitest.Theme(), kind: resource.KindPortForward, manifest: portForward},
		{name: "describe-object-lists", theme: tuitest.Theme(), kind: resource.KindRadiusProfile, manifest: radius},
		{name: "describe-status", theme: tuitest.Theme(), kind: resource.KindVoucher, manifest: voucher()},
		{name: "describe-references", theme: tuitest.Theme(), kind: resource.KindFirewallPolicy, manifest: policies()[0], options: resources.Options{References: zoneNames()}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tuitest.Golden(t, tc.name, resources.Describe(tc.theme, descriptorOf(t, tc.kind), tc.manifest, tc.width, tc.options))
		})
	}
}

func TestKinds(t *testing.T) {
	t.Parallel()

	kinds := []resources.Kind{
		{Descriptor: descriptorOf(t, resource.KindNetwork), Verbs: []string{"get", "describe", "create", "set", "edit", "enable", "disable", "delete"}},
		{Descriptor: descriptorOf(t, resource.KindPortProfile), Verbs: []string{"get", "describe", "create", "set", "edit", "delete"}},
		{Descriptor: descriptorOf(t, resource.KindSetting), Verbs: []string{"get", "describe", "set", "edit"}},
	}

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		options resources.Options
	}{
		{name: "kinds", theme: tuitest.Theme()},
		{name: "kinds-wide", theme: tuitest.Theme(), options: resources.Options{Wide: true}},
		{name: "kinds-narrow", theme: tuitest.Theme(), width: 72},
		{name: "kinds-ascii", theme: tuitest.ASCIITheme(), width: 72},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tuitest.Golden(t, tc.name, resources.Kinds(tc.theme, kinds, tc.width, tc.options))
		})
	}
}

func TestFields(t *testing.T) {
	t.Parallel()

	fields := []resources.Field{
		{Label: "Device auto-update", Value: true, Source: "mgmt.auto_upgrade"},
		{Label: "Device update hour", Value: int64(3), Source: "mgmt.auto_upgrade_hour"},
		{Label: "Controller auto-update", Value: false, Source: "super_mgmt.auto_upgrade"},
		{Label: "Release channel", Value: "release", Source: "super_mgmt.update_channel"},
		{Label: "Categories", Value: []any{"emerging-malware", "botcc", "tor"}, Source: "ips.enabled_categories"},
		{Label: "Peer", Value: nil, Source: "shadow_mode.peer_mac"},
	}

	cases := []struct {
		name  string
		theme theme.Theme
		width int
		wide  bool
	}{
		{name: "fields", theme: tuitest.Theme()},
		{name: "fields-wide", theme: tuitest.Theme(), wide: true},
		{name: "fields-narrow", theme: tuitest.Theme(), width: 36},
		{name: "fields-ascii", theme: tuitest.ASCIITheme(), width: 36},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tuitest.Golden(t, tc.name, resources.Fields(tc.theme, "Automatic updates", fields, tc.width, tc.wide))
		})
	}
}

func TestCompact(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		value any
		want  string
	}{
		{name: "nil", value: nil, want: ""},
		{name: "text", value: "GATEWAY", want: "GATEWAY"},
		{name: "integer", value: int64(20), want: "20"},
		{name: "fraction", value: 2.4, want: "2.4"},
		{name: "boolean", value: true, want: "true"},
		{name: "list", value: []any{"a", int64(2), false}, want: "a, 2, false"},
		{name: "typed value", value: map[string]any{"type": "PORT_NUMBER", "value": int64(443)}, want: "443"},
		{name: "range", value: map[string]any{"type": "PORT_NUMBER_RANGE", "start": int64(8080), "stop": int64(8090)}, want: "8080-8090"},
		{name: "endpoint", value: map[string]any{"ip": "192.168.1.1", "port": int64(1812)}, want: "192.168.1.1:1812"},
		{name: "endpoint with a shared secret", value: map[string]any{"ip": "192.168.1.1", "port": int64(1812), "x_secret": "<redacted>"}, want: "192.168.1.1:1812"},
		{name: "only a type", value: map[string]any{"type": "ALL"}, want: "ALL"},
		{name: "object", value: map[string]any{"b": int64(2), "a": "x", "c": true}, want: "a=x b=2 c=true"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := resources.Compact(tc.value); got != tc.want {
				t.Errorf("Compact(%v) = %q, want %q", tc.value, got, tc.want)
			}
		})
	}
}

func TestLookup(t *testing.T) {
	t.Parallel()

	spec := network().Spec

	cases := []struct {
		name    string
		path    string
		want    any
		present bool
	}{
		{name: "top level", path: "vlanId", want: int64(20), present: true},
		{name: "nested", path: "ipv4Configuration.dhcpConfiguration.mode", want: "SERVER", present: true},
		{name: "missing leaf", path: "ipv4Configuration.nope", present: false},
		{name: "through a scalar", path: "vlanId.nope", present: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, present := resources.Lookup(spec, tc.path)
			if present != tc.present || got != tc.want {
				t.Errorf("Lookup(%q) = %v, %t; want %v, %t", tc.path, got, present, tc.want, tc.present)
			}
		})
	}
}

// TestASCIIThemeDrawsOnlyASCII guards the ASCII glyph set: the goldens
// rendered with it must not hold a single non-ASCII rune.
func TestASCIIThemeDrawsOnlyASCII(t *testing.T) {
	t.Parallel()

	componenttest.AssertASCIIGoldens(t)
}
