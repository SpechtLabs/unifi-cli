package manifest_test

import (
	"context"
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

func TestDecodeKindsAndDocuments(t *testing.T) {
	t.Parallel()

	doc := func(kind, rest string) string {
		return "apiVersion: " + api.APIVersion + "\nkind: " + kind + "\n" + rest
	}

	cases := []struct {
		name      string
		input     string
		wantKinds []api.Kind
		wantErr   string
		wantHint  string
	}{
		{name: "canonical kind", input: doc("Network", "metadata:\n  name: A\nspec: {}\n"), wantKinds: []api.Kind{"Network"}},
		{name: "case is normalized", input: doc("network", "metadata:\n  name: A\nspec: {}\n") + "---\n" + doc("WIFIBROADCAST", "metadata:\n  name: B\nspec: {}\n"), wantKinds: []api.Kind{"Network", "WifiBroadcast"}},
		{name: "a plural is not a kind", input: doc("networks", "metadata:\n  name: A\nspec: {}\n"), wantErr: `Document 1 of the test has the kind "networks", which is not how manifests name a kind.`, wantHint: "Did you mean `kind: Network`?"},
		{name: "a slug is not a kind", input: doc("wifi-broadcasts", "metadata:\n  name: A\nspec: {}\n"), wantErr: `has the kind "wifi-broadcasts"`, wantHint: "Did you mean `kind: WifiBroadcast`?"},
		{name: "unknown kind", input: doc("Netwrk", "metadata:\n  name: A\nspec: {}\n"), wantErr: `has the unknown kind "Netwrk"`, wantHint: "Use one of: Network"},
		{name: "empty documents are skipped and still counted", input: "---\n---\n# only a comment\n---\n" + doc("Network", "metadata:\n  name: A\n"), wantErr: `Document 3 of the test (Network "A") has no spec.`, wantHint: "Add a spec"},
		{name: "documents are counted, not manifests", input: "---\n" + doc("Network", "metadata:\n  name: A\nspec: {}\n") + "---\n---\nkind: [\n", wantErr: "Document 3 of the test is not valid YAML."},
		{name: "metadata without a kind", input: "apiVersion: " + api.APIVersion + "\nmetadata:\n  name: A\nspec: {}\n", wantErr: "Document 1 of the test has no kind.", wantHint: "Set kind to one of"},
		{name: "metadata alone", input: "metadata:\n  name: A\n", wantErr: `Document 1 of the test has the apiVersion "".`, wantHint: "Set apiVersion"},
		{name: "every item of a list belongs to its document", input: "- " + strings.ReplaceAll(doc("Network", "metadata:\n  name: A\nspec: {}\n"), "\n", "\n  ") + "\n- kind: Network\n", wantErr: `Document 1 of the test has the apiVersion "".`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			manifests, decodeErr := manifest.Decode(strings.NewReader(tc.input), "the test", resource.Builtin())
			if tc.wantErr != "" {
				assertAdvised(t, decodeErr, tc.wantErr)

				if !strings.Contains(strings.Join(decodeErr.Advice(), "\n"), tc.wantHint) {
					t.Errorf("the advice lacks %q: %v", tc.wantHint, decodeErr.Advice())
				}

				return
			}

			if decodeErr != nil {
				t.Fatal(decodeErr)
			}

			kinds := []api.Kind{}
			for _, document := range manifests {
				kinds = append(kinds, document.Kind)
			}

			if !slices.Equal(kinds, tc.wantKinds) {
				t.Errorf("decoded the kinds %v, want %v", kinds, tc.wantKinds)
			}
		})
	}
}

func TestPlanRefusesManifestsNoKindConsumes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		kind     api.Kind
		wantErr  string
		wantHint string
	}{
		{name: "plural", kind: "networks", wantErr: `The manifest "Lab" has the kind "networks", which cannot be planned.`, wantHint: "Did you mean `kind: Network`?"},
		{name: "wrong case", kind: "network", wantErr: `has the kind "network"`, wantHint: "Did you mean `kind: Network`?"},
		{name: "unknown", kind: "Gadget", wantErr: `has the kind "Gadget"`, wantHint: "Use one of: Network"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			desired := []api.Manifest{{APIVersion: api.APIVersion, Kind: tc.kind, Metadata: api.Metadata{Name: "Lab"}, Spec: map[string]any{"vlanId": 70}}}

			plan, planErr := manifest.MakePlan(context.Background(), newFakeClient(), api.Site{ID: "1", Name: "Default"}, resource.Builtin(), desired, manifest.PlanOptions{})
			if planErr == nil {
				t.Fatalf("the plan silently has %d steps for a manifest no kind consumes", len(plan.Steps))
			}

			assertAdvised(t, planErr, tc.wantErr)

			if !strings.Contains(strings.Join(planErr.Advice(), "\n"), tc.wantHint) {
				t.Errorf("the advice lacks %q: %v", tc.wantHint, planErr.Advice())
			}
		})
	}
}

func TestWriteTreeNeverOverwritesOnSlugCollisions(t *testing.T) {
	t.Parallel()

	names := []string{"Guest", "Guest 2", "Guest!", "guest", "Guest-2", "Guest 3"}

	manifests := make([]api.Manifest, 0, len(names))
	for index, name := range names {
		manifests = append(manifests, document(resource.KindNetwork, name, "", map[string]any{"vlanId": 30 + index}))
	}

	directory := t.TempDir()

	written, writeErr := manifest.WriteTree(directory, manifests, resource.Builtin(), manifest.EncodingYAML, "Default")
	if writeErr != nil {
		t.Fatal(writeErr)
	}

	if unique := slices.Compact(slices.Sorted(slices.Values(written))); len(unique) != len(names) {
		t.Fatalf("%d objects were written to %d distinct files: %v", len(names), len(unique), written)
	}

	read, readErr := manifest.ReadSources(manifest.Sources{Paths: []string{directory}, Recursive: true}, resource.Builtin())
	if readErr != nil {
		t.Fatal(readErr)
	}

	got := namesOf(read)
	slices.Sort(got)
	slices.Sort(names)

	if !slices.Equal(got, names) {
		t.Errorf("the tree holds %v, want every object: %v", got, names)
	}
}

func TestWriteFileTightensAnExistingFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "site.yaml")
	if writeErr := os.WriteFile(path, []byte("old content\n"), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}

	manifests := []api.Manifest{document(resource.KindNetwork, "IoT", "", map[string]any{"x_passphrase": "hunter2"})}
	if writeErr := manifest.WriteFile(path, manifests, manifest.EncodingYAML, ""); writeErr != nil {
		t.Fatal(writeErr)
	}

	info, statErr := os.Stat(path)
	if statErr != nil {
		t.Fatal(statErr)
	}

	if info.Mode().Perm() != 0o600 {
		t.Errorf("the rewritten file has the mode %v, want 0600", info.Mode().Perm())
	}

	content, _ := os.ReadFile(path)
	if strings.Contains(string(content), "old content") || !strings.Contains(string(content), "hunter2") {
		t.Errorf("the file was not replaced:\n%s", content)
	}

	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".unifi-export-*"))
	if len(leftovers) > 0 {
		t.Errorf("temporary files were left behind: %v", leftovers)
	}
}

func TestSecretKeysBeyondThePrefix(t *testing.T) {
	t.Parallel()

	cases := []struct {
		key  string
		want bool
	}{
		{key: "community", want: true}, {key: "snmp_community", want: true}, {key: "apiKey", want: true}, {key: "api_key", want: true},
		{key: "authKey", want: true}, {key: "auth_key", want: true}, {key: "sharedKey", want: true}, {key: "encryptionKey", want: true},
		{key: "passcode", want: true}, {key: "pin", want: true}, {key: "sim_pin", want: true}, {key: "simPin", want: true},
		{key: "publicKey", want: false}, {key: "keyId", want: false}, {key: "x_ssh_enabled", want: false},
		{key: "x_ssh_auth_password_enabled", want: false}, {key: "pingConflictDetectionEnabled", want: false}, {key: "pinned", want: false},
		{key: "spinDown", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			t.Parallel()

			if got := manifest.IsSecretKey(tc.key, ""); got != tc.want {
				t.Errorf("IsSecretKey(%q) = %t, want %t", tc.key, got, tc.want)
			}
		})
	}
}

func TestRedactCoversSecretsOfEveryType(t *testing.T) {
	t.Parallel()

	redacted := manifest.Redact(map[string]any{
		"community": "public", "pin": int64(1234), "passcode": 987654.0, "x_secret_flag": true, "x_ssh_enabled": true,
		"port": int64(161), "x_keys": []any{int64(1), "two"}, "x_none": nil,
	})

	want := map[string]any{
		"community": manifest.Redacted, "pin": manifest.Redacted, "passcode": manifest.Redacted, "x_secret_flag": manifest.Redacted, "x_ssh_enabled": true,
		"port": int64(161), "x_keys": []any{manifest.Redacted, manifest.Redacted}, "x_none": nil,
	}

	if !reflect.DeepEqual(redacted, want) {
		t.Errorf("Redact = %#v\nwant %#v", redacted, want)
	}
}

func server(ip string, port int64, secret string) map[string]any {
	return map[string]any{"ip": ip, "port": port, "x_secret": secret}
}

func TestUnredactMatchesListItemsByIdentity(t *testing.T) {
	t.Parallel()

	actual := map[string]any{
		"auth_servers": []any{server("10.0.0.1", 1812, "first"), server("10.0.0.2", 1812, "second"), server("10.0.0.2", 1813, "third")},
		"x_tokens":     []any{"a", "b"},
		"anonymous":    []any{map[string]any{"x_secret": "one"}, map[string]any{"x_secret": "two"}},
	}

	servers := func(items ...map[string]any) map[string]any {
		list := make([]any, 0, len(items))
		for _, item := range items {
			list = append(list, item)
		}

		return map[string]any{"auth_servers": list}
	}

	cases := []struct {
		name    string
		desired map[string]any
		want    map[string]any
		wantErr string
	}{
		{
			name:    "a removed item does not shift the secrets",
			desired: servers(server("10.0.0.2", 1812, manifest.Redacted)),
			want:    servers(server("10.0.0.2", 1812, "second")),
		},
		{
			name:    "reordered items keep their own secrets",
			desired: servers(server("10.0.0.2", 1813, manifest.Redacted), server("10.0.0.1", 1812, manifest.Redacted)),
			want:    servers(server("10.0.0.2", 1813, "third"), server("10.0.0.1", 1812, "first")),
		},
		{
			name:    "a changed port is followed where the address is unique",
			desired: servers(server("10.0.0.1", 1645, manifest.Redacted)),
			want:    servers(server("10.0.0.1", 1645, "first")),
		},
		{
			name:    "an item the controller does not have",
			desired: servers(server("10.0.0.9", 1812, manifest.Redacted)),
			wantErr: `"auth_servers[0].x_secret"`,
		},
		{
			name:    "an ambiguous item",
			desired: servers(server("10.0.0.2", 1900, manifest.Redacted)),
			wantErr: `"auth_servers[0].x_secret"`,
		},
		{
			name:    "items without identity are matched by position while the length agrees",
			desired: map[string]any{"x_tokens": []any{manifest.Redacted, "new"}, "anonymous": []any{map[string]any{"x_secret": manifest.Redacted}, map[string]any{"x_secret": "changed"}}},
			want:    map[string]any{"x_tokens": []any{"a", "new"}, "anonymous": []any{map[string]any{"x_secret": "one"}, map[string]any{"x_secret": "changed"}}},
		},
		{
			name:    "items without identity and another length cannot be matched",
			desired: map[string]any{"x_tokens": []any{manifest.Redacted}},
			wantErr: `"x_tokens[0]"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			restored, restoreErr := manifest.Unredact(tc.desired, actual, `RADIUS profile "Office"`)
			if tc.wantErr != "" {
				assertAdvised(t, restoreErr, tc.wantErr)

				return
			}

			if restoreErr != nil {
				t.Fatal(restoreErr)
			}

			if !reflect.DeepEqual(manifest.Normalize(restored), manifest.Normalize(tc.want)) {
				t.Errorf("Unredact = %#v\nwant %#v", restored, tc.want)
			}
		})
	}
}

func TestExportLeavesTheClientsListingAlone(t *testing.T) {
	t.Parallel()

	client := realisticClient()

	before := exportedIDs(client.objects[resource.KindFirewallPolicy])
	specBefore := len(client.objects[resource.KindFirewallPolicy][0].Spec)

	if _, _, exportErr := manifest.Export(context.Background(), sharingClient{client}, api.Site{ID: "1", Name: "Default"}, resource.Builtin(), manifest.ExportOptions{}); exportErr != nil {
		t.Fatal(exportErr)
	}

	if after := exportedIDs(client.objects[resource.KindFirewallPolicy]); !slices.Equal(after, before) {
		t.Errorf("the export reordered or dropped the client's objects:\n%v\n%v", before, after)
	}

	if after := client.objects[resource.KindFirewallPolicy][0]; len(after.Spec) != specBefore || after.Metadata.ID == "" {
		t.Errorf("the export changed an object of the client: %+v", after)
	}
}

// sharingClient hands out its own slices, the way a caching client does.
type sharingClient struct {
	*fakeClient
}

func (client sharingClient) ListResources(_ context.Context, _ api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	return client.objects[descriptor.Kind], nil
}
