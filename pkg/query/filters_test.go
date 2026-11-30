package query_test

import (
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/query"
)

func TestFiltersRejectValuesThatCannotMatch(t *testing.T) {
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
		{name: "client signal against a word", listing: "clients", expression: "signalDbm<loud", wantErr: true},
		{name: "client vlan, omitted when empty, against a word", listing: "clients", expression: "vlan>high", wantErr: true},
		{name: "client bare empty value", listing: "clients", expression: "name=", wantErr: true},
		{name: "client quoted empty value", listing: "clients", expression: `name=""`},
		{name: "client signal against a number", listing: "clients", expression: "signalDbm<-70"},
		{name: "client name ordered as text", listing: "clients", expression: "name>m"},
		{name: "device cpu against a word", listing: "devices", expression: "cpuPercent>hot", wantErr: true},
		{name: "device uplink port against a word", listing: "devices", expression: "uplink.portIdx>three", wantErr: true},
		{name: "device port speed against a word", listing: "devices", expression: "ports.speedMbps>=fast", wantErr: true},
		{name: "device uptime against a word", listing: "devices", expression: "uptime>long", wantErr: true},
		{name: "device bare empty value", listing: "devices", expression: "model!=", wantErr: true},
		{name: "device uptime against a duration", listing: "devices", expression: "uptime>1d"},
		{name: "port speed against a word", listing: "ports", expression: "speedMbps<slow", wantErr: true},
		{name: "port bare empty value", listing: "ports", expression: "profile=", wantErr: true},
		{name: "port watts against a number", listing: "ports", expression: "poeWatts>5"},
		{name: "event bare empty value", listing: "events", expression: "actor=", wantErr: true},
		{name: "event quoted empty value", listing: "events", expression: `actor=""`},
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
		{name: "duration alias", expression: "uptime<1d", want: "fresh"},
		{name: "duration alias in weeks", expression: "uptime>2w", want: "settled"},
		{name: "seconds as in the JSON form", expression: "uptimeSeconds>86400", want: "settled"},
		{name: "seconds below a bound", expression: "uptimeSeconds<=7200", want: "fresh"},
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

	_, filterErr := query.FilterClients(nil, "name=nas,,type=WIRED")
	if filterErr == nil {
		t.Fatalf("an empty term was accepted")
	}

	// The listing adds its advice to the parser's message; it does not put
	// a second message above it.
	if inner, isHumane := filterErr.Cause().(interface{ Error() string }); !isHumane || inner.Error() != filterErr.Error() {
		t.Errorf("the message %q differs from its cause %v", filterErr.Error(), filterErr.Cause())
	}

	if len(filterErr.Advice()) == 0 || filterErr.Error() == "The filter could not be understood." {
		t.Errorf("message %q, advice %q", filterErr.Error(), filterErr.Advice())
	}
}
