package resourcecmd

import (
	"reflect"
	"testing"
)

func TestParseAssignments(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		expression string
		wantPath   string
		wantValue  any
		wantErr    bool
	}{
		{name: "number", expression: "vlanId=20", wantPath: "vlanId", wantValue: 20},
		{name: "boolean", expression: "enabled=false", wantPath: "enabled", wantValue: false},
		{name: "text", expression: "management=GATEWAY", wantPath: "management", wantValue: "GATEWAY"},
		{name: "text with equals sign", expression: "note=a=b", wantPath: "note", wantValue: "a=b"},
		{name: "dotted path", expression: "ipv4Configuration.subnet=192.168.20.0/24", wantPath: "ipv4Configuration.subnet", wantValue: "192.168.20.0/24"},
		{name: "list", expression: "group_members=[80, 443]", wantPath: "group_members", wantValue: []any{80, 443}},
		{name: "list of text", expression: "tags=[a,b]", wantPath: "tags", wantValue: []any{"a", "b"}},
		{name: "object", expression: "schedule={mode: ALWAYS}", wantPath: "schedule", wantValue: map[string]any{"mode": "ALWAYS"}},
		{name: "quoted number stays text", expression: `dst_port="443"`, wantPath: "dst_port", wantValue: "443"},
		{name: "empty value is empty text", expression: "note=", wantPath: "note", wantValue: ""},
		{name: "what YAML cannot read is text", expression: "pattern=*.example.com", wantPath: "pattern", wantValue: "*.example.com"},
		{name: "spaces around the path", expression: " vlanId =20", wantPath: "vlanId", wantValue: 20},
		{name: "no equals sign", expression: "vlanId", wantErr: true},
		{name: "no path", expression: "=20", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assignments, parseErr := parseAssignments([]string{tc.expression})
			if tc.wantErr {
				if parseErr == nil {
					t.Fatalf("parseAssignments(%q) succeeded, want an error", tc.expression)
				}

				if len(parseErr.Advice()) == 0 {
					t.Errorf("the error %q carries no advice", parseErr.Error())
				}

				return
			}

			if parseErr != nil {
				t.Fatalf("parseAssignments(%q): %v", tc.expression, parseErr)
			}

			got := assignments[0]
			if got.path != tc.wantPath || !reflect.DeepEqual(got.value, tc.wantValue) {
				t.Errorf("parseAssignments(%q) = %q, %#v; want %q, %#v", tc.expression, got.path, got.value, tc.wantPath, tc.wantValue)
			}
		})
	}
}

func TestAssignmentApply(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		spec       map[string]any
		expression string
		want       map[string]any
		wantErr    bool
	}{
		{
			name: "sets a top-level field", spec: map[string]any{"vlanId": 20},
			expression: "vlanId=21", want: map[string]any{"vlanId": 21},
		},
		{
			name: "creates the objects on the way", spec: map[string]any{},
			expression: "a.b.c=1", want: map[string]any{"a": map[string]any{"b": map[string]any{"c": 1}}},
		},
		{
			name: "keeps sibling fields", spec: map[string]any{"ipv4Configuration": map[string]any{"subnet": "10.0.0.0/24", "prefixLength": 24}},
			expression: "ipv4Configuration.subnet=10.0.1.0/24",
			want:       map[string]any{"ipv4Configuration": map[string]any{"subnet": "10.0.1.0/24", "prefixLength": 24}},
		},
		{
			name: "a number stays text where the field holds text", spec: map[string]any{"dst_port": "443"},
			expression: "dst_port=8443", want: map[string]any{"dst_port": "8443"},
		},
		{
			name: "a list replaces text", spec: map[string]any{"members": "a"},
			expression: "members=[a,b]", want: map[string]any{"members": []any{"a", "b"}},
		},
		{
			name: "cannot descend into a value", spec: map[string]any{"vlanId": 20},
			expression: "vlanId.inner=1", wantErr: true,
		},
		{
			name: "rejects an empty segment", spec: map[string]any{},
			expression: "a..b=1", wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assignments, parseErr := parseAssignments([]string{tc.expression})
			if parseErr != nil {
				t.Fatalf("parseAssignments(%q): %v", tc.expression, parseErr)
			}

			applyErr := assignments[0].apply(tc.spec)
			if tc.wantErr {
				if applyErr == nil {
					t.Fatalf("applying %q succeeded, want an error", tc.expression)
				}

				return
			}

			if applyErr != nil {
				t.Fatalf("applying %q: %v", tc.expression, applyErr)
			}

			if !reflect.DeepEqual(tc.spec, tc.want) {
				t.Errorf("after %q the spec is %#v, want %#v", tc.expression, tc.spec, tc.want)
			}
		})
	}
}

func TestUnsetPath(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		path        string
		wantRemoved bool
		want        map[string]any
	}{
		{name: "top level", path: "note", wantRemoved: true, want: map[string]any{"a": map[string]any{"b": 1, "c": 2}}},
		{name: "nested", path: "a.b", wantRemoved: true, want: map[string]any{"note": "x", "a": map[string]any{"c": 2}}},
		{name: "missing", path: "a.z", wantRemoved: false, want: map[string]any{"note": "x", "a": map[string]any{"b": 1, "c": 2}}},
		{name: "through a value", path: "note.z", wantRemoved: false, want: map[string]any{"note": "x", "a": map[string]any{"b": 1, "c": 2}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			spec := map[string]any{"note": "x", "a": map[string]any{"b": 1, "c": 2}}

			if removed := unsetPath(spec, tc.path); removed != tc.wantRemoved {
				t.Errorf("unsetPath(%q) = %t, want %t", tc.path, removed, tc.wantRemoved)
			}

			if !reflect.DeepEqual(spec, tc.want) {
				t.Errorf("after unsetting %q the spec is %#v, want %#v", tc.path, spec, tc.want)
			}
		})
	}
}

func TestCanceled(t *testing.T) {
	t.Parallel()

	original := []byte("# header\nkind: Network\n")

	cases := []struct {
		name   string
		edited string
		want   string
	}{
		{name: "untouched", edited: string(original), want: "the file was not changed."},
		{name: "emptied", edited: "", want: "the file was emptied."},
		{name: "only comments left", edited: "# header\n\n---\n", want: "the file was emptied."},
		{name: "edited", edited: "# header\nkind: Network\nspec: {}\n", want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := canceled(original, []byte(tc.edited)); got != tc.want {
				t.Errorf("canceled = %q, want %q", got, tc.want)
			}
		})
	}
}
