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
			name:  "wide shows everything in full when the output is not a terminal",
			args:  []string{"clients", "get", "--output", "wide"},
			wants: []string{"UPLINK", "MAC", "VENDOR", "SIGNAL", "USAGE", "CONNECTED", "Camera Front Door", "Core Switch #26"},
		},
		{
			name:    "wide on a terminal fits the width, names stay whole",
			columns: "100",
			args:    []string{"clients", "get", "--output", "wide"},
			wants:   []string{"NAME", "CONNECTION", "Camera Front Door", "Pixel 9 Pro (WireGuard)"},
			rejects: []string{"MAC", "Camera …"},
		},
		{
			name:  "sorting by a column the table does not show adds it",
			args:  []string{"clients", "get", "--sort", "usage", "--limit", "3"},
			wants: []string{"USAGE", "TB"},
		},
		{
			name:    "sorting by a column the table shows adds nothing",
			args:    []string{"clients", "get", "--sort", "name", "--limit", "3"},
			wants:   []string{"NAME"},
			rejects: []string{"USAGE", "SIGNAL"},
		},
		{
			name:    "a pipe gets the table alone, without the count line",
			args:    []string{"clients", "get"},
			wants:   []string{"NAME"},
			rejects: []string{"1 blocked", "clients ·", " clients"},
		},
		{
			name:    "a pipe with COLUMNS set is still a pipe",
			columns: "140",
			args:    []string{"clients", "get", "--limit", "2"},
			wants:   []string{"NAME"},
			rejects: []string{"2 clients", "clients ·"},
		},
		{
			name:    "wide into a pipe has no count line either",
			args:    []string{"clients", "get", "--limit", "2", "-o", "wide"},
			wants:   []string{"NAME", "MAC"},
			rejects: []string{"2 clients"},
		},
		{
			name:     "a negative limit",
			args:     []string{"clients", "get", "--limit", "-1"},
			wantCode: 1,
			wants:    []string{"`--limit -1` is not a number of clients."},
		},
		{
			name:     "a network that does not exist",
			args:     []string{"clients", "get", "--network", "nope"},
			wantCode: 1,
			wants:    []string{`There is no network named "nope".`, "Use one of:", "IoT", "Trusted", "unifi networks get"},
		},
		{
			name:  "a network that exists, in any case",
			args:  []string{"clients", "get", "--network", "iot"},
			wants: []string{"NAME", "IoT"},
		},
		{
			name:  "a network without clients is an empty list, not an error",
			args:  []string{"clients", "get", "--network", "Management", "--wireless"},
			wants: []string{"No clients match."},
		},
		{
			name:     "the filter has no short flag",
			args:     []string{"clients", "get", "-f", "name=NAS"},
			wantCode: 1,
		},
		{
			name:    "filter by a number",
			args:    []string{"clients", "get", "--filter", "signalDbm < 0 - 70"},
			wants:   []string{"WiFi"},
			rejects: []string{" wired "},
		},
		{
			name:     "a single equals sign",
			args:     []string{"clients", "get", "--filter", "name=NAS"},
			wantCode: 1,
			wants:    []string{"The filter `name=NAS` is not valid", "orphaned '='", "'=='"},
		},
		{
			name:     "text without quotes is a field",
			args:     []string{"clients", "get", "--filter", "name == NAS"},
			wantCode: 1,
			wants:    []string{`The filter refers to the unknown field "NAS".`},
		},
		{
			name:  "a missing or empty field is false",
			args:  []string{"clients", "get", "--filter", "!hostname", "--limit", "3"},
			wants: []string{"NAME"},
		},
		{
			name:     "an unknown field",
			args:     []string{"clients", "get", "--filter", `flavor == "mint"`},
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
			name:  "devices, an unknown field",
			args:  []string{"devices", "get", "--filter", "cpu > 50"},
			wants: []string{`The filter refers to the unknown field "cpu".`, `Did you mean`},
		},
		{
			name:  "devices, an unknown function",
			args:  []string{"devices", "get", "--filter", "uptime > days(7)"},
			wants: []string{"The filter `uptime > days(7)` is not valid", "unknown function 'days()'"},
		},
		{
			name:  "ports, an unknown field",
			args:  []string{"ports", "get", "Core Switch", "--filter", "speed < 1000"},
			wants: []string{`The filter refers to the unknown field "speed".`},
		},
		{
			name:  "ports site-wide, a malformed filter",
			args:  []string{"ports", "get", "--filter", "profile="},
			wants: []string{"The filter `profile=` is not valid"},
		},
		{
			name:  "events, an unterminated text",
			args:  []string{"events", "get", "--filter", `subject == "AP`},
			wants: []string{"The filter `subject == \"AP` is not valid", "closing quote"},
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

func TestBlockedClientsComeLast(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	var listed []api.Client

	decode(t, run(t, env, "clients", "get", "-o", "json"), &listed)

	seenBlocked := false

	for _, client := range listed {
		if client.Blocked {
			seenBlocked = true

			continue
		}

		if seenBlocked {
			t.Fatalf("%q is listed after a blocked client; blocked clients should come last", client.Name)
		}
	}

	if !seenBlocked {
		t.Fatalf("the fixture has no blocked client to tell apart")
	}

	// An explicit order is the user's and stays as asked.
	var sorted []api.Client

	decode(t, run(t, env, "clients", "get", "--sort", "name", "-o", "json"), &sorted)

	for index := 1; index < len(sorted); index++ {
		if strings.ToLower(sorted[index-1].Name) > strings.ToLower(sorted[index].Name) {
			t.Errorf("--sort name is not in name order at %q", sorted[index].Name)
		}
	}
}
