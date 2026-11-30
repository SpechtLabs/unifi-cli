package query_test

import (
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/query"
)

// faceplate is a switch whose only name containing a "5" belongs to port 15,
// the trap a numeric reference must not fall into.
func faceplate() api.Device {
	device := api.Device{Name: "Core Switch"}

	names := map[int]string{1: "NAS", 5: "Hue Bridge", 7: "8", 9: "Camera Front", 10: "Camera Back", 12: "1-2"}

	for idx := 1; idx <= 16; idx++ {
		name, named := names[idx]
		if !named {
			name = "Port " + string(rune('0'+idx/10)) + string(rune('0'+idx%10))
			if idx < 10 {
				name = "Port " + string(rune('0'+idx))
			}
		}

		device.Ports = append(device.Ports, api.Port{Idx: idx, Name: name, PoECapable: idx <= 8, Uplink: idx == 16})
	}

	return device
}

func TestFindPortPrefersNumbersOverPartialNames(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		reference string
		wantIdx   int
	}{
		{name: "number of a renamed port", reference: "5", wantIdx: 5},
		{name: "number with prefix", reference: "port 5", wantIdx: 5},
		{name: "number with hash", reference: "#9", wantIdx: 9},
		{name: "exact name that is a number wins over the number", reference: "8", wantIdx: 7},
		{name: "exact name ignoring case", reference: "nas", wantIdx: 1},
		{name: "unique partial name", reference: "hue", wantIdx: 5},
		{name: "default name", reference: "Port 15", wantIdx: 15},
		{name: "ambiguous partial name", reference: "camera", wantIdx: 0},
		{name: "number out of range", reference: "40", wantIdx: 0},
		{name: "unknown name", reference: "toaster", wantIdx: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			port, findErr := query.FindPort(faceplate(), tc.reference)
			if tc.wantIdx == 0 {
				if findErr == nil {
					t.Fatalf("FindPort(%q) = port %d, want an error", tc.reference, port.Idx)
				}

				if len(findErr.Advice()) == 0 {
					t.Errorf("the error carries no advice")
				}

				return
			}

			if findErr != nil {
				t.Fatalf("FindPort(%q) failed: %v", tc.reference, findErr)
			}

			if port.Idx != tc.wantIdx {
				t.Errorf("FindPort(%q) = port %d, want port %d", tc.reference, port.Idx, tc.wantIdx)
			}
		})
	}
}

func TestFindPorts(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		spec string
		want []int
	}{
		{name: "single number", spec: "5", want: []int{5}},
		{name: "single name", spec: "NAS", want: []int{1}},
		{name: "list", spec: "5,6,7", want: []int{5, 6, 7}},
		{name: "list with spaces", spec: " 5 , 6 ", want: []int{5, 6}},
		{name: "range", spec: "5-8", want: []int{5, 6, 7, 8}},
		{name: "range of one", spec: "3-3", want: []int{3}},
		{name: "mix keeps the given order", spec: "9-10,NAS,2", want: []int{9, 10, 1, 2}},
		{name: "duplicates collapse", spec: "5,4-6,hue", want: []int{5, 4, 6}},
		{name: "a port named like a range wins over the range", spec: "1-2", want: []int{12}},
		{name: "a port named like a number wins over the number", spec: "8,9", want: []int{7, 9}},
		{name: "empty", spec: " ", want: nil},
		{name: "backwards range", spec: "8-5", want: nil},
		{name: "range beyond the device", spec: "14-20", want: nil},
		{name: "unknown item", spec: "5,toaster", want: nil},
		{name: "ambiguous item", spec: "camera", want: nil},
		{name: "dangling comma", spec: "5,", want: nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ports, findErr := query.FindPorts(faceplate(), tc.spec)
			if tc.want == nil {
				if findErr == nil {
					t.Fatalf("FindPorts(%q) = %d ports, want an error", tc.spec, len(ports))
				}

				if len(findErr.Advice()) == 0 {
					t.Errorf("the error carries no advice")
				}

				return
			}

			if findErr != nil {
				t.Fatalf("FindPorts(%q) failed: %v", tc.spec, findErr)
			}

			got := make([]int, 0, len(ports))
			for _, port := range ports {
				got = append(got, port.Idx)
			}

			if len(got) != len(tc.want) {
				t.Fatalf("FindPorts(%q) = %v, want %v", tc.spec, got, tc.want)
			}

			for index := range got {
				if got[index] != tc.want[index] {
					t.Fatalf("FindPorts(%q) = %v, want %v", tc.spec, got, tc.want)
				}
			}
		})
	}
}

func TestUplinkPort(t *testing.T) {
	t.Parallel()

	port, found := query.UplinkPort(faceplate())
	if !found || port.Idx != 16 {
		t.Errorf("UplinkPort() = port %d, %t; want port 16", port.Idx, found)
	}

	if _, found = query.UplinkPort(api.Device{}); found {
		t.Errorf("UplinkPort() of a device without ports reports an uplink")
	}
}

func TestFilterPorts(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		expression string
		want       int
		wantErr    bool
	}{
		{name: "empty keeps all", expression: "", want: 16},
		{name: "boolean field", expression: "poeCapable", want: 8},
		{name: "text", expression: `name contains "camera"`, want: 2},
		{name: "unknown field", expression: `flavor == "red"`, wantErr: true},
		{name: "broken syntax", expression: `name == "unterminated`, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			kept, filterErr := query.FilterPorts(faceplate().Ports, tc.expression)
			if tc.wantErr {
				if filterErr == nil {
					t.Fatalf("FilterPorts(%q) kept %d ports, want an error", tc.expression, len(kept))
				}

				return
			}

			if filterErr != nil {
				t.Fatalf("FilterPorts(%q) failed: %v", tc.expression, filterErr)
			}

			if len(kept) != tc.want {
				t.Errorf("FilterPorts(%q) kept %d ports, want %d", tc.expression, len(kept), tc.want)
			}
		})
	}
}

func TestParsePoEMode(t *testing.T) {
	t.Parallel()

	cases := []struct {
		value string
		want  api.PoEMode
	}{
		{value: "auto", want: api.PoEAuto},
		{value: "ON", want: api.PoEAuto},
		{value: "off", want: api.PoEOff},
		{value: "passthrough", want: api.PoEPassthrough},
		{value: "24v", want: api.PoE24V},
		{value: "passv24", want: api.PoE24V},
		{value: "turbo", want: ""},
		{value: "", want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.value, func(t *testing.T) {
			t.Parallel()

			mode, parseErr := query.ParsePoEMode(tc.value)
			if (parseErr != nil) != (tc.want == "") {
				t.Fatalf("ParsePoEMode(%q) error = %v", tc.value, parseErr)
			}

			if mode != tc.want {
				t.Errorf("ParsePoEMode(%q) = %q, want %q", tc.value, mode, tc.want)
			}
		})
	}
}
