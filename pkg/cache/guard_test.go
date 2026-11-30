package cache_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/cache"
)

func TestLooksSecret(t *testing.T) {
	t.Parallel()

	cases := []struct {
		key  string
		want bool
	}{
		{key: "apiKey", want: true},
		{key: "api_key", want: true},
		{key: "APIKey", want: true},
		{key: "apikey", want: true},
		{key: "x_passphrase", want: true},
		{key: "xPassphrase", want: true},
		{key: "X_anything", want: true},
		{key: "password", want: true},
		{key: "wifiPassword", want: true},
		{key: "clientSecret", want: true},
		{key: "sessionToken", want: true},
		{key: "cookie", want: true},
		{key: "privateKey", want: true},
		{key: "pre-shared-key", want: true},
		{key: "psk", want: true},
		{key: "Authorization", want: true},
		{key: "keyId", want: false},
		{key: "keyName", want: false},
		{key: "key", want: false},
		{key: "monkey", want: false},
		{key: "name", want: false},
		{key: "id", want: false},
		{key: "internalReference", want: false},
		{key: "tokenizer", want: false},
		{key: "passwordless", want: false},
		{key: "", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			t.Parallel()

			if got := cache.LooksSecret(tc.key, ""); got != tc.want {
				t.Errorf("LooksSecret(%q) = %t, want %t", tc.key, got, tc.want)
			}
		})
	}
}

func TestGuard(t *testing.T) {
	t.Parallel()

	type account struct {
		Name   string `json:"name"`
		APIKey string `json:"apiKey,omitempty"`
	}

	cases := []struct {
		name      string
		value     any
		matcher   cache.SecretMatcher
		wantField string
		wantJSON  string
	}{
		{name: "plain data passes", value: []string{"nas", "printer"}, wantJSON: `["nas","printer"]`},
		{name: "a struct without secrets passes", value: account{Name: "home"}, wantJSON: `{"name":"home"}`},
		{name: "a secret at the top is refused", value: account{Name: "home", APIKey: "k"}, wantField: "apiKey"},
		{name: "a secret deep inside is refused with its path", value: map[string]any{"wifi": []any{map[string]any{"name": "Home", "security": map[string]any{"x_passphrase": "hunter2"}}}}, wantField: "wifi.security.x_passphrase"},
		{name: "the first secret in key order is named", value: map[string]any{"token": "t", "password": "p"}, wantField: "password"},
		{name: "an empty secret field is harmless", value: map[string]any{"password": "", "token": nil, "secret": false, "cookies": []any{}}, wantJSON: `{"cookies":[],"password":"","secret":false,"token":null}`},
		{name: "a secret that is a number is still a secret", value: map[string]any{"otp": 123456}, wantField: "otp"},
		{name: "a secret that is an object is still a secret", value: map[string]any{"secrets": map[string]any{"a": 1}}, wantField: "secrets"},
		{
			name:  "a custom matcher sees the parent",
			value: map[string]any{"security": map[string]any{"key": "abc"}, "sort": map[string]any{"key": "name"}},
			matcher: func(key, parent string) bool {
				return key == "key" && parent == "security"
			},
			wantField: "security.key",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			encoded, guardErr := cache.Guard(tc.value, tc.matcher)

			if tc.wantField == "" {
				if guardErr != nil || string(encoded) != tc.wantJSON {
					t.Fatalf("Guard = %s, %v; want %s", encoded, guardErr, tc.wantJSON)
				}

				return
			}

			if guardErr == nil || !cache.IsSecret(guardErr) || len(guardErr.Advice()) == 0 {
				t.Fatalf("Guard error = %v, want a SecretError with advice", guardErr)
			}

			if want := (cache.SecretError{Field: tc.wantField}).Error(); guardErr.Cause().Error() != want {
				t.Errorf("cause = %q, want %q", guardErr.Cause().Error(), want)
			}
		})
	}

	t.Run("a value that is not JSON is refused", func(t *testing.T) {
		t.Parallel()

		if _, guardErr := cache.Guard(make(chan int), nil); guardErr == nil || cache.IsSecret(guardErr) {
			t.Errorf("Guard error = %v, want an encoding failure", guardErr)
		}
	})
}

// TestLooksSecretSharesTheClassifier pins that the cache guard judges keys
// by the shared classifier of pkg/secret.
func TestLooksSecretSharesTheClassifier(t *testing.T) {
	t.Parallel()

	cases := []struct {
		key    string
		parent string
		want   bool
	}{
		{key: "community", want: true},
		{key: "passcode", want: true},
		{key: "authKey", want: true},
		{key: "key", parent: "security", want: true},
		{key: "key", parent: "labels", want: false},
		{key: "publicKey", want: false},
		{key: "x_ssh_auth_password_enabled", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.parent+"/"+tc.key, func(t *testing.T) {
			t.Parallel()

			if got := cache.LooksSecret(tc.key, tc.parent); got != tc.want {
				t.Errorf("LooksSecret(%q, %q) = %t, want %t", tc.key, tc.parent, got, tc.want)
			}
		})
	}
}
