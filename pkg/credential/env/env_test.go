package env_test

import (
	"context"
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/credential/env"
)

func lookupFrom(values map[string]string) env.LookupFunc {
	return func(key string) (string, bool) {
		value, found := values[key]

		return value, found
	}
}

func TestGet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		environment  map[string]string
		account      string
		wantKey      string
		wantNotFound bool
	}{
		{name: "set", environment: map[string]string{env.Variable: "secret"}, account: "home", wantKey: "secret"},
		{name: "wins for any account", environment: map[string]string{env.Variable: "secret"}, account: "other", wantKey: "secret"},
		{name: "trimmed", environment: map[string]string{env.Variable: "  secret\n"}, account: "home", wantKey: "secret"},
		{name: "unset", environment: map[string]string{}, account: "home", wantNotFound: true},
		{name: "blank", environment: map[string]string{env.Variable: "  "}, account: "home", wantNotFound: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			store := env.New(env.WithLookup(lookupFrom(tc.environment)))

			secret, getErr := store.Get(context.Background(), tc.account)
			if tc.wantNotFound {
				if !credential.IsNotFound(getErr) {
					t.Fatalf("Get error = %v, want NotFoundError", getErr)
				}

				if !strings.Contains(strings.Join(getErr.Advice(), " "), env.Variable) {
					t.Errorf("advice %q does not mention %s", getErr.Advice(), env.Variable)
				}

				return
			}

			if getErr != nil {
				t.Fatalf("Get: %v", getErr)
			}

			if secret.APIKey != tc.wantKey || secret.Cookie != "" {
				t.Errorf("Get = %+v, want API key %q", secret, tc.wantKey)
			}
		})
	}
}

func TestWritesAreRefused(t *testing.T) {
	t.Parallel()

	store := env.New(env.WithLookup(lookupFrom(nil)), nil)

	cases := []struct {
		name string
		call func() error
	}{
		{name: "set", call: func() error { return store.Set(context.Background(), "home", credential.Secret{APIKey: "k"}) }},
		{name: "delete", call: func() error { return store.Delete(context.Background(), "home") }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if callErr := tc.call(); !credential.IsReadOnly(callErr) {
				t.Fatalf("error = %v, want ReadOnlyError", callErr)
			}
		})
	}

	if store.Name() != env.Name {
		t.Errorf("Name() = %q, want %q", store.Name(), env.Name)
	}
}

func TestDefaultLookupUsesProcessEnvironment(t *testing.T) {
	t.Setenv(env.Variable, "from-process")

	secret, getErr := env.New().Get(context.Background(), "home")
	if getErr != nil || secret.APIKey != "from-process" {
		t.Fatalf("Get = %+v, %v", secret, getErr)
	}
}
