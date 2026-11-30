package unifi

import (
	"encoding/json"
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

func TestConvertSystemLogEntry(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		raw      string
		fallback api.EventCategory
		want     api.Event
	}{
		{
			name:     "administrator activity stream",
			fallback: api.CategoryAdmin,
			raw: `{"id":"b1","timestamp":1796036811855,"key":"ADMIN_ACCESS","message":"{ADMIN} accessed UniFi Network using the {PLATFORM}. Source IP: {IP}",
				"admin":{"_id":"x","name":"hass","avatar_id":""},"ip":"192.168.0.62","platform":"WEB"}`,
			want: api.Event{
				ID: "b1", Time: time.UnixMilli(1796036811855).UTC(), Category: api.CategoryAdmin, Severity: api.SeverityInfo, Key: "ADMIN_ACCESS",
				Message: "hass accessed UniFi Network using the web. Source IP: 192.168.0.62", Subject: "hass", Actor: "hass",
			},
		},
		{
			name: "roam is about the client",
			raw: `{"id":"b2","timestamp":5,"category":"CLIENT_DEVICES","severity":"LOW","key":"CLIENT_ROAMED","message_raw":"{CLIENT} roamed from {DEVICE_FROM} to {DEVICE_TO}",
				"parameters":{"CLIENT":{"name":"Pixel"},"DEVICE_FROM":{"name":"AP One"},"DEVICE_TO":{"name":"AP Two"}}}`,
			want: api.Event{ID: "b2", Time: time.UnixMilli(5).UTC(), Category: api.CategoryClient, Severity: api.SeverityInfo, Key: "CLIENT_ROAMED", Message: "Pixel roamed from AP One to AP Two", Subject: "Pixel"},
		},
		{
			name: "client connection with an unexplained placeholder",
			raw: `{"id":"a1","timestamp":1773520020000,"category":"CLIENT_DEVICES","subcategory":"WIFI","severity":"LOW","key":"CLIENT_CONNECTED_WIRELESS",
				"type":"GENERAL","status":"NEW","title_raw":"WiFi Client Connected","show_on_dashboard":false,
				"message_raw":"{CLIENT} connected to {WLAN} on {DEVICE}. Connection Info: {WIFI_STATS}. IP: {IP}",
				"parameters":{"CLIENT":{"id":"c1","name":"iPad Air","hostname":"ipad"},"WLAN":{"id":"w1","name":"Nordlicht"},
					"DEVICE":{"id":"d1","name":"AP Living Room","not_actionable":false},"IP":{"name":"192.168.10.103"}}}`,
			want: api.Event{
				ID: "a1", Time: time.UnixMilli(1773520020000).UTC(), Category: api.CategoryClient, Severity: api.SeverityInfo, Key: "CLIENT_CONNECTED_WIRELESS",
				Message: "iPad Air connected to Nordlicht on AP Living Room. Connection Info: {WIFI_STATS}. IP: 192.168.10.103", Subject: "iPad Air",
			},
		},
		{
			name: "administrator activity",
			raw: `{"id":"a2","timestamp":1773520000000,"category":"AUDIT","severity":"LOW","key":"ADMIN_ACCESSED_NETWORK",
				"message_raw":"{ADMIN} accessed UniFi Network using the {PLATFORM}. Source IP: {IP}",
				"parameters":{"ADMIN":{"id":"u1","name":"admin"},"PLATFORM":{"name":"web application"},"IP":{"ip":"192.168.10.20"}}}`,
			want: api.Event{
				ID: "a2", Time: time.UnixMilli(1773520000000).UTC(), Category: api.CategoryAdmin, Severity: api.SeverityInfo, Key: "ADMIN_ACCESSED_NETWORK",
				Message: "admin accessed UniFi Network using the web application. Source IP: 192.168.10.20", Subject: "admin", Actor: "admin",
			},
		},
		{
			name: "title is the fallback message",
			raw:  `{"id":"a3","timestamp":1,"category":"INTERNET_AND_WAN","severity":"MEDIUM","key":"WAN_FAILOVER","title_raw":"{WAN} Failover","parameters":{"WAN":"WAN2"}}`,
			want: api.Event{ID: "a3", Time: time.UnixMilli(1).UTC(), Category: api.CategorySystem, Severity: api.SeverityWarning, Key: "WAN_FAILOVER", Message: "WAN2 Failover"},
		},
		{
			name: "port event without parameters",
			raw:  `{"id":"a4","timestamp":2,"category":"UNIFI_ETHERNET_PORTS","severity":"HIGH","key":"PORT_POE_OVERLOAD","message_raw":"PoE overload on {PORT} of {DEVICE}"}`,
			want: api.Event{ID: "a4", Time: time.UnixMilli(2).UTC(), Category: api.CategoryDevice, Severity: api.SeverityCritical, Key: "PORT_POE_OVERLOAD", Message: "PoE overload on {PORT} of {DEVICE}"},
		},
		{
			name: "odd parameter shapes do not break rendering",
			raw: `{"id":"a5","timestamp":3,"category":"SOMETHING_NEW","severity":"VERY_HIGH","key":"K",
				"message_raw":"{COUNT} of {LIST} for {EMPTY} and {NULL} } stray { brace",
				"parameters":{"COUNT":7,"LIST":["a","b"],"EMPTY":{},"NULL":null}}`,
			want: api.Event{ID: "a5", Time: time.UnixMilli(3).UTC(), Category: api.CategorySystem, Severity: api.SeverityCritical, Key: "K", Message: `7 of ["a","b"] for {EMPTY} and {NULL} } stray { brace`},
		},
		{
			name: "plain message of an older controller",
			raw:  `{"id":"a6","timestamp":4,"category":"SECURITY","severity":"CRITICAL","key":"EVT_IPS_IpsAlert","message":"Blocked something."}`,
			want: api.Event{ID: "a6", Time: time.UnixMilli(4).UTC(), Category: api.CategorySecurity, Severity: api.SeverityCritical, Key: "EVT_IPS_IpsAlert", Message: "Blocked something."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var entry systemLogEntry
			if unmarshalErr := json.Unmarshal([]byte(tc.raw), &entry); unmarshalErr != nil {
				t.Fatal(unmarshalErr)
			}

			if got := convertSystemLogEntry(entry, tc.fallback); got != tc.want {
				t.Errorf("event =\n%+v, want\n%+v", got, tc.want)
			}
		})
	}
}

func TestEventCategory(t *testing.T) {
	t.Parallel()

	cases := []struct {
		category string
		key      string
		want     api.EventCategory
	}{
		{category: "CLIENT_DEVICES", want: api.CategoryClient},
		{category: "AUDIT", want: api.CategoryAdmin},
		{category: "ADMIN_ACTIVITY", want: api.CategoryAdmin},
		{category: "INTERNET_AND_WAN", want: api.CategorySystem},
		{category: "UNIFI_ETHERNET_PORTS", want: api.CategoryDevice},
		{category: "UNIFI_DEVICES", want: api.CategoryDevice},
		{category: "SECURITY", want: api.CategorySecurity},
		{category: "THREAT_MANAGEMENT", want: api.CategorySecurity},
		{category: "UPDATES", want: api.CategoryUpdate},
		{category: "device", want: api.CategoryDevice},
		{category: "NEXT_AI", want: api.CategorySystem},
		{key: "EVT_AD_Login", want: api.CategoryAdmin},
		{key: "EVT_WU_Connected", want: api.CategoryClient},
		{key: "EVT_SW_Lost_Contact", want: api.CategoryDevice},
		{key: "EVT_GW_WANTransition", want: api.CategorySystem},
	}

	for _, tc := range cases {
		if got := eventCategory(tc.category, tc.key); got != tc.want {
			t.Errorf("eventCategory(%q, %q) = %q, want %q", tc.category, tc.key, got, tc.want)
		}
	}
}

func TestLenientWireShapes(t *testing.T) {
	t.Parallel()

	t.Run("availability averages the monitors", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name string
			raw  string
			want float64
		}{
			{name: "monitors", raw: `{"alerting_monitors":[{"availability":100,"target":"1.1.1.1"},{"availability":99,"target":"8.8.8.8"},{"target":"ping.ui.com"}]}`, want: 99.5},
			{name: "group figure", raw: `{"availability":98.5}`, want: 98.5},
			{name: "monitors win over the group figure", raw: `{"availability":50,"alerting_monitors":[{"availability":"97.0"}]}`, want: 97},
			{name: "nothing", raw: `{}`, want: 0},
		}

		for _, tc := range cases {
			var stats uptimeStats
			if unmarshalErr := json.Unmarshal([]byte(tc.raw), &stats); unmarshalErr != nil {
				t.Fatal(unmarshalErr)
			}

			if got := stats.availability(); got != tc.want {
				t.Errorf("%s: availability = %v, want %v", tc.name, got, tc.want)
			}
		}
	})

	t.Run("a port is disabled when either flag says so", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			raw  string
			want bool
		}{
			{raw: `{}`, want: true},
			{raw: `{"enable":true,"enabled":true}`, want: true},
			{raw: `{"enable":false}`, want: false},
			{raw: `{"enabled":false}`, want: false},
			{raw: `{"enable":true,"enabled":false}`, want: false},
		}

		for _, tc := range cases {
			var port legacyPort
			if unmarshalErr := json.Unmarshal([]byte(tc.raw), &port); unmarshalErr != nil {
				t.Fatal(unmarshalErr)
			}

			if got := portEnabled(port); got != tc.want {
				t.Errorf("portEnabled(%s) = %v, want %v", tc.raw, got, tc.want)
			}
		}
	})

	t.Run("provider names come as a string or a list", func(t *testing.T) {
		t.Parallel()

		for raw, want := range map[string]int{`["A","B"]`: 2, `"A"`: 1, `""`: 0, `null`: 0, `7`: 0} {
			var list stringList
			if unmarshalErr := json.Unmarshal([]byte(raw), &list); unmarshalErr != nil || len(list) != want {
				t.Errorf("stringList(%s) = %v (%v), want %d entries", raw, list, unmarshalErr, want)
			}
		}
	})

	t.Run("the dashboard decodes and ranks applications by number", func(t *testing.T) {
		t.Parallel()

		raw := `{"wan_activity":{"network_groups":[{"name":"WAN","isp_name":["Fiber Co"],"isp_asn":[64500]}],
			"total_activity":{"history":[{"timestamp":1000,"avg_rx_rate_bps":8,"avg_tx_rate_bps":4,"avg_latency_ms":5.5,"avg_packet_loss_pct":0.25,"client_count":3},{"timestamp":2000}]}},
			"internet":{"speed_test":{"latest":{"download_mbps":250.5,"upload_mbps":40,"latency_ms":9,"wan_networkgroup":"WAN"}},
				"monitors":[{"wan_networkgroup":"WAN","service_latencies":[{"service_name":"a","latency":10},{"service_name":"b","latency":20}]}]},
			"traffic_identification":{"usage_by_app":[{"application":142,"category":8,"total_bytes":10},{"application":5,"category":4,"total_bytes":30}]},
			"isp_metrics":{"no_stats_reason":"no_data"}}`

		var board dashboard
		if unmarshalErr := json.Unmarshal([]byte(raw), &board); unmarshalErr != nil {
			t.Fatal(unmarshalErr)
		}

		stats := board.series(api.SiteStats{})
		if len(stats.Download) != 1 || stats.Download[0].Value != 8 || stats.Upload[0].Value != 4 || stats.Latency[0].Value != 5.5 || stats.ClientCount[0].Value != 3 {
			t.Errorf("series = %+v", stats)
		}

		apps := board.topApplications()
		if len(apps) != 2 || apps[0] != (api.Usage{Name: "App 4/5", Bytes: 30}) || apps[1].Name != "App 8/142" {
			t.Errorf("applications = %+v", apps)
		}

		wan := board.completeWAN(api.WAN{Name: "WAN", Active: true})
		if wan.ISP != "Fiber Co" || wan.LatencyMs != 15 || wan.DownloadMbps != 250.5 || wan.UploadMbps != 40 || wan.PacketLossPercent != 0 {
			t.Errorf("WAN = %+v", wan)
		}

		if other := board.completeWAN(api.WAN{Name: "WAN2"}); other != (api.WAN{Name: "WAN2"}) {
			t.Errorf("a WAN the dashboard does not mention changed: %+v", other)
		}
	})
}

func TestConvertConsoleUser(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		raw  string
		want api.Admin
	}{
		{
			name: "owner",
			raw:  `{"unique_id":"u1","username":"cedi","full_name":"C","email":"c@example.net","login_time":1773520000,"roles":[{"name":"Owner","system_role":true,"system_key":"owner"}],"scopes":["admin:network-site:all","read:network-site:all"]}`,
			want: api.Admin{ID: "u1", Name: "cedi", Email: "c@example.net", Role: "owner", SuperAdmin: true, LastLogin: time.Unix(1773520000, 0).UTC()},
		},
		{
			name: "custom role with only read scopes",
			raw:  `{"unique_id":"u2","username":"hass","user_email":"h@example.net","roles":[{"name":"Home Assistant","system_role":false,"system_key":"custom_administrator_1b2c"}],"scopes":["read:network-site:all","systemlog:access"]}`,
			want: api.Admin{ID: "u2", Name: "hass", Email: "h@example.net", Role: "readonly"},
		},
		{
			name: "custom role that may write",
			raw:  `{"unique_id":"u3","full_name":"Site Tech","roles":[{"name":"Tech","system_role":false,"system_key":"custom_administrator_9f"}],"scopes":["read:network-site:all","write:network-site:all"]}`,
			want: api.Admin{ID: "u3", Name: "Site Tech", Role: "custom"},
		},
		{
			name: "system role without key, super by name",
			raw:  `{"unique_id":"u4","username":"root","roles":[{"name":"Super Admin","system_role":true}],"scopes":[]}`,
			want: api.Admin{ID: "u4", Name: "root", Role: "super admin", SuperAdmin: true},
		},
		{
			name: "no roles and no scopes",
			raw:  `{"unique_id":"u5","username":"ghost"}`,
			want: api.Admin{ID: "u5", Name: "ghost", Role: "custom"},
		},
	}

	for _, tc := range cases {
		var user consoleUser
		if unmarshalErr := json.Unmarshal([]byte(tc.raw), &user); unmarshalErr != nil {
			t.Fatal(unmarshalErr)
		}

		if got := convertConsoleUser(user); got != tc.want {
			t.Errorf("%s: admin =\n%+v, want\n%+v", tc.name, got, tc.want)
		}
	}
}

func TestModelName(t *testing.T) {
	t.Parallel()

	for code, want := range map[string]string{"UDRULT": "UCG Ultra", "UDMPROMAX": "UDM Pro Max", "USL8LP": "USW Lite 8 PoE", "U7PRO": "U7 Pro", "XYZ123": "XYZ123", "": ""} {
		if got := modelName(code); got != want {
			t.Errorf("modelName(%q) = %q, want %q", code, got, want)
		}
	}

	enriched := enrichDevice(api.Device{MAC: "02:00:00:00:00:01"}, legacyDevice{Model: "UDRULT", Type: "udm", Name: "Gateway"}, relatedNames{})
	if enriched.Model != "UCG Ultra" || enriched.Type != api.DeviceGateway || enriched.Name != "Gateway" {
		t.Errorf("enriched = %+v", enriched)
	}

	kept := enrichDevice(api.Device{Model: "UCG Ultra (official)"}, legacyDevice{Model: "UDRULT"}, relatedNames{})
	if kept.Model != "UCG Ultra (official)" {
		t.Errorf("the official model name was replaced: %q", kept.Model)
	}
}
