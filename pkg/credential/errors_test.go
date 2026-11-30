package credential_test

import (
	"errors"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/credential"
)

func TestTypedErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name            string
		err             error
		wantNotFound    bool
		wantReadOnly    bool
		wantUnavailable bool
		wantMessage     string
	}{
		{
			name:         "not found wrapped",
			err:          humane.Wrap(credential.NotFoundError{Account: "home"}, "Lookup failed.", "Run `unifi login`."),
			wantNotFound: true,
			wantMessage:  "Lookup failed.",
		},
		{
			name:         "read only bare",
			err:          credential.ReadOnlyError{Store: "env"},
			wantReadOnly: true,
			wantMessage:  `The "env" credential store is read-only.`,
		},
		{
			name:            "unavailable bare",
			err:             credential.UnavailableError{Store: "keyring"},
			wantUnavailable: true,
			wantMessage:     `The "keyring" credential store is not available.`,
		},
		{
			name:         "not found bare",
			err:          credential.NotFoundError{Account: "home"},
			wantNotFound: true,
			wantMessage:  `No credentials are stored for account "home".`,
		},
		{
			name:        "unrelated",
			err:         errors.New("boom"),
			wantMessage: "boom",
		},
		{name: "nil"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := credential.IsNotFound(tc.err); got != tc.wantNotFound {
				t.Errorf("IsNotFound = %v, want %v", got, tc.wantNotFound)
			}

			if got := credential.IsReadOnly(tc.err); got != tc.wantReadOnly {
				t.Errorf("IsReadOnly = %v, want %v", got, tc.wantReadOnly)
			}

			if got := credential.IsUnavailable(tc.err); got != tc.wantUnavailable {
				t.Errorf("IsUnavailable = %v, want %v", got, tc.wantUnavailable)
			}

			if tc.err != nil && tc.err.Error() != tc.wantMessage {
				t.Errorf("Error() = %q, want %q", tc.err.Error(), tc.wantMessage)
			}
		})
	}
}

func TestSecretEmpty(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		secret credential.Secret
		want   bool
	}{
		{name: "zero", secret: credential.Secret{}, want: true},
		{name: "api key", secret: credential.Secret{APIKey: "k"}, want: false},
		{name: "cookie", secret: credential.Secret{Cookie: "c"}, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.secret.Empty(); got != tc.want {
				t.Errorf("Empty() = %v, want %v", got, tc.want)
			}
		})
	}
}
