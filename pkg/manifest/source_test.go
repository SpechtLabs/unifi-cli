package manifest_test

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

func document(kind api.Kind, name, site string, spec map[string]any) api.Manifest {
	return api.Manifest{APIVersion: api.APIVersion, Kind: kind, Metadata: api.Metadata{Name: name, Site: site}, Spec: spec}
}

func namesOf(manifests []api.Manifest) []string {
	names := make([]string, 0, len(manifests))
	for _, document := range manifests {
		names = append(names, document.Metadata.Name)
	}

	return names
}

func TestCompare(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		before map[string]any
		after  map[string]any
		want   []manifest.Change
	}{
		{name: "equal", before: map[string]any{"a": 1, "b": map[string]any{"c": "x"}}, after: map[string]any{"a": int64(1), "b": map[string]any{"c": "x"}}, want: []manifest.Change{}},
		{
			name: "changed, added and removed leaves", before: map[string]any{"a": 1, "gone": true, "b": map[string]any{"c": "x"}},
			after: map[string]any{"a": 2, "new": "n", "b": map[string]any{"c": "y"}},
			want: []manifest.Change{
				{Path: "a", Old: int64(1), New: int64(2)}, {Path: "b.c", Old: "x", New: "y"},
				{Path: "gone", Old: true, New: nil}, {Path: "new", Old: nil, New: "n"},
			},
		},
		{
			name: "a new object is reported leaf by leaf", before: nil,
			after: map[string]any{"b": map[string]any{"c": "x", "d": map[string]any{"e": 1}}},
			want:  []manifest.Change{{Path: "b.c", Old: nil, New: "x"}, {Path: "b.d.e", Old: nil, New: int64(1)}},
		},
		{
			name: "a removed object is reported leaf by leaf", before: map[string]any{"b": map[string]any{"c": "x"}}, after: map[string]any{},
			want: []manifest.Change{{Path: "b.c", Old: "x", New: nil}},
		},
		{
			name: "lists compare as a whole", before: map[string]any{"l": []any{1, 2}}, after: map[string]any{"l": []any{1, 2, 3}},
			want: []manifest.Change{{Path: "l", Old: []any{int64(1), int64(2)}, New: []any{int64(1), int64(2), int64(3)}}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := manifest.Compare(tc.before, tc.after); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Compare = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestGroupBySite(t *testing.T) {
	t.Parallel()

	home := api.Site{ID: "1", Name: "Default", InternalReference: "default"}
	lake := api.Site{ID: "2", Name: "Lake House", InternalReference: "abc123"}
	sites := []api.Site{home, lake}

	cases := []struct {
		name      string
		manifests []api.Manifest
		selected  api.Site
		want      map[string][]string
		wantOrder []string
		wantErr   string
	}{
		{
			name: "no site goes to the selected one", selected: lake,
			manifests: []api.Manifest{document("Network", "A", "", nil), document("Network", "B", "", nil)},
			want:      map[string][]string{"Lake House": {"A", "B"}}, wantOrder: []string{"Lake House"},
		},
		{
			name: "sites by name, reference and ID, in controller order", selected: home,
			manifests: []api.Manifest{
				document("Network", "A", "lake house", nil), document("Network", "B", "", nil),
				document("Network", "C", "abc123", nil), document("Network", "D", "1", nil),
			},
			want: map[string][]string{"Default": {"B", "D"}, "Lake House": {"A", "C"}}, wantOrder: []string{"Default", "Lake House"},
		},
		{
			name: "unknown site", selected: home,
			manifests: []api.Manifest{document("Network", "A", "Mountain Hut", nil)},
			wantErr:   `The Network "A" targets the site "Mountain Hut", which the controller does not have.`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			groups, groupErr := manifest.GroupBySite(tc.manifests, sites, tc.selected)
			if tc.wantErr != "" {
				if groupErr == nil || groupErr.Error() != tc.wantErr {
					t.Fatalf("error = %v, want %q", groupErr, tc.wantErr)
				}

				if !strings.Contains(strings.Join(groupErr.Advice(), " "), "Default, Lake House") {
					t.Errorf("the advice does not list the sites: %v", groupErr.Advice())
				}

				return
			}

			if groupErr != nil {
				t.Fatal(groupErr)
			}

			order := []string{}
			for _, group := range groups {
				order = append(order, group.Site.Name)

				if got := namesOf(group.Manifests); !slices.Equal(got, tc.want[group.Site.Name]) {
					t.Errorf("site %q got %v, want %v", group.Site.Name, got, tc.want[group.Site.Name])
				}
			}

			if !slices.Equal(order, tc.wantOrder) {
				t.Errorf("sites in order %v, want %v", order, tc.wantOrder)
			}
		})
	}
}

func manifestText(name string) string {
	return "apiVersion: " + api.APIVersion + "\nkind: Network\nmetadata:\n  name: " + name + "\nspec:\n  vlanId: 10\n"
}

func TestReadSources(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	files := map[string]string{
		"b.yaml":        manifestText("B"),
		"a.yml":         manifestText("A1") + "---\n" + manifestText("A2"),
		"c.json":        `[{"apiVersion": "` + api.APIVersion + `", "kind": "Network", "metadata": {"name": "C1"}, "spec": {}}, {"apiVersion": "` + api.APIVersion + `", "kind": "Network", "metadata": {"name": "C2"}, "spec": {}}]`,
		"README.md":     "not a manifest",
		"sub/d.yaml":    manifestText("D"),
		"empty/.keep":   "",
		"broken/x.yaml": "kind: [",
	}

	for name, content := range files {
		path := filepath.Join(directory, name)
		if mkdirErr := os.MkdirAll(filepath.Dir(path), 0o750); mkdirErr != nil {
			t.Fatal(mkdirErr)
		}

		if writeErr := os.WriteFile(path, []byte(content), 0o600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}

	cases := []struct {
		name    string
		sources manifest.Sources
		want    []string
		wantErr string
	}{
		{name: "a file", sources: manifest.Sources{Paths: []string{filepath.Join(directory, "b.yaml")}}, want: []string{"B"}},
		{name: "a directory in name order", sources: manifest.Sources{Paths: []string{directory}}, want: []string{"A1", "A2", "B", "C1", "C2"}},
		{name: "a subdirectory", sources: manifest.Sources{Paths: []string{filepath.Join(directory, "sub")}, Recursive: true}, want: []string{"D"}},
		{
			name:    "standard input and a file, in the given order",
			sources: manifest.Sources{Paths: []string{"-", filepath.Join(directory, "b.yaml")}, Stdin: strings.NewReader(manifestText("S"))},
			want:    []string{"S", "B"},
		},
		{name: "nothing given", sources: manifest.Sources{}, wantErr: "No manifests were given."},
		{name: "a directory without manifests", sources: manifest.Sources{Paths: []string{filepath.Join(directory, "empty")}}, wantErr: "No manifests were found in"},
		{name: "a missing path", sources: manifest.Sources{Paths: []string{filepath.Join(directory, "nope.yaml")}}, wantErr: "cannot be read."},
		{name: "standard input without a reader", sources: manifest.Sources{Paths: []string{"-"}}, wantErr: "Standard input is not available"},
		{name: "a broken file names itself", sources: manifest.Sources{Paths: []string{directory}, Recursive: true}, wantErr: filepath.Join("broken", "x.yaml") + " is not valid YAML."},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			manifests, readErr := manifest.ReadSources(tc.sources, resource.Builtin())
			if tc.wantErr != "" {
				assertAdvised(t, readErr, tc.wantErr)

				return
			}

			if readErr != nil {
				t.Fatal(readErr)
			}

			if got := namesOf(manifests); !slices.Equal(got, tc.want) {
				t.Errorf("read %v, want %v", got, tc.want)
			}
		})
	}
}

func assertAdvised(t *testing.T, err humane.Error, want string) {
	t.Helper()

	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want one containing %q", err, want)
	}

	if len(err.Advice()) == 0 {
		t.Errorf("the error %q carries no advice", err.Error())
	}
}

func TestSlug(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		want string
	}{
		{name: "IoT", want: "iot"},
		{name: "Nordlicht Guest", want: "nordlicht-guest"},
		{name: "nas.home.arpa", want: "nas-home-arpa"},
		{name: "  Block IoT → Internal!  ", want: "block-iot-internal"},
		{name: "aa:bb:cc:dd:ee:ff", want: "aa-bb-cc-dd-ee-ff"},
		{name: "../../etc/passwd", want: "etc-passwd"},
		{name: "Büro", want: "büro"},
		{name: "***", want: "unnamed"},
		{name: "", want: "unnamed"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := manifest.Slug(tc.name); got != tc.want {
				t.Errorf("Slug(%q) = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

func TestWriteTree(t *testing.T) {
	t.Parallel()

	manifests := []api.Manifest{
		document(resource.KindNetwork, "IoT", "", map[string]any{"vlanId": 20}),
		document(resource.KindNetwork, "Guest Net", "Lake House", map[string]any{"vlanId": 30}),
		document(resource.KindWifiBroadcast, "Guest-Net", "", map[string]any{"enabled": true}),
		document(resource.KindWifiBroadcast, "Guest Net", "", map[string]any{"enabled": false}),
	}

	cases := []struct {
		name     string
		encoding manifest.Encoding
		want     []string
	}{
		{name: "yaml", encoding: manifest.EncodingYAML, want: []string{
			"default/networks/iot.yaml", "lake-house/networks/guest-net.yaml",
			"default/wifi-broadcasts/guest-net.yaml", "default/wifi-broadcasts/guest-net-2.yaml",
		}},
		{name: "json", encoding: manifest.EncodingJSON, want: []string{
			"default/networks/iot.json", "lake-house/networks/guest-net.json",
			"default/wifi-broadcasts/guest-net.json", "default/wifi-broadcasts/guest-net-2.json",
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			directory := t.TempDir()

			written, writeErr := manifest.WriteTree(directory, manifests, resource.Builtin(), tc.encoding, "Default")
			if writeErr != nil {
				t.Fatal(writeErr)
			}

			relative := make([]string, 0, len(written))
			for _, path := range written {
				inside, _ := filepath.Rel(directory, path)
				relative = append(relative, filepath.ToSlash(inside))
			}

			if !slices.Equal(relative, tc.want) {
				t.Errorf("wrote %v, want %v", relative, tc.want)
			}

			// Every file reads back as the manifest it was written from.
			read, readErr := manifest.ReadSources(manifest.Sources{Paths: []string{directory}, Recursive: true}, resource.Builtin())
			if readErr != nil {
				t.Fatal(readErr)
			}

			if len(read) != len(manifests) {
				t.Errorf("read back %d manifests, want %d", len(read), len(manifests))
			}
		})
	}
}

func TestEncode(t *testing.T) {
	t.Parallel()

	manifests := []api.Manifest{document(resource.KindNetwork, "IoT", "", map[string]any{"vlanId": 20})}

	cases := []struct {
		name     string
		encoding manifest.Encoding
		header   string
		want     string
	}{
		{
			name: "yaml with a header", encoding: manifest.EncodingYAML, header: "Site: Default\n\nApply with care.",
			want: "# Site: Default\n#\n# Apply with care.\n---\napiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Network\nmetadata:\n  name: IoT\nspec:\n  vlanId: 20\n",
		},
		{
			name: "yaml without a header", encoding: manifest.EncodingYAML,
			want: "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Network\nmetadata:\n  name: IoT\nspec:\n  vlanId: 20\n",
		},
		{
			name: "json never carries the header", encoding: manifest.EncodingJSON, header: "Site: Default",
			want: "[\n  {\n    \"apiVersion\": \"network.unifi.specht-labs.de/v1alpha1\",\n    \"kind\": \"Network\",\n    \"metadata\": {\n      \"name\": \"IoT\"\n    },\n    \"spec\": {\n      \"vlanId\": 20\n    }\n  }\n]\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var body bytes.Buffer
			if encodeErr := manifest.Encode(&body, manifests, tc.encoding, tc.header); encodeErr != nil {
				t.Fatal(encodeErr)
			}

			if body.String() != tc.want {
				t.Errorf("encoded:\n%s\nwant:\n%s", body.String(), tc.want)
			}

			decoded, decodeErr := manifest.Decode(&body, "the encoded stream", resource.Builtin())
			if decodeErr != nil || len(decoded) != 1 || decoded[0].Metadata.Name != "IoT" {
				t.Errorf("the encoding does not decode back: %v, %v", decoded, decodeErr)
			}
		})
	}
}

func TestSummaries(t *testing.T) {
	t.Parallel()

	step := func(action manifest.Action) manifest.Step { return manifest.Step{Action: action} }
	failure := humane.New("The controller rejected the object.", "Fix the manifest.")

	results := []manifest.Result{
		{Step: step(manifest.ActionCreate)}, {Step: step(manifest.ActionCreate), Error: failure},
		{Step: step(manifest.ActionUpdate)}, {Step: step(manifest.ActionDelete)},
		{Step: step(manifest.ActionUnchanged)}, {Step: step(manifest.ActionUnchanged)},
	}

	plan := manifest.Plan{}
	for _, result := range results {
		plan.Steps = append(plan.Steps, result.Step)
	}

	cases := []struct {
		name string
		got  manifest.Summary
		want manifest.Summary
	}{
		{name: "results count failures apart", got: manifest.Summarize(results), want: manifest.Summary{Created: 1, Updated: 1, Deleted: 1, Unchanged: 2, Failed: 1}},
		{name: "a plan counts what it would do", got: plan.Summary(), want: manifest.Summary{Created: 2, Updated: 1, Deleted: 1, Unchanged: 2}},
		{name: "summaries add up", got: manifest.Summarize(results).Add(plan.Summary()), want: manifest.Summary{Created: 3, Updated: 2, Deleted: 2, Unchanged: 4, Failed: 1}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if tc.got != tc.want {
				t.Errorf("summary = %+v, want %+v", tc.got, tc.want)
			}
		})
	}

	if summary := manifest.Summarize(results); summary.Changed() != 3 || summary.Total() != 6 {
		t.Errorf("Changed() = %d, Total() = %d; want 3 and 6", summary.Changed(), summary.Total())
	}
}
