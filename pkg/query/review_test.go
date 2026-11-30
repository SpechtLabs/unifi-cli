package query_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/query"
)

// modular is a switch whose port numbers have gaps, as devices with
// expansion modules have.
func modular() api.Device {
	device := api.Device{Name: "Aggregation"}
	for _, idx := range []int{1, 2, 3, 4, 9, 10, 25} {
		device.Ports = append(device.Ports, api.Port{Idx: idx, Name: "Port " + string(rune('A'+idx))})
	}

	return device
}

func TestFindPortsRejectsRangesItCannotServe(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		device api.Device
		spec   string
		wants  []string
	}{
		{
			name: "absurd upper bound", device: faceplate(), spec: "1-9000000000000000000",
			wants: []string{"does not have all ports of the range 1-9000000000000000000", "numbered 1 to 16"},
		},
		{
			name: "absurd lower bound", device: faceplate(), spec: "8999999999999999999-9000000000000000000",
			wants: []string{"numbered 1 to 16"},
		},
		{
			name: "beyond the last port", device: faceplate(), spec: "14-20",
			wants: []string{"range 14-20", "numbered 1 to 16"},
		},
		{
			name: "reversed", device: faceplate(), spec: "8-5",
			wants: []string{`The port range "8-5" runs backwards.`, "`5-8`", "numbered 1 to 16"},
		},
		{
			name: "reversed and absurd", device: faceplate(), spec: "9000000000000000000-1",
			wants: []string{"runs backwards"},
		},
		{
			name: "across a gap in the numbering", device: modular(), spec: "3-9",
			wants: []string{"range 3-9", "numbered 1-4, 9-10, 25", "as a list"},
		},
		{
			name: "a number in a gap", device: modular(), spec: "7",
			wants: []string{"has no port 7", "numbered 1-4, 9-10, 25"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ports, findErr := query.FindPorts(tc.device, tc.spec)
			if findErr == nil {
				t.Fatalf("FindPorts(%q) = %d ports, want an error", tc.spec, len(ports))
			}

			text := findErr.Error() + " " + strings.Join(findErr.Advice(), " ")
			for _, want := range tc.wants {
				if !strings.Contains(text, want) {
					t.Errorf("the error lacks %q:\n%s", want, text)
				}
			}
		})
	}
}

func TestFindPortsOnGappedNumbering(t *testing.T) {
	t.Parallel()

	ports, findErr := query.FindPorts(modular(), "1-4,9-10,25")
	if findErr != nil {
		t.Fatalf("FindPorts failed: %v", findErr)
	}

	got := make([]int, 0, len(ports))
	for _, port := range ports {
		got = append(got, port.Idx)
	}

	if !slices.Equal(got, []int{1, 2, 3, 4, 9, 10, 25}) {
		t.Errorf("FindPorts = %v", got)
	}
}

func FuzzFindPorts(f *testing.F) {
	for _, seed := range []string{
		"", " ", ",", ",,", "5", "5,6,7", "5-8", "8-5", "1-9000000000000000000", "9223372036854775807-9223372036854775808",
		"-1", "1-", "-", "--", "1--2", "0-3", "-3-5", "1-2-3", "NAS", "nas,5", "port 5", "#5", "#", "port", "1-2",
		"99999999999999999999999", "5,", ",5", " 5 - 8 ", "5\x00", "\xff\xfe", "１-９", "1e3", "0x5", "+5", "5-+8", "٣",
		strings.Repeat("1,", 500), strings.Repeat("9", 400) + "-" + strings.Repeat("9", 400),
	} {
		f.Add(seed)
	}

	devices := []api.Device{faceplate(), modular(), {Name: "Empty"}}

	f.Fuzz(func(t *testing.T, spec string) {
		for _, device := range devices {
			ports, findErr := query.FindPorts(device, spec)
			if findErr != nil {
				if len(findErr.Advice()) == 0 {
					t.Errorf("FindPorts(%q) failed without advice: %v", spec, findErr)
				}

				continue
			}

			if len(ports) == 0 || len(ports) > len(device.Ports) {
				t.Errorf("FindPorts(%q) on %q returned %d ports of %d", spec, device.Name, len(ports), len(device.Ports))
			}

			seen := map[int]bool{}
			for _, port := range ports {
				if seen[port.Idx] {
					t.Errorf("FindPorts(%q) returned port %d twice", spec, port.Idx)
				}

				seen[port.Idx] = true
			}
		}
	})
}

func TestMACNotations(t *testing.T) {
	t.Parallel()

	devices := []api.Device{
		{ID: "d1", Name: "Core Switch", MAC: "02:15:6d:00:01:02"},
		{ID: "d2", Name: "Office Switch", MAC: "02:15:6d:00:01:03"},
		{ID: "d3", Name: "deadbeefcafe", MAC: "02:15:6d:00:01:04"},
	}

	cases := []struct {
		name      string
		reference string
		wantID    string
	}{
		{name: "colons", reference: "02:15:6d:00:01:02", wantID: "d1"},
		{name: "upper case", reference: "02:15:6D:00:01:02", wantID: "d1"},
		{name: "dashes", reference: "02-15-6D-00-01-02", wantID: "d1"},
		{name: "cisco dotted", reference: "0215.6d00.0103", wantID: "d2"},
		{name: "cisco dotted upper case", reference: "0215.6D00.0103", wantID: "d2"},
		{name: "bare", reference: "02156d000102", wantID: "d1"},
		{name: "surrounding space", reference: "  0215.6d00.0102 ", wantID: "d1"},
		{name: "a name of twelve hex digits still matches by name", reference: "DEADBEEFCAFE", wantID: "d3"},
		{name: "mixed separators are not a MAC", reference: "02:15-6d:00:01:02", wantID: ""},
		{name: "misplaced dots are not a MAC", reference: "02.156d00.0102", wantID: ""},
		{name: "too short", reference: "02:15:6d:00:01", wantID: ""},
		{name: "not hex", reference: "02:15:6g:00:01:02", wantID: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			device, findErr := query.FindDevice(devices, tc.reference)
			if tc.wantID == "" {
				if findErr == nil {
					t.Fatalf("FindDevice(%q) = %q, want an error", tc.reference, device.Name)
				}

				return
			}

			if findErr != nil {
				t.Fatalf("FindDevice(%q) failed: %v", tc.reference, findErr)
			}

			if device.ID != tc.wantID {
				t.Errorf("FindDevice(%q) = %q, want %q", tc.reference, device.ID, tc.wantID)
			}
		})
	}
}

func TestResolveErrorsSpeakOfWhatTheKindHas(t *testing.T) {
	t.Parallel()

	admins := []api.Admin{{ID: "a1", Name: "viewer", Email: "viewer@example.net"}, {ID: "a2", Name: "viewer-night", Email: "night@example.net"}}

	cases := []struct {
		name    string
		find    func() error
		wants   []string
		rejects []string
	}{
		{
			name: "unknown administrator",
			find: func() error {
				_, findErr := query.FindAdmin(admins, "root")

				return errors.Join(findErr)
			},
			wants:   []string{`No administrator matches "root".`, "by login name, e-mail address or ID", "List the administrators with `unifi users get`."},
			rejects: []string{"MAC", "IP address"},
		},
		{
			name: "ambiguous administrator",
			find: func() error {
				_, findErr := query.FindAdmin(admins, "view")

				return errors.Join(findErr)
			},
			wants:   []string{`"view" matches 2 administrators.`, "the full login name or the e-mail address", "viewer, viewer-night"},
			rejects: []string{"MAC"},
		},
		{
			name: "unknown device",
			find: func() error {
				_, findErr := query.FindDevice(nil, "toaster")

				return errors.Join(findErr)
			},
			wants: []string{`No device matches "toaster".`, "by name, MAC address, IP address or ID"},
		},
		{
			name: "unknown port has each advice once",
			find: func() error {
				_, findErr := query.FindPort(faceplate(), "toaster")

				return errors.Join(findErr)
			},
			wants: []string{`The device "Core Switch" has no port named "toaster".`, "by its name or its number"},
		},
		{
			name: "a device name with a percent sign is not a format",
			find: func() error {
				device := faceplate()
				device.Name = "100%d Switch"
				_, findErr := query.FindPort(device, "toaster")

				return errors.Join(findErr)
			},
			wants:   []string{`The device "100%d Switch" has no port named "toaster".`},
			rejects: []string{"!", "MISSING"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			found := tc.find()
			if found == nil {
				t.Fatalf("the lookup succeeded, want an error")
			}

			type advised interface{ Advice() []string }

			var withAdvice advised
			if !errors.As(found, &withAdvice) {
				t.Fatalf("the error carries no advice: %v", found)
			}

			advice := withAdvice.Advice()
			text := found.Error() + " " + strings.Join(advice, " ")

			for _, want := range tc.wants {
				if !strings.Contains(text, want) {
					t.Errorf("the error lacks %q:\n%s", want, text)
				}
			}

			for _, reject := range tc.rejects {
				if strings.Contains(text, reject) {
					t.Errorf("the error holds %q:\n%s", reject, text)
				}
			}

			sorted := slices.Sorted(slices.Values(advice))
			if len(slices.Compact(sorted)) != len(advice) {
				t.Errorf("an advice is given twice: %q", advice)
			}
		})
	}
}
