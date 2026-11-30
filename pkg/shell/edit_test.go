package shell

import (
	"reflect"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

func TestParseValue(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		quoted bool
		want   any
	}{
		{name: "true", text: "true", want: true},
		{name: "false in any case", text: "False", want: false},
		{name: "null", text: "null", want: nil},
		{name: "integer", text: "42", want: int64(42)},
		{name: "negative integer", text: "-7", want: int64(-7)},
		{name: "float", text: "2.5", want: 2.5},
		{name: "text", text: "192.168.30.0/24", want: "192.168.30.0/24"},
		{name: "text with blanks", text: "my network", want: "my network"},
		{name: "quoted number stays text", text: "42", quoted: true, want: "42"},
		{name: "quoted boolean stays text", text: "true", quoted: true, want: "true"},
		{name: "json list", text: `["a", "b"]`, want: []any{"a", "b"}},
		{name: "json object", text: `{"type": "OPEN"}`, want: map[string]any{"type": "OPEN"}},
		{name: "broken json stays text", text: "[1, 2", want: "[1, 2"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseValue(tc.text, tc.quoted); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("parseValue(%q, %v) = %#v, want %#v", tc.text, tc.quoted, got, tc.want)
			}
		})
	}
}

func TestFieldsSetAndUnset(t *testing.T) {
	cases := []struct {
		name    string
		start   fields
		path    string
		value   any
		want    fields
		wantErr bool
	}{
		{name: "top level", start: fields{}, path: "enabled", value: true, want: fields{"enabled": true}},
		{
			name: "nested creates objects", start: fields{}, path: "a.b.c", value: int64(1),
			want: fields{"a": map[string]any{"b": map[string]any{"c": int64(1)}}},
		},
		{
			name: "nested keeps siblings", start: fields{"a": map[string]any{"x": "y"}}, path: "a.b", value: "z",
			want: fields{"a": map[string]any{"x": "y", "b": "z"}},
		},
		{name: "below a value fails", start: fields{"a": "text"}, path: "a.b", value: 1, wantErr: true},
		{name: "empty segment fails", start: fields{}, path: "a..b", value: 1, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setErr := tc.start.set(tc.path, tc.value)
			if (setErr != nil) != tc.wantErr {
				t.Fatalf("set(%q) error = %v, wantErr %v", tc.path, setErr, tc.wantErr)
			}

			if setErr != nil {
				if len(setErr.Advice()) == 0 {
					t.Errorf("the error carries no advice: %v", setErr)
				}

				return
			}

			if !reflect.DeepEqual(tc.start, tc.want) {
				t.Errorf("after set(%q): %#v, want %#v", tc.path, tc.start, tc.want)
			}
		})
	}

	tree := fields{"a": map[string]any{"b": 1, "c": 2}, "d": 3}

	if tree.unset("a.x") || tree.unset("x") || tree.unset("d.e") {
		t.Errorf("unset reported removing a field that does not exist")
	}

	if !tree.unset("a.b") || !tree.unset("d") {
		t.Errorf("unset did not remove existing fields")
	}

	if want := (fields{"a": map[string]any{"c": 2}}); !reflect.DeepEqual(tree, want) {
		t.Errorf("after unset: %#v, want %#v", tree, want)
	}
}

func TestEditChanges(t *testing.T) {
	descriptor, _ := resource.Builtin().Lookup("network")
	original := api.Manifest{
		Kind:     resource.KindNetwork,
		Metadata: api.Metadata{Name: "IoT", ID: "id-1"},
		Spec: map[string]any{
			"name": "IoT", "vlanId": float64(20), "enabled": true,
			"ipv4Configuration": map[string]any{"subnet": "192.168.20.0/24"},
			"tags":              []any{"a"},
		},
	}

	current := newEdit(descriptor, "IoT", original)
	if current.dirty() || current.isNew() {
		t.Fatalf("a fresh edit of an existing object is dirty=%v new=%v", current.dirty(), current.isNew())
	}

	if current.label() != "config-network:IoT" {
		t.Errorf("label = %q", current.label())
	}

	// The same number in another type is not a change.
	current.spec["vlanId"] = int64(20)
	current.touch()

	if current.dirty() {
		t.Errorf("20 as int64 instead of float64 counts as a change: %+v", current.changes())
	}

	current.spec["vlanId"] = int64(30)
	_ = current.spec.set("ipv4Configuration.dhcp", true)
	current.spec.unset("enabled")
	current.spec["tags"] = []any{"a", "b"}
	current.touch()

	want := []Change{
		{Path: "enabled", Old: true, New: nil},
		{Path: "ipv4Configuration.dhcp", Old: nil, New: true},
		{Path: "tags", Old: []any{"a"}, New: []any{"a", "b"}},
		{Path: "vlanId", Old: float64(20), New: int64(30)},
	}

	if got := current.changes(); !reflect.DeepEqual(got, want) {
		t.Errorf("changes:\n got %+v\nwant %+v", got, want)
	}

	if current.label() != "config-network:IoT*" {
		t.Errorf("label of a dirty edit = %q", current.label())
	}

	// Staging must never touch the stored object.
	if original.Spec["vlanId"] != float64(20) || len(original.Spec["tags"].([]any)) != 1 {
		t.Errorf("the original was modified: %+v", original.Spec)
	}

	created := newEdit(descriptor, "Lab", api.Manifest{Kind: resource.KindNetwork})
	if !created.isNew() || !created.dirty() || created.spec["name"] != "Lab" {
		t.Errorf("a new edit: new=%v dirty=%v spec=%+v", created.isNew(), created.dirty(), created.spec)
	}
}

func TestParseAndFormatRange(t *testing.T) {
	cases := []struct {
		name    string
		text    string
		want    []int
		label   string
		wantErr bool
	}{
		{name: "single port", text: "3", want: []int{3}, label: "3"},
		{name: "range", text: "1-4", want: []int{1, 2, 3, 4}, label: "1-4"},
		{name: "range and single", text: "1-3,8", want: []int{1, 2, 3, 8}, label: "1-3,8"},
		{name: "unsorted and overlapping", text: "8,2-3,3,1", want: []int{1, 2, 3, 8}, label: "1-3,8"},
		{name: "blanks are ignored", text: "1 - 2, 5", want: []int{1, 2, 5}, label: "1-2,5"},
		{name: "not a number", text: "a-b", wantErr: true},
		{name: "reversed", text: "5-2", wantErr: true},
		{name: "zero", text: "0-2", wantErr: true},
		{name: "empty part", text: "1,,2", wantErr: true},
		{name: "empty", text: "", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, parseErr := parseRange(tc.text)
			if (parseErr != nil) != tc.wantErr {
				t.Fatalf("parseRange(%q) error = %v, wantErr %v", tc.text, parseErr, tc.wantErr)
			}

			if parseErr != nil {
				return
			}

			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("parseRange(%q) = %v, want %v", tc.text, got, tc.want)
			}

			if label := formatRange(got); label != tc.label {
				t.Errorf("formatRange(%v) = %q, want %q", got, label, tc.label)
			}
		})
	}
}
