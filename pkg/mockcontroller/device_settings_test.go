package mockcontroller_test

import (
	"net/http"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
)

func TestDeviceNetworkConfig(t *testing.T) {
	t.Parallel()

	static := map[string]any{"type": "static", "ip": "192.168.1.9", "netmask": "255.255.255.0", "gateway": "192.168.1.1"}

	tests := []struct {
		name   string
		config any
		want   int
		wantIP string
	}{
		{name: "static", config: static, want: 200, wantIP: "192.168.1.9"},
		{name: "dhcp", config: map[string]any{"type": "dhcp"}, want: 200},
		{name: "static without a gateway", config: map[string]any{"type": "static", "ip": "192.168.1.9", "netmask": "255.255.255.0"}, want: 400},
		{name: "unknown type", config: map[string]any{"type": "carrier pigeon"}, want: 400},
		{name: "not an object", config: "dhcp", want: 400},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			harness := newHarness(t)
			device := harness.data(http.MethodGet, "/proxy/network/api/s/default/stat/device", nil)[0]
			id, _ := device["_id"].(string)

			status, payload := harness.call(http.MethodPut, "/proxy/network/api/s/default/rest/device/"+id, mockcontroller.DefaultAPIKey,
				map[string]any{"config_network": test.config})
			if status != test.want {
				t.Fatalf("status = %d, want %d: %s", status, test.want, payload)
			}

			stored := harness.data(http.MethodGet, "/proxy/network/api/s/default/stat/device", nil)[0]
			if test.wantIP != "" && stored["ip"] != test.wantIP {
				t.Errorf("ip = %v, want %s", stored["ip"], test.wantIP)
			}
		})
	}
}
