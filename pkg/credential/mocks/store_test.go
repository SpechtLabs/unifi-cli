package mocks_test

import (
	"context"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/credential/mocks"
)

func TestStoreDefaults(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := &mocks.Store{}

	if store.Name() != mocks.DefaultName {
		t.Errorf("Name() = %q, want %q", store.Name(), mocks.DefaultName)
	}

	if _, getErr := store.Get(ctx, "home"); !credential.IsNotFound(getErr) {
		t.Fatalf("Get on empty store: got %v, want NotFoundError", getErr)
	}

	if deleteErr := store.Delete(ctx, "home"); !credential.IsNotFound(deleteErr) {
		t.Fatalf("Delete on empty store: got %v, want NotFoundError", deleteErr)
	}

	want := credential.Secret{APIKey: "k"}
	if setErr := store.Set(ctx, "home", want); setErr != nil {
		t.Fatalf("Set: %v", setErr)
	}

	got, getErr := store.Get(ctx, "home")
	if getErr != nil || got != want {
		t.Fatalf("Get = %+v, %v; want %+v", got, getErr, want)
	}

	if deleteErr := store.Delete(ctx, "home"); deleteErr != nil {
		t.Fatalf("Delete: %v", deleteErr)
	}

	calls := store.Calls()
	wantMethods := []string{"Get", "Delete", "Set", "Get", "Delete"}

	if len(calls) != len(wantMethods) {
		t.Fatalf("recorded %d calls, want %d", len(calls), len(wantMethods))
	}

	for index, method := range wantMethods {
		if calls[index].Method != method || calls[index].Account != "home" {
			t.Errorf("call %d = %+v, want method %q", index, calls[index], method)
		}
	}

	if calls[2].Secret != want {
		t.Errorf("Set call recorded secret %+v, want %+v", calls[2].Secret, want)
	}
}

func TestStoreOverrides(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	failure := humane.New("Injected failure.", "Ignore it.")
	store := mocks.NewStore("fake")
	store.GetFunc = func(context.Context, string) (credential.Secret, humane.Error) {
		return credential.Secret{APIKey: "override"}, nil
	}
	store.SetFunc = func(context.Context, string, credential.Secret) humane.Error { return failure }
	store.DeleteFunc = func(context.Context, string) humane.Error { return failure }

	if store.Name() != "fake" {
		t.Errorf("Name() = %q, want %q", store.Name(), "fake")
	}

	if got, _ := store.Get(ctx, "x"); got.APIKey != "override" {
		t.Errorf("Get = %+v, want override", got)
	}

	if setErr := store.Set(ctx, "x", credential.Secret{}); setErr != failure {
		t.Errorf("Set = %v, want injected failure", setErr)
	}

	if deleteErr := store.Delete(ctx, "x"); deleteErr != failure {
		t.Errorf("Delete = %v, want injected failure", deleteErr)
	}
}

func TestStoreSeed(t *testing.T) {
	t.Parallel()

	store := &mocks.Store{}
	store.Seed("home", credential.Secret{Cookie: "c"})

	got, getErr := store.Get(context.Background(), "home")
	if getErr != nil || got.Cookie != "c" {
		t.Fatalf("Get = %+v, %v", got, getErr)
	}

	if len(store.Calls()) != 1 {
		t.Errorf("Seed must not record a call; got %d calls", len(store.Calls()))
	}
}
