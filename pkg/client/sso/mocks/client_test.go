package mocks_test

import (
	"context"
	"reflect"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/client/sso"
	"github.com/spechtlabs/unifi-cli/pkg/client/sso/mocks"
)

func TestClient(t *testing.T) {
	t.Parallel()

	credentials := sso.Credentials{Username: "user@example.com", Password: "pw", OneTimeCode: "1"}

	cases := []struct {
		name        string
		client      *mocks.Client
		wantSession sso.Session
		wantKey     string
		wantErr     bool
	}{
		{
			name: "defaults", client: mocks.NewClient(), wantKey: mocks.DefaultAPIKey,
			wantSession: sso.Session{AccountID: mocks.DefaultAccountID, Email: "user@example.com", Name: mocks.DefaultName, Cookie: mocks.DefaultCookie},
		},
		{
			name: "overrides",
			client: &mocks.Client{
				LoginFunc: func(context.Context, sso.Credentials) (sso.Session, humane.Error) {
					return sso.Session{AccountID: "custom"}, nil
				},
				CreateAPIKeyFunc: func(_ context.Context, _ sso.Session, request sso.APIKeyRequest) (sso.APIKey, humane.Error) {
					return sso.APIKey{Name: request.Name, Key: "custom-key"}, nil
				},
			},
			wantSession: sso.Session{AccountID: "custom"}, wantKey: "custom-key",
		},
		{
			name: "failures",
			client: &mocks.Client{
				LoginFunc: func(context.Context, sso.Credentials) (sso.Session, humane.Error) {
					return sso.Session{}, humane.Wrap(sso.MFARequiredError{}, "Code needed.", "Enter it.")
				},
				CreateAPIKeyFunc: func(context.Context, sso.Session, sso.APIKeyRequest) (sso.APIKey, humane.Error) {
					return sso.APIKey{}, humane.New("Boom.", "Try again.")
				},
				DeleteAPIKeyFunc: func(context.Context, sso.Session, string) humane.Error {
					return humane.New("Boom.", "Try again.")
				},
				ListAPIKeysFunc: func(context.Context, sso.Session) ([]sso.APIKeyInfo, humane.Error) {
					return nil, humane.New("Boom.", "Try again.")
				},
			},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			session, loginErr := tc.client.Login(context.Background(), credentials)
			request := sso.APIKeyRequest{Name: "cli", Expiration: sso.KeyExpiresInThreeMonths, Applications: []string{"network"}}
			key, keyErr := tc.client.CreateAPIKey(context.Background(), session, request)
			deleteErr := tc.client.DeleteAPIKey(context.Background(), session, "key-1")

			if _, listErr := tc.client.ListAPIKeys(context.Background(), session); (listErr != nil) != tc.wantErr {
				t.Fatalf("ListAPIKeys() error = %v, want failure %v", listErr, tc.wantErr)
			}

			if (loginErr != nil) != tc.wantErr || (keyErr != nil) != tc.wantErr || (deleteErr != nil) != tc.wantErr {
				t.Fatalf("errors = %v, %v, %v; want failure %v", loginErr, keyErr, deleteErr, tc.wantErr)
			}

			if session != tc.wantSession || key.Key != tc.wantKey {
				t.Errorf("session = %+v, key = %+v", session, key)
			}

			calls := tc.client.Calls()
			want := []mocks.Call{
				{Method: mocks.MethodLogin, Credentials: credentials},
				{Method: mocks.MethodCreateAPIKey, Session: session, Request: request},
				{Method: mocks.MethodDeleteAPIKey, Session: session, KeyID: "key-1"},
				{Method: mocks.MethodListAPIKeys, Session: session},
			}
			if !reflect.DeepEqual(calls, want) {
				t.Errorf("Calls() = %+v, want %+v", calls, want)
			}
		})
	}
}
