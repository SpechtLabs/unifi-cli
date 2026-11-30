package ports_test

import (
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

func TestCompletion(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		args    []string
		wants   []string
		rejects []string
	}{
		{
			name:    "device names first",
			args:    []string{"ports", "get", ""},
			wants:   []string{"Core Switch\tUSW Pro Max 24 PoE", "Garage Switch"},
			rejects: []string{"NAS"},
		},
		{
			name:    "then the port names of that device",
			args:    []string{"ports", "set", "Core Switch", ""},
			wants:   []string{"NAS", "Camera Driveway", "Uplink UDM"},
			rejects: []string{"Old Printer"},
		},
		{
			name:    "then the poe actions",
			args:    []string{"ports", "poe", "Core Switch", "NAS", ""},
			wants:   []string{"on", "off", "auto", "cycle"},
			rejects: []string{"Camera Driveway"},
		},
		{
			name:  "poe modes",
			args:  []string{"ports", "set", "Core Switch", "NAS", "--poe", ""},
			wants: []string{"auto", "off", "passthrough", "24v"},
		},
		{
			name:    "port profiles",
			args:    []string{"ports", "set", "Core Switch", "NAS", "--profile", ""},
			wants:   []string{"Trunk", "IoT", "Trusted"},
			rejects: []string{"Servers"},
		},
		{
			name:  "networks",
			args:  []string{"ports", "set", "Core Switch", "NAS", "--network", ""},
			wants: []string{"Servers", "IoT", "Management"},
		},
		{
			name:    "nothing after the last argument",
			args:    []string{"ports", "enable", "Core Switch", "NAS", ""},
			rejects: []string{"NAS", "Core Switch"},
		},
		{
			name:  "devices for the device verbs",
			args:  []string{"devices", "restart", ""},
			wants: []string{"AP Living Room\tU7 Pro"},
		},
		{
			name:  "device types",
			args:  []string{"devices", "get", "--type", ""},
			wants: []string{"gateway", "switch", "ap"},
		},
		{
			name:  "event categories",
			args:  []string{"events", "get", "--category", ""},
			wants: []string{"security", "admin"},
		},
		{
			name:  "administrators",
			args:  []string{"users", "describe", ""},
			wants: []string{"admin\tadmin@example.net", "viewer\tviewer@example.net"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := run(t, clitest.New(t), append([]string{"__complete"}, tc.args...)...)
			if result.Code != 0 {
				t.Fatalf("completion failed with exit code %d:\n%s", result.Code, result.Stderr)
			}

			candidates := strings.Split(result.Stdout, "\n")

			for _, want := range tc.wants {
				if !contains(candidates, want) {
					t.Errorf("the candidates lack %q:\n%s", want, result.Stdout)
				}
			}

			for _, reject := range tc.rejects {
				if contains(candidates, reject) {
					t.Errorf("the candidates hold %q, which they should not:\n%s", reject, result.Stdout)
				}
			}

			if !strings.Contains(result.Stdout, ":4") {
				t.Errorf("file completion is not suppressed:\n%s", result.Stdout)
			}
		})
	}
}

// contains reports whether a candidate is, or starts with, the wanted value
// followed by its description.
func contains(candidates []string, wanted string) bool {
	for _, candidate := range candidates {
		if candidate == wanted || strings.HasPrefix(candidate, wanted+"\t") {
			return true
		}
	}

	return false
}
