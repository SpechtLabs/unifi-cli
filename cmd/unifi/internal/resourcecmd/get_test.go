package resourcecmd

import (
	"errors"
	"slices"
	"strings"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/filter"
)

// networks returns two networks whose specs do not carry the same fields.
func networks() []api.Manifest {
	return []api.Manifest{
		{
			Kind:     "Network",
			Metadata: api.Metadata{Name: "Default", ID: "n-1"},
			Spec: map[string]any{
				"enabled": true,
				"vlanId":  1,
				"dhcp":    map[string]any{"mode": "server", "ranges": []any{map[string]any{"start": "192.168.1.10"}}},
			},
		},
		{
			Kind:     "Network",
			Metadata: api.Metadata{Name: "Guest", ID: "n-2"},
			Spec: map[string]any{
				"enabled":   false,
				"vlanId":    40,
				"isolation": true,
				"tags":      []any{},
			},
		},
	}
}

func TestKnownFields(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		manifests []api.Manifest
		want      []string
	}{
		{name: "no objects, nothing to check against", manifests: nil, want: nil},
		{
			name:      "the union of the fields of every object, with name and id",
			manifests: networks(),
			want:      []string{"dhcp.mode", "dhcp.ranges.start", "enabled", "id", "isolation", "name", "tags", "vlanId"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			records := make([]map[string]any, 0, len(tc.manifests))
			for _, document := range tc.manifests {
				records = append(records, record(document))
			}

			if got := knownFields(records); !slices.Equal(got, tc.want) {
				t.Errorf("knownFields = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSelectManifestsValidatesFilterFields(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		manifests  []api.Manifest
		filter     string
		wantNames  []string
		wantField  string
		wantAdvice string
	}{
		{name: "known field", manifests: networks(), filter: "enabled", wantNames: []string{"Default"}},
		{name: "field only some objects have", manifests: networks(), filter: "isolation", wantNames: []string{"Guest"}},
		{name: "case and separators are ignored", manifests: networks(), filter: "VLAN_ID == 40", wantNames: []string{"Guest"}},
		{name: "nested field", manifests: networks(), filter: `dhcp.mode == "server"`, wantNames: []string{"Default"}},
		{name: "field inside a list", manifests: networks(), filter: `dhcp.ranges.start like "192.168.*"`, wantNames: []string{"Default"}},
		{name: "name and id", manifests: networks(), filter: `name == "Guest" && id == "n-2"`, wantNames: []string{"Guest"}},
		{name: "a bare word is a field", manifests: networks(), filter: "guest", wantField: "guest", wantAdvice: "available fields"},
		{name: "no filter", manifests: networks(), filter: "", wantNames: []string{"Default", "Guest"}},
		{name: "typo", manifests: networks(), filter: "enabeld", wantField: "enabeld", wantAdvice: `Did you mean "enabled"?`},
		{name: "typo in a nested field", manifests: networks(), filter: `dhcp.mdoe == "server"`, wantField: "dhcp.mdoe", wantAdvice: `Did you mean "dhcp.mode"?`},
		{name: "unknown field", manifests: networks(), filter: "temperature > 1", wantField: "temperature", wantAdvice: "available fields"},
		{name: "an empty list is not validated", manifests: nil, filter: "enabeld", wantNames: []string{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			selected, selectErr := (&config{}).selectManifests(tc.manifests, &getConfig{filter: tc.filter})

			if tc.wantField != "" {
				if selectErr == nil {
					t.Fatalf("filter %q was accepted, want the unknown field %q reported", tc.filter, tc.wantField)
				}

				unknown, isUnknown := errors.AsType[filter.UnknownFieldError](selectErr)
				if !isUnknown || unknown.Field != tc.wantField {
					t.Errorf("error = %v, want an unknown field %q", selectErr, tc.wantField)
				}

				if advice := strings.Join(selectErr.Advice(), " "); !strings.Contains(advice, tc.wantAdvice) {
					t.Errorf("advice %q does not contain %q", advice, tc.wantAdvice)
				}

				return
			}

			if selectErr != nil {
				t.Fatalf("filter %q failed: %v", tc.filter, selectErr)
			}

			names := make([]string, 0, len(selected))
			for _, document := range selected {
				names = append(names, document.Metadata.Name)
			}

			if !slices.Equal(names, tc.wantNames) {
				t.Errorf("selected %q, want %q", names, tc.wantNames)
			}
		})
	}
}
