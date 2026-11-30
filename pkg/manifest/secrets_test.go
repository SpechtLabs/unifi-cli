package manifest_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

func TestIsSecretKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		key    string
		parent string
		want   bool
	}{
		{key: "x_passphrase", want: true},
		{key: "x_secret", parent: "auth_servers", want: true},
		{key: "X_Private_Key", want: true},
		{key: "x_shared_key", want: true},
		{key: "x_iapp_key", want: true},
		{key: "x_ssh_password", want: true},
		{key: "passphrase", parent: "securityConfiguration", want: true},
		{key: "wan_password", want: true},
		{key: "radiusSecret", want: true},
		{key: "privateKey", want: true},
		{key: "private_key", want: true},
		{key: "presharedKey", want: true},
		{key: "ipsec_psk", want: true},
		{key: "apiToken", want: true},
		{key: "key", parent: "securityConfiguration", want: true},
		{key: "key", parent: "auth", want: true},
		{key: "key", want: false},
		{key: "key", parent: "items", want: false},
		{key: "x_ssh_username", want: false},
		{key: "wan_username", want: false},
		{key: "name", want: false},
		{key: "vlanId", want: false},
		{key: "ip", parent: "auth_servers", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.parent+"/"+tc.key, func(t *testing.T) {
			t.Parallel()

			if got := manifest.IsSecretKey(tc.key, tc.parent); got != tc.want {
				t.Errorf("IsSecretKey(%q, %q) = %t, want %t", tc.key, tc.parent, got, tc.want)
			}
		})
	}
}

func radiusSpec() map[string]any {
	return map[string]any{
		"vlan_enabled":                true,
		"x_ssh_auth_password_enabled": false,
		"x_empty":                     "",
		"auth_servers": []any{
			map[string]any{"ip": "192.168.1.1", "port": int64(1812), "x_secret": "first"},
			map[string]any{"ip": "192.168.1.2", "port": int64(1812), "x_secret": "second"},
		},
		"securityConfiguration": map[string]any{"type": "WPA2", "passphrase": "hunter2", "key": "abc"},
		"x_ssh_keys":            []any{"ssh-ed25519 AAAA"},
	}
}

func TestRedact(t *testing.T) {
	t.Parallel()

	original := radiusSpec()
	redacted := manifest.Redact(original)

	want := map[string]any{
		"vlan_enabled":                true,
		"x_ssh_auth_password_enabled": false,
		"x_empty":                     "",
		"auth_servers": []any{
			map[string]any{"ip": "192.168.1.1", "port": int64(1812), "x_secret": manifest.Redacted},
			map[string]any{"ip": "192.168.1.2", "port": int64(1812), "x_secret": manifest.Redacted},
		},
		"securityConfiguration": map[string]any{"type": "WPA2", "passphrase": manifest.Redacted, "key": manifest.Redacted},
		"x_ssh_keys":            []any{manifest.Redacted},
	}

	if !reflect.DeepEqual(redacted, want) {
		t.Errorf("Redact = %#v\nwant %#v", redacted, want)
	}

	if !reflect.DeepEqual(original, radiusSpec()) {
		t.Errorf("Redact changed its input: %#v", original)
	}

	if manifest.Redact(nil) != nil {
		t.Errorf("Redact(nil) is not nil")
	}
}

func TestUnredact(t *testing.T) {
	t.Parallel()

	actual := radiusSpec()

	cases := []struct {
		name    string
		desired map[string]any
		actual  map[string]any
		want    func() map[string]any
		wantErr string
	}{
		{
			name: "redacted values keep what the controller has", desired: manifest.Redact(actual), actual: actual,
			want: radiusSpec,
		},
		{
			name: "a real value replaces the secret", actual: actual,
			desired: map[string]any{"auth_servers": []any{map[string]any{"ip": "192.168.1.1", "x_secret": "new"}, map[string]any{"x_secret": manifest.Redacted}}},
			want: func() map[string]any {
				return map[string]any{"auth_servers": []any{map[string]any{"ip": "192.168.1.1", "x_secret": "new"}, map[string]any{"x_secret": "second"}}}
			},
		},
		{
			name: "nothing to keep for a new object", desired: manifest.Redact(actual), actual: nil,
			wantErr: `"auth_servers[0].x_secret"`,
		},
		{
			name: "nothing to keep for a new list item", actual: actual,
			desired: map[string]any{"auth_servers": []any{
				map[string]any{"x_secret": manifest.Redacted}, map[string]any{"x_secret": manifest.Redacted}, map[string]any{"ip": "192.168.1.3", "x_secret": manifest.Redacted},
			}},
			wantErr: `"auth_servers[2].x_secret"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			restored, restoreErr := manifest.Unredact(tc.desired, tc.actual, `RADIUS profile "Default"`)
			if tc.wantErr != "" {
				assertAdvised(t, restoreErr, tc.wantErr)

				if !strings.Contains(strings.Join(restoreErr.Advice(), " "), "--show-secrets") {
					t.Errorf("the advice does not mention --show-secrets: %v", restoreErr.Advice())
				}

				return
			}

			if restoreErr != nil {
				t.Fatal(restoreErr)
			}

			if !reflect.DeepEqual(restored, tc.want()) {
				t.Errorf("Unredact = %#v\nwant %#v", restored, tc.want())
			}
		})
	}
}

func TestRedactChanges(t *testing.T) {
	t.Parallel()

	servers := func(secret string) []any {
		return []any{map[string]any{"ip": "192.168.1.1", "x_secret": secret}}
	}

	cases := []struct {
		name   string
		change manifest.Change
		want   manifest.Change
	}{
		{
			name:   "a changed secret shows nothing but that it changed",
			change: manifest.Change{Path: "x_passphrase", Old: "old", New: "new"},
			want:   manifest.Change{Path: "x_passphrase", Old: manifest.Redacted, New: manifest.Redacted, Secret: true},
		},
		{
			name:   "a new secret",
			change: manifest.Change{Path: "securityConfiguration.passphrase", Old: nil, New: "new"},
			want:   manifest.Change{Path: "securityConfiguration.passphrase", Old: nil, New: manifest.Redacted, Secret: true},
		},
		{
			name:   "a secret nested in a list",
			change: manifest.Change{Path: "auth_servers", Old: servers("old"), New: servers("new")},
			want:   manifest.Change{Path: "auth_servers", Old: servers(manifest.Redacted), New: servers(manifest.Redacted), Secret: true},
		},
		{
			name:   "other fields stay as they are",
			change: manifest.Change{Path: "vlanId", Old: int64(20), New: int64(21)},
			want:   manifest.Change{Path: "vlanId", Old: int64(20), New: int64(21)},
		},
		{
			name:   "a switch with a secret-looking name is not a secret",
			change: manifest.Change{Path: "x_ssh_enabled", Old: true, New: false},
			want:   manifest.Change{Path: "x_ssh_enabled", Old: true, New: false},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := manifest.RedactChanges([]manifest.Change{tc.change})
			if !reflect.DeepEqual(got, []manifest.Change{tc.want}) {
				t.Errorf("RedactChanges = %#v\nwant %#v", got, tc.want)
			}
		})
	}
}

func TestSecretsThroughExportPlanAndApply(t *testing.T) {
	t.Parallel()

	registry := resource.Builtin()
	site := api.Site{ID: "1", Name: "Default"}

	client := newFakeClient()
	client.seed(resource.KindRadiusProfile, "Office", map[string]any{
		"name": "Office", "vlan_enabled": true,
		"auth_servers": []any{map[string]any{"ip": "192.168.1.1", "port": int64(1812), "x_secret": "s3cr3t"}},
	})

	redacted, _, exportErr := manifest.Export(context.Background(), client, site, registry, manifest.ExportOptions{})
	if exportErr != nil {
		t.Fatal(exportErr)
	}

	if text := encoded(t, redacted); strings.Contains(text, "s3cr3t") || !strings.Contains(text, "x_secret: "+manifest.Redacted) {
		t.Fatalf("the default export leaks or lacks the redaction:\n%s", text)
	}

	plain, _, _ := manifest.Export(context.Background(), client, site, registry, manifest.ExportOptions{ShowSecrets: true})
	if text := encoded(t, plain); !strings.Contains(text, "x_secret: s3cr3t") {
		t.Fatalf("the export with secrets lacks them:\n%s", text)
	}

	// A redacted export plans nothing: the secret is left alone.
	plan, planErr := manifest.MakePlan(context.Background(), client, site, registry, redacted, manifest.PlanOptions{})
	if planErr != nil || plan.Changed() {
		t.Fatalf("the redacted export plans changes: %+v, %v", plan.Steps, planErr)
	}

	// Changing another field keeps the secret in what is sent, and the
	// plan's changes never show it.
	redacted[0].Spec["vlan_enabled"] = false
	redacted[0].Spec["auth_servers"].([]any)[0].(map[string]any)["port"] = int64(1645)

	plan, planErr = manifest.MakePlan(context.Background(), client, site, registry, redacted, manifest.PlanOptions{})
	if planErr != nil {
		t.Fatal(planErr)
	}

	sent := plan.Steps[0].Manifest.Spec["auth_servers"].([]any)[0].(map[string]any)
	if sent["x_secret"] != "s3cr3t" || sent["port"] != int64(1645) {
		t.Errorf("the update would send %v", sent)
	}

	for _, change := range plan.Steps[0].Changes {
		if strings.Contains(fmt.Sprint(change), "s3cr3t") {
			t.Errorf("the change %+v shows the secret", change)
		}
	}

	// On another controller there is no secret to keep: creating fails.
	_, createErr := manifest.MakePlan(context.Background(), newFakeClient(), site, registry, redacted, manifest.PlanOptions{})
	assertAdvised(t, createErr, `The new RADIUS profile "Office" leaves "auth_servers[0].x_secret" redacted`)
}

func encoded(t *testing.T, manifests []api.Manifest) string {
	t.Helper()

	var body strings.Builder
	if encodeErr := manifest.EncodeYAML(&body, manifests); encodeErr != nil {
		t.Fatal(encodeErr)
	}

	return body.String()
}
