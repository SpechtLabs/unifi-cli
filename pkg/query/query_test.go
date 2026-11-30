package query_test

import (
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/query"
)

func clients() []api.Client {
	return []api.Client{
		{ID: "c1", Name: "NAS", Hostname: "nas", MAC: "aa:bb:cc:00:00:01", IP: "192.168.1.10", Type: api.ClientWired, TxBytes: 900},
		{ID: "c2", Name: "MacBook Pro", MAC: "aa:bb:cc:00:00:02", IP: "192.168.1.9", Type: api.ClientWireless, SignalDBm: -52, TxBytes: 100},
		{ID: "c3", Name: "MacBook Air", MAC: "aa:bb:cc:00:00:03", IP: "192.168.1.100", Type: api.ClientWireless, SignalDBm: -78, TxBytes: 500},
	}
}

func TestFindClient(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		reference string
		wantID    string
	}{
		{name: "exact name ignoring case", reference: "nas", wantID: "c1"},
		{name: "mac with dashes", reference: "AA-BB-CC-00-00-02", wantID: "c2"},
		{name: "ip", reference: "192.168.1.100", wantID: "c3"},
		{name: "id", reference: "c2", wantID: "c2"},
		{name: "unique substring", reference: "air", wantID: "c3"},
		{name: "ambiguous substring", reference: "macbook", wantID: ""},
		{name: "unknown", reference: "toaster", wantID: ""},
		{name: "empty", reference: " ", wantID: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			found, findErr := query.FindClient(clients(), tc.reference)
			if tc.wantID == "" {
				if findErr == nil {
					t.Fatalf("FindClient(%q) = %q, want an error", tc.reference, found.Name)
				}

				if len(findErr.Advice()) == 0 {
					t.Errorf("the error carries no advice")
				}

				return
			}

			if findErr != nil {
				t.Fatalf("FindClient(%q) failed: %v", tc.reference, findErr)
			}

			if found.ID != tc.wantID {
				t.Errorf("FindClient(%q) = %q, want %q", tc.reference, found.ID, tc.wantID)
			}
		})
	}
}

func TestFilterAndSortClients(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		filter    string
		sort      string
		reverse   bool
		wantIDs   []string
		wantError bool
	}{
		{name: "no filter sorts by name", wantIDs: []string{"c3", "c2", "c1"}},
		{name: "wireless only", filter: `type == "WIRELESS"`, wantIDs: []string{"c3", "c2"}},
		{name: "weak signal", filter: `type == "WIRELESS" && signalDbm < 0 - 70`, wantIDs: []string{"c3"}},
		{name: "free text", filter: `name contains "macbook" || hostname contains "macbook"`, sort: "usage", wantIDs: []string{"c3", "c2"}},
		{name: "ip sorts numerically", sort: "ip", wantIDs: []string{"c2", "c1", "c3"}},
		{name: "usage is busiest first", sort: "usage", wantIDs: []string{"c1", "c3", "c2"}},
		{name: "reverse flips", sort: "usage", reverse: true, wantIDs: []string{"c2", "c3", "c1"}},
		{name: "unknown field", filter: "sginal < 0 - 70", wantError: true},
		{name: "unknown sort key", sort: "color", wantError: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			kept, filterErr := query.FilterClients(clients(), tc.filter)
			if filterErr == nil {
				filterErr = query.SortClients(kept, tc.sort, tc.reverse)
			}

			if tc.wantError {
				if filterErr == nil {
					t.Fatalf("want an error, got %d clients", len(kept))
				}

				return
			}

			if filterErr != nil {
				t.Fatalf("failed: %v", filterErr)
			}

			if len(kept) != len(tc.wantIDs) {
				t.Fatalf("kept %d clients, want %d", len(kept), len(tc.wantIDs))
			}

			for index, wantID := range tc.wantIDs {
				if kept[index].ID != wantID {
					t.Errorf("position %d = %q, want %q", index, kept[index].ID, wantID)
				}
			}
		})
	}
}

func TestFindPort(t *testing.T) {
	t.Parallel()

	device := api.Device{Name: "Core Switch", Ports: []api.Port{
		{Idx: 1, Name: "Uplink"}, {Idx: 2, Name: "NAS"}, {Idx: 3, Name: "Port 3"}, {Idx: 4, Name: "2"},
	}}

	cases := []struct {
		name      string
		reference string
		wantIdx   int
	}{
		{name: "by name", reference: "nas", wantIdx: 2},
		{name: "by number", reference: "3", wantIdx: 3},
		{name: "by port number", reference: "port 1", wantIdx: 1},
		{name: "a name that is a number wins over the index", reference: "2", wantIdx: 4},
		{name: "out of range", reference: "9", wantIdx: 0},
		{name: "unknown name", reference: "camera", wantIdx: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			port, findErr := query.FindPort(device, tc.reference)
			if tc.wantIdx == 0 {
				if findErr == nil {
					t.Fatalf("FindPort(%q) = %d, want an error", tc.reference, port.Idx)
				}

				return
			}

			if findErr != nil {
				t.Fatalf("FindPort(%q) failed: %v", tc.reference, findErr)
			}

			if port.Idx != tc.wantIdx {
				t.Errorf("FindPort(%q) = %d, want %d", tc.reference, port.Idx, tc.wantIdx)
			}
		})
	}
}
