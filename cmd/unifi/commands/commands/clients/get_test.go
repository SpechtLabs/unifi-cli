package clients_test

import (
	"strings"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

func TestGet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		columns  string
		args     []string
		wantCode int
		wants    []string
		rejects  []string
	}{
		{
			name:  "lists clients with how they are connected",
			args:  []string{"clients", "get"},
			wants: []string{"NAME", "CONNECTION", "NETWORK", "UPLINK", "EXPERIENCE", "NAS", "wired", "Core Switch #26", "WiFi 5 GHz", "WiFi 2.4 GHz"},
		},
		{
			name:    "a narrow terminal loses the uplink and the network before it shortens names",
			columns: "80",
			args:    []string{"clients", "get"},
			wants:   []string{"NAME", "IP", "CONNECTION", "Camera Front Door", "Camera Driveway"},
			rejects: []string{"UPLINK", "NETWORK", "Camera …"},
		},
		{
			name:    "wide shows everything in full, however narrow the terminal",
			columns: "80",
			args:    []string{"clients", "get", "--output", "wide"},
			wants:   []string{"UPLINK", "MAC", "VENDOR", "SIGNAL", "USAGE", "CONNECTED", "Camera Front Door", "Core Switch #26"},
		},
		{
			name:    "filter by a number",
			args:    []string{"clients", "get", "--filter", "signalDbm<-70"},
			wants:   []string{"WiFi"},
			rejects: []string{" wired "},
		},
		{
			name:     "a word where a number belongs",
			args:     []string{"clients", "get", "--filter", "signalDbm<loud"},
			wantCode: 1,
			wants:    []string{"The filter term `signalDbm<loud` cannot be applied.", `"signalDbm" is a number, and "loud" is not.`, "`signalDbm<10`"},
		},
		{
			name:     "a bare empty value",
			args:     []string{"clients", "get", "--filter", "name="},
			wantCode: 1,
			wants:    []string{"The filter term `name=` cannot be applied.", "The value is missing.", "`name=\"\"`"},
		},
		{
			name:  "a quoted empty value is a value",
			args:  []string{"clients", "get", "--filter", `hostname=""`, "--limit", "3"},
			wants: []string{"NAME"},
		},
		{
			name:     "an unknown field",
			args:     []string{"clients", "get", "--filter", "flavor=mint"},
			wantCode: 1,
			wants:    []string{`The filter refers to the unknown field "flavor".`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			if tc.columns != "" {
				env.Environment["COLUMNS"] = tc.columns
			}

			result := run(t, env, tc.args...)
			expect(t, result, tc.wantCode, tc.wants...)

			for _, reject := range tc.rejects {
				if strings.Contains(result.Stdout, reject) {
					t.Errorf("the output holds %q, which it should not:\n%s", reject, result.Stdout)
				}
			}
		})
	}
}

func TestFiltersAreValidatedEverywhere(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		args  []string
		wants []string
	}{
		{
			name:  "devices, a word where a number belongs",
			args:  []string{"devices", "get", "--filter", "cpuPercent>hot"},
			wants: []string{"The filter term `cpuPercent>hot` cannot be applied.", `"cpuPercent" is a number`},
		},
		{
			name:  "devices, a bare empty value",
			args:  []string{"devices", "get", "--filter", "model="},
			wants: []string{"The filter term `model=` cannot be applied."},
		},
		{
			name:  "devices, a word where a duration belongs",
			args:  []string{"devices", "get", "--filter", "uptime>long"},
			wants: []string{"The filter term `uptime>long` cannot be applied."},
		},
		{
			name:  "ports, a word where a number belongs",
			args:  []string{"ports", "get", "Core Switch", "--filter", "speedMbps<slow"},
			wants: []string{"The filter term `speedMbps<slow` cannot be applied."},
		},
		{
			name:  "ports site-wide, a bare empty value",
			args:  []string{"ports", "get", "--filter", "profile="},
			wants: []string{"The filter term `profile=` cannot be applied."},
		},
		{
			name:  "events, a bare empty value",
			args:  []string{"events", "get", "-f", "subject="},
			wants: []string{"The filter term `subject=` cannot be applied.", "`subject=\"\"`"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			expect(t, run(t, clitest.New(t), tc.args...), 1, tc.wants...)
		})
	}
}

func TestGetStructured(t *testing.T) {
	t.Parallel()

	var wireless []api.Client

	decode(t, run(t, clitest.New(t), "clients", "get", "--wireless", "-o", "json"), &wireless)

	if len(wireless) == 0 {
		t.Fatalf("no wireless clients were listed")
	}

	for _, client := range wireless {
		if client.Type != api.ClientWireless {
			t.Errorf("--wireless listed the %s client %q", client.Type, client.Name)
		}
	}
}
