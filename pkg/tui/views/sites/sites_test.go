package sites_test

import (
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/sites"
)

func sample() []api.Site {
	return []api.Site{
		{ID: "88f7af54-98f8-306a-a1c7-c9349722b1f6", Name: "Default", InternalReference: "default"},
		{ID: "1c2d3e4f-5a6b-7c8d-9e0f-a1b2c3d4e5f6", Name: "Lake House", InternalReference: "a1b2c3d4"},
	}
}

func TestEntries(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		currentID   string
		wantCurrent []bool
	}{
		{name: "none selected", wantCurrent: []bool{false, false}},
		{name: "second selected", currentID: "1c2d3e4f-5a6b-7c8d-9e0f-a1b2c3d4e5f6", wantCurrent: []bool{false, true}},
		{name: "unknown selected", currentID: "nope", wantCurrent: []bool{false, false}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			for index, entry := range sites.Entries(sample(), tc.currentID) {
				if entry.Current != tc.wantCurrent[index] {
					t.Errorf("entry %q current = %t, want %t", entry.Name, entry.Current, tc.wantCurrent[index])
				}
			}
		})
	}
}

func TestListGoldens(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		entries []sites.Entry
		width   int
	}{
		{name: "list", entries: sites.Entries(sample(), sample()[0].ID), width: 100},
		{name: "list_narrow", entries: sites.Entries(sample(), sample()[1].ID), width: 40},
		{name: "list_empty", width: 100},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := sites.List(tuitest.Theme(), tc.entries, tc.width)
			componenttest.AssertFits(t, rendered, tc.width)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}
