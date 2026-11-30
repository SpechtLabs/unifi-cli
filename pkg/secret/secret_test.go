package secret_test

import (
	"reflect"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/secret"
)

func TestIsKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		keys []string
		want bool
	}{
		{name: "unifi prefix", keys: []string{"x_passphrase", "x_secret", "x_private_key", "x_iapp_key", "X_PASSWORD", "x_shadow", "x_ssh_keys", "x_authkey", "x_mgmt_key"}, want: true},
		{name: "passwords", keys: []string{"password", "Password", "passwd", "userPassword", "user_password", "passphrase", "wifiPassphrase", "xPassphrase", "passwords"}, want: true},
		{name: "codes and pins", keys: []string{"passcode", "guest_passcode", "pin", "PIN", "guestPin", "sim_pin", "otp", "one_time_otp"}, want: true},
		{name: "secrets and tokens", keys: []string{"secret", "secrets", "clientSecret", "radius_secret", "token", "tokens", "sessionToken", "access_token", "csrfToken", "X-CSRF-Token"}, want: true},
		{name: "cookies and headers", keys: []string{"cookie", "cookies", "Cookie", "Set-Cookie", "authorization", "Authorization", "proxy-authorization", "X-API-KEY"}, want: true},
		{name: "snmp community", keys: []string{"community", "snmp_community", "snmpCommunity"}, want: true},
		{name: "pre-shared keys", keys: []string{"psk", "wpa_psk", "preshared", "presharedKey", "preshared_key", "pre_shared_key", "preSharedKey", "presharedkey"}, want: true},
		{name: "key suffix", keys: []string{"apiKey", "api_key", "APIKey", "API_KEY", "api-key", "apikey", "authKey", "auth_key", "sharedKey", "encryptionKey", "privateKey", "private_key", "privatekey", "wpa2Key", "fullApiKey", "maskedApiKey", "apiKeys", "licenseKey"}, want: true},
		{name: "public and structural keys", keys: []string{"publicKey", "public_key", "PublicKey", "pubKey", "cacheKey", "sort_key", "primaryKey", "foreignKey", "groupKey", "idempotencyKey"}, want: false},
		{name: "public keys behind the unifi prefix", keys: []string{"x_public_key", "x_publickey", "X_PUBLIC_KEY", "x_wireguard_public_key", "x_wg_pubkey", "x_peer_public_keys", "wireguardPublicKey", "publickey", "x_cache_key"}, want: false},
		{name: "switches and users behind the unifi prefix", keys: []string{"x_ssh_enabled", "x_ssh_auth_password_enabled", "x_passphrase_enabled", "x_ssh_username", "x_api_username", "x_radius_user", "x_mgmt_key_id"}, want: false},
		{name: "private keys behind the unifi prefix", keys: []string{"x_private_key", "x_privatekey", "x_wireguard_private_key", "x_preshared_key"}, want: true},
		{name: "bare key", keys: []string{"key", "Key", "keys"}, want: false},
		{name: "descriptions of keys", keys: []string{"keyId", "key_id", "keyName", "keyType", "keyExpiresAt", "key_expires_at", "apiKeyId", "apiKeyName", "keyCount", "keyLength"}, want: false},
		{name: "descriptions of secrets", keys: []string{"tokenType", "tokenExpiresAt", "passwordLength", "secretName", "secretId", "passwordPolicy", "tokenTtl", "passwordExpiry", "cookieName", "pinRequired", "passwordUpdatedAt", "tokenLastUsedAt"}, want: false},
		{name: "switches", keys: []string{"x_ssh_auth_password_enabled", "password_enabled", "passwordEnabled", "x_ssh_enabled", "psk_enabled", "tokenRequired", "snmp_community_enabled"}, want: false},
		{name: "users", keys: []string{"username", "x_ssh_username", "radiusUser", "radius_user", "userName", "token_user", "x_username", "sshusername"}, want: false},
		{name: "plain fields", keys: []string{"", "name", "mac", "ip", "keyboard", "monkey", "turkey", "hostname", "pinned", "spinner", "communityName", "author", "authority", "tokens_per_second_id", "essid", "ssid", "id", "_", "42"}, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			for _, key := range tc.keys {
				if got := secret.IsKey(key); got != tc.want {
					t.Errorf("IsKey(%q) = %v, want %v", key, got, tc.want)
				}
			}
		})
	}
}

// TestIsKeyKnowsEveryOldKey pins every key and word the three classifiers
// this package replaced knew: the application log's, the cache guard's and
// the manifest redactor's.
func TestIsKeyKnowsEveryOldKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		keys []string
	}{
		{name: "log redactor", keys: []string{"apikey", "password", "passwd", "passphrase", "secret", "secrets", "token", "tokens", "cookie", "cookies", "authorization", "otp", "api_key", "apiKey", "X-API-KEY", "Set-Cookie", "sessionToken", "api.key", "API KEY", "session_keys"}},
		{name: "cache guard", keys: []string{"password", "passwd", "passphrase", "secret", "secrets", "token", "tokens", "cookie", "cookies", "apikey", "psk", "authorization", "otp", "api key", "private key", "pre shared key", "preshared key", "xPassphrase", "x_anything"}},
		{name: "manifest redactor", keys: []string{"x_passphrase", "x_secret", "x_private_key", "passphrase", "password", "secret", "privatekey", "preshared", "psk", "token", "wpaPassphrase", "radius_secret", "private-key", "pre-shared-key", "auth_token"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			for _, key := range tc.keys {
				if !secret.IsKey(key) {
					t.Errorf("IsKey(%q) = false, want true", key)
				}
			}
		})
	}
}

func TestIsKeyIn(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		key    string
		parent string
		want   bool
	}{
		{name: "bare key at the top level", key: "key", parent: "", want: false},
		{name: "bare key in a plain object", key: "key", parent: "labels", want: false},
		{name: "bare key in a security object", key: "key", parent: "security", want: true},
		{name: "bare key in a radius object", key: "Key", parent: "radiusProfile", want: true},
		{name: "bare keys in a wireguard object", key: "keys", parent: "x_wireguard", want: true},
		{name: "bare key in an authentication object", key: "key", parent: "Authentication", want: true},
		{name: "bare key in vpn, ssh, ipsec, wpa, credential objects", key: "key", parent: "ssh", want: true},
		{name: "secret key whatever the parent", key: "x_passphrase", parent: "labels", want: true},
		{name: "public key in a security object", key: "publicKey", parent: "security", want: false},
		{name: "key id in a security object", key: "keyId", parent: "security", want: false},
		{name: "user in a security object", key: "username", parent: "auth", want: false},
		{name: "plain field in a security object", key: "mode", parent: "security", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := secret.IsKeyIn(tc.key, tc.parent); got != tc.want {
				t.Errorf("IsKeyIn(%q, %q) = %v, want %v", tc.key, tc.parent, got, tc.want)
			}
		})
	}

	for _, parent := range []string{"vpn", "ipsec", "wpa", "credentials", "siteAuth"} {
		if !secret.IsKeyIn("key", parent) {
			t.Errorf("IsKeyIn(\"key\", %q) = false, want true", parent)
		}
	}
}

func TestWords(t *testing.T) {
	t.Parallel()

	cases := []struct {
		identifier string
		want       []string
	}{
		{identifier: "", want: []string{}},
		{identifier: "key", want: []string{"key"}},
		{identifier: "api_key", want: []string{"api", "key"}},
		{identifier: "apiKey", want: []string{"api", "key"}},
		{identifier: "APIKey", want: []string{"api", "key"}},
		{identifier: "API_KEY", want: []string{"api", "key"}},
		{identifier: "X-API-KEY", want: []string{"x", "api", "key"}},
		{identifier: "Set-Cookie", want: []string{"set", "cookie"}},
		{identifier: "x_ssh_auth_password_enabled", want: []string{"x", "ssh", "auth", "password", "enabled"}},
		{identifier: "wpa2Key", want: []string{"wpa2", "key"}},
		{identifier: "keyExpiresAt", want: []string{"key", "expires", "at"}},
		{identifier: "spec.security.key", want: []string{"spec", "security", "key"}},
		{identifier: "  spaced  out ", want: []string{"spaced", "out"}},
		{identifier: "HTTPSProxyURL", want: []string{"https", "proxy", "url"}},
		{identifier: "schlüsselWort", want: []string{"schlüssel", "wort"}},
		{identifier: "__", want: []string{}},
	}

	for _, tc := range cases {
		t.Run(tc.identifier, func(t *testing.T) {
			t.Parallel()

			if got := secret.Words(tc.identifier); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Words(%q) = %v, want %v", tc.identifier, got, tc.want)
			}
		})
	}
}
