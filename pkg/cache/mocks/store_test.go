package mocks_test

import (
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/cache"
	"github.com/spechtlabs/unifi-cli/pkg/cache/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/cache/nocache"
)

func TestStore(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	store := mocks.NewStore()
	store.Clock = func() time.Time { return now }

	var got []string
	if store.Get(ctx, "sites", "a", &got) {
		t.Fatalf("an empty mock had a hit")
	}

	if setErr := store.Set(ctx, "sites", "a", []string{"x"}, time.Minute); setErr != nil {
		t.Fatalf("Set: %v", setErr)
	}

	if !store.Get(ctx, "sites", "a", &got) || got[0] != "x" {
		t.Errorf("Get = %q", got)
	}

	if setErr := store.Set(ctx, "sites", "b", map[string]string{"password": "p"}, time.Minute); !cache.IsSecret(setErr) {
		t.Errorf("the mock stored a secret: %v", setErr)
	}

	now = now.Add(time.Minute)

	if store.Get(ctx, "sites", "a", &got) {
		t.Errorf("the entry outlived its time to live")
	}

	_ = store.Set(ctx, "sites", "a", "x", time.Minute)
	_ = store.Set(ctx, "completion", "a", "x", time.Minute)
	_ = store.Clear(ctx, "sites")

	if store.Len() != 1 {
		t.Errorf("Len after clearing one namespace = %d, want 1", store.Len())
	}

	_ = store.Delete(ctx, "completion", "a")
	_ = store.Clear(ctx)

	if store.Len() != 0 {
		t.Errorf("Len after clearing everything = %d", store.Len())
	}

	calls := store.Calls()
	if len(calls) != 10 || calls[0] != (mocks.Call{Method: mocks.MethodGet, Namespace: "sites", Key: "a"}) || !calls[2].Hit {
		t.Errorf("calls = %+v", calls)
	}
}

func TestNoCache(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := nocache.New()

	if setErr := store.Set(ctx, "sites", "a", "x", time.Hour); setErr != nil {
		t.Fatalf("Set: %v", setErr)
	}

	var got string
	if store.Get(ctx, "sites", "a", &got) || store.Location() != "" {
		t.Errorf("the no-op store remembered something")
	}

	if store.Delete(ctx, "sites", "a") != nil || store.Clear(ctx) != nil {
		t.Errorf("the no-op store failed")
	}
}
