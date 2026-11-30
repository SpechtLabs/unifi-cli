package logging_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/logging"
)

func TestIsSecretKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		key  string
		want bool
	}{
		{key: "key", want: true},
		{key: "KEY", want: true},
		{key: "api_key", want: true},
		{key: "API_KEY", want: true},
		{key: "apiKey", want: true},
		{key: "APIKey", want: true},
		{key: "apikey", want: true},
		{key: "X-API-KEY", want: true},
		{key: "password", want: true},
		{key: "Password", want: true},
		{key: "user.password", want: true},
		{key: "newPassword", want: true},
		{key: "token", want: true},
		{key: "access_token", want: true},
		{key: "sessionToken", want: true},
		{key: "cookie", want: true},
		{key: "Set-Cookie", want: true},
		{key: "authorization", want: true},
		{key: "Authorization", want: true},
		{key: "client_secret", want: true},
		{key: "otp", want: true},
		{key: "keyboard", want: false},
		{key: "monkey", want: false},
		{key: "tokenizer", want: false},
		{key: "account", want: false},
		{key: "status", want: false},
		{key: "url", want: false},
		{key: "", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			t.Parallel()

			if got := logging.IsSecretKey(tc.key); got != tc.want {
				t.Errorf("IsSecretKey(%q) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

// secretValuer hides a secret behind slog.LogValuer.
type secretValuer struct{}

// LogValue implements slog.LogValuer.
func (secretValuer) LogValue() slog.Value {
	return slog.GroupValue(slog.String("token", "s3cr3t"), slog.String("user", "demo"))
}

func TestRedactingHandler(t *testing.T) {
	t.Parallel()

	const secret = "s3cr3t"

	cases := []struct {
		name string
		log  func(logger *slog.Logger)
		want map[string]any
	}{
		{
			name: "plain attributes",
			log: func(logger *slog.Logger) {
				logger.Info("m", "api_key", secret, "host", "unifi.local")
			},
			want: map[string]any{"api_key": logging.Redacted, "host": "unifi.local"},
		},
		{
			name: "non-string secret value",
			log: func(logger *slog.Logger) {
				logger.Info("m", "token", []byte(secret), "password", 12345)
			},
			want: map[string]any{"token": logging.Redacted, "password": logging.Redacted},
		},
		{
			name: "nested group",
			log: func(logger *slog.Logger) {
				logger.Info("m", slog.Group("request",
					slog.String("method", "GET"),
					slog.Group("headers", slog.String("Authorization", secret), slog.String("Accept", "application/json")),
				))
			},
			want: map[string]any{"request": map[string]any{
				"method":  "GET",
				"headers": map[string]any{"Authorization": logging.Redacted, "Accept": "application/json"},
			}},
		},
		{
			name: "group with a secret key is redacted whole",
			log: func(logger *slog.Logger) {
				logger.Info("m", slog.Group("cookie", slog.String("name", "UBIC_AUTH"), slog.String("value", secret)))
			},
			want: map[string]any{"cookie": logging.Redacted},
		},
		{
			name: "attributes bound with With",
			log: func(logger *slog.Logger) {
				logger.With("password", secret, "account", "home").Info("m")
			},
			want: map[string]any{"password": logging.Redacted, "account": "home"},
		},
		{
			name: "attributes inside WithGroup",
			log: func(logger *slog.Logger) {
				logger.WithGroup("sso").With("cookie", secret).Info("m", "token", secret, "step", "login")
			},
			want: map[string]any{"sso": map[string]any{
				"cookie": logging.Redacted, "token": logging.Redacted, "step": "login",
			}},
		},
		{
			name: "log valuer",
			log: func(logger *slog.Logger) {
				logger.Info("m", "session", secretValuer{})
			},
			want: map[string]any{"session": map[string]any{"token": logging.Redacted, "user": "demo"}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			handler := logging.NewRedactingHandler(slog.NewJSONHandler(&buffer, nil))
			tc.log(slog.New(handler))

			if strings.Contains(buffer.String(), secret) {
				t.Fatalf("secret leaked: %s", buffer.String())
			}

			got := map[string]any{}
			if decodeErr := json.Unmarshal(buffer.Bytes(), &got); decodeErr != nil {
				t.Fatalf("output is not JSON: %q: %v", buffer.String(), decodeErr)
			}

			for key, want := range tc.want {
				if !equalJSON(got[key], want) {
					t.Errorf("attribute %q = %v, want %v", key, got[key], want)
				}
			}

			if got["msg"] != "m" || got["level"] != "INFO" {
				t.Errorf("record lost its message or level: %v", got)
			}
		})
	}
}

// equalJSON compares two decoded JSON values by their encoding.
func equalJSON(left any, right any) bool {
	leftBytes, leftErr := json.Marshal(left)
	rightBytes, rightErr := json.Marshal(right)

	return leftErr == nil && rightErr == nil && bytes.Equal(leftBytes, rightBytes)
}

func TestRedactingHandlerRespectsLevelAndNilNext(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	handler := logging.NewRedactingHandler(slog.NewJSONHandler(&buffer, &slog.HandlerOptions{Level: slog.LevelWarn}))
	logger := slog.New(handler)

	logger.Info("dropped")
	logger.Warn("kept")

	if strings.Contains(buffer.String(), "dropped") || !strings.Contains(buffer.String(), "kept") {
		t.Errorf("level not respected: %s", buffer.String())
	}

	// A nil next handler must not panic.
	slog.New(logging.NewRedactingHandler(nil)).Error("into the void", "key", "value")
}

// TestIsSecretKeySharesTheClassifier pins that the log redacts what the
// shared classifier of pkg/secret calls secret, which the log's own word
// list used to miss, and nothing the classifier excludes.
func TestIsSecretKeySharesTheClassifier(t *testing.T) {
	t.Parallel()

	cases := []struct {
		key  string
		want bool
	}{
		{key: "community", want: true},
		{key: "snmp_community", want: true},
		{key: "passcode", want: true},
		{key: "guestPin", want: true},
		{key: "x_passphrase", want: true},
		{key: "wpa_psk", want: true},
		{key: "key", want: true},
		{key: "publicKey", want: false},
		{key: "keyId", want: false},
		{key: "x_ssh_auth_password_enabled", want: false},
		{key: "username", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			t.Parallel()

			if got := logging.IsSecretKey(tc.key); got != tc.want {
				t.Errorf("IsSecretKey(%q) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}
