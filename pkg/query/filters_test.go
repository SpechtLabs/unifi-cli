package query_test

import (
	"strings"
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/query"
)

func TestFiltersAcceptTheLanguage(t *testing.T) {
	t.Parallel()

	filters := map[string]func(expression string) error{
		"clients": func(expression string) error {
			_, filterErr := query.FilterClients(clients(), expression)
			if filterErr == nil {
				return nil
			}

			return filterErr
		},
		"devices": func(expression string) error {
			_, filterErr := query.FilterDevices([]api.Device{{Name: "Core Switch"}}, expression)
			if filterErr == nil {
				return nil
			}

			return filterErr
		},
		"ports": func(expression string) error {
			_, filterErr := query.FilterPorts(faceplate().Ports, expression)
			if filterErr == nil {
				return nil
			}

			return filterErr
		},
		"events": func(expression string) error {
			_, filterErr := query.FilterEvents(events(), expression)
			if filterErr == nil {
				return nil
			}

			return filterErr
		},
	}

	cases := []struct {
		name       string
		listing    string
		expression string
		wantErr    bool
	}{
		{name: "client signal below a negative number", listing: "clients", expression: "signalDbm < 0 - 70"},
		{name: "client vlan in a list", listing: "clients", expression: "vlan in [10, 20]"},
		{name: "client name pattern", listing: "clients", expression: `name like "cam*"`},
		{name: "client received a size", listing: "clients", expression: `rxBytes > size("1GB")`},
		{name: "client address range", listing: "clients", expression: `ip(ip) >= ip("192.168.1.10")`},
		{name: "client connected recently", listing: "clients", expression: "connectedAt > ago(1h)"},
		{name: "client old operator", listing: "clients", expression: "name~cam", wantErr: true},
		{name: "client single equals", listing: "clients", expression: "name=cam", wantErr: true},
		{name: "client unknown function", listing: "clients", expression: `bytes("1GB") > 1`, wantErr: true},
		{name: "device uptime against a duration", listing: "devices", expression: "uptime > 1d"},
		{name: "device nested field", listing: "devices", expression: "uplink.portIdx == 3"},
		{name: "device list field", listing: "devices", expression: "1000 in ports.speedMbps"},
		{name: "device unknown field", listing: "devices", expression: "temperature > 50", wantErr: true},
		{name: "port watts against a number", listing: "ports", expression: "poeWatts > 5"},
		{name: "port negated boolean", listing: "ports", expression: "!up"},
		{name: "event empty value", listing: "events", expression: `actor == ""`},
		{name: "event unterminated text", listing: "events", expression: `actor == "x`, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			filterErr := filters[tc.listing](tc.expression)
			if (filterErr != nil) != tc.wantErr {
				t.Errorf("filtering %s by %q: error = %v, want an error: %t", tc.listing, tc.expression, filterErr, tc.wantErr)
			}
		})
	}
}

func TestFilterDevicesByUptime(t *testing.T) {
	t.Parallel()

	fleet := []api.Device{
		{Name: "fresh", Uptime: 2 * time.Hour},
		{Name: "settled", Uptime: 41 * 24 * time.Hour},
	}

	cases := []struct {
		name       string
		expression string
		want       string
	}{
		{name: "duration alias", expression: "uptime < 1d", want: "fresh"},
		{name: "duration alias in weeks", expression: "uptime > 2w", want: "settled"},
		{name: "seconds as in the JSON form", expression: "uptimeSeconds > 86400", want: "settled"},
		{name: "seconds below a bound", expression: "uptimeSeconds <= 7200", want: "fresh"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			kept, filterErr := query.FilterDevices(fleet, tc.expression)
			if filterErr != nil {
				t.Fatalf("FilterDevices(%q) failed: %v", tc.expression, filterErr)
			}

			if len(kept) != 1 || kept[0].Name != tc.want {
				t.Errorf("FilterDevices(%q) kept %+v, want only %q", tc.expression, kept, tc.want)
			}
		})
	}
}

func TestAFilterThatCannotBeParsedHasOneMessage(t *testing.T) {
	t.Parallel()

	_, filterErr := query.FilterClients(nil, `name == "nas" && && type == "WIRED"`)
	if filterErr == nil {
		t.Fatalf("a doubled && was accepted")
	}

	// The listing adds its advice to the parser's message; it does not put
	// a second message above it.
	if cause := filterErr.Cause(); cause == nil || !strings.Contains(filterErr.Error(), cause.Error()) {
		t.Errorf("the message %q does not carry its cause %v", filterErr.Error(), cause)
	}

	// filt-rs's advice about the mistake comes before the listing's.
	if advice := filterErr.Advice(); len(advice) == 0 || strings.HasPrefix(advice[0], "Write a filter such as") {
		t.Errorf("advice %q does not start with filt-rs's", advice)
	}

	if len(filterErr.Advice()) == 0 || filterErr.Error() == "The filter could not be understood." {
		t.Errorf("message %q, advice %q", filterErr.Error(), filterErr.Advice())
	}
}
