package chain_test

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/credential/chain"
	"github.com/spechtlabs/unifi-cli/pkg/credential/env"
	"github.com/spechtlabs/unifi-cli/pkg/credential/mocks"
)

// behavior tells a test backend how to answer every call.
type behavior string

const (
	healthy     behavior = "healthy"
	readOnly    behavior = "read-only"
	unavailable behavior = "unavailable"
	broken      behavior = "broken"
)

// backend builds a mock store with the given behavior, seeded with a secret
// for "home" when seeded is set.
func backend(name string, kind behavior, seeded bool) *mocks.Store {
	store := mocks.NewStore(name)
	if seeded {
		store.Seed("home", credential.Secret{APIKey: "key-from-" + name})
	}

	var failure humane.Error

	switch kind {
	case healthy:
		return store
	case readOnly:
		failure = humane.Wrap(credential.ReadOnlyError{Store: name}, "Read-only.", "Use another store.")
		store.SetFunc = func(context.Context, string, credential.Secret) humane.Error { return failure }
		store.DeleteFunc = func(context.Context, string) humane.Error { return failure }

		return store
	case unavailable:
		failure = humane.Wrap(credential.UnavailableError{Store: name}, "Keychain locked.", "Unlock it.")
	case broken:
		failure = humane.New("Disk on fire.", "Call the fire brigade.")
	}

	store.GetFunc = func(context.Context, string) (credential.Secret, humane.Error) {
		return credential.Secret{}, failure
	}
	store.SetFunc = func(context.Context, string, credential.Secret) humane.Error { return failure }
	store.DeleteFunc = func(context.Context, string) humane.Error { return failure }

	return store
}

func TestLocate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		stores       []credential.Store
		wantKey      string
		wantBackend  string
		wantNotFound bool
		wantFailure  bool
		wantAdvice   string
	}{
		{
			name:        "first store wins",
			stores:      []credential.Store{backend("env", readOnly, true), backend("keyring", healthy, true)},
			wantKey:     "key-from-env",
			wantBackend: "env",
		},
		{
			name:        "falls through not found",
			stores:      []credential.Store{backend("env", readOnly, false), backend("keyring", healthy, true)},
			wantKey:     "key-from-keyring",
			wantBackend: "keyring",
		},
		{
			name:        "falls through unavailable keychain",
			stores:      []credential.Store{backend("keyring", unavailable, false), backend("file", healthy, true)},
			wantKey:     "key-from-file",
			wantBackend: "file",
		},
		{
			name:         "nowhere",
			stores:       []credential.Store{backend("env", readOnly, false), backend("file", healthy, false)},
			wantNotFound: true,
			wantAdvice:   "`unifi login`",
		},
		{
			name:         "nowhere with unavailable keychain",
			stores:       []credential.Store{backend("keyring", unavailable, false), backend("file", healthy, false)},
			wantNotFound: true,
			wantAdvice:   "`UNIFI_CREDENTIAL_STORE=file unifi login`",
		},
		{
			name:        "real failure is not masked",
			stores:      []credential.Store{backend("file", broken, false), backend("keyring", healthy, true)},
			wantFailure: true,
			wantAdvice:  "UNIFI_API_KEY",
		},
		{
			name:         "empty chain",
			stores:       nil,
			wantNotFound: true,
			wantAdvice:   "UNIFI_API_KEY",
		},
		{
			name:        "nil stores are skipped",
			stores:      []credential.Store{nil, backend("file", healthy, true)},
			wantKey:     "key-from-file",
			wantBackend: "file",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			store := chain.New(tc.stores)

			secret, name, locateErr := store.Locate(context.Background(), "home")
			if tc.wantNotFound || tc.wantFailure {
				if locateErr == nil {
					t.Fatal("Locate succeeded")
				}

				if credential.IsNotFound(locateErr) != tc.wantNotFound {
					t.Errorf("IsNotFound = %v, want %v (%v)", !tc.wantNotFound, tc.wantNotFound, locateErr)
				}

				if !strings.Contains(strings.Join(locateErr.Advice(), " "), tc.wantAdvice) {
					t.Errorf("advice %q does not contain %q", locateErr.Advice(), tc.wantAdvice)
				}

				return
			}

			if locateErr != nil {
				t.Fatalf("Locate: %v", locateErr)
			}

			if secret.APIKey != tc.wantKey || name != tc.wantBackend {
				t.Errorf("Locate = %q from %q, want %q from %q", secret.APIKey, name, tc.wantKey, tc.wantBackend)
			}

			viaGet, getErr := store.Get(context.Background(), "home")
			if getErr != nil || viaGet != secret {
				t.Errorf("Get = %+v, %v; want the same as Locate", viaGet, getErr)
			}
		})
	}
}

func TestPut(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name            string
		kinds           []behavior
		wantBackend     string
		wantReadOnly    bool
		wantUnavailable bool
		wantFailure     bool
	}{
		{name: "first writable", kinds: []behavior{readOnly, healthy, healthy}, wantBackend: "store-1"},
		{name: "keychain unavailable falls back", kinds: []behavior{readOnly, unavailable, healthy}, wantBackend: "store-2"},
		{name: "only read-only stores", kinds: []behavior{readOnly}, wantFailure: true, wantReadOnly: true},
		{name: "nothing reachable", kinds: []behavior{readOnly, unavailable}, wantFailure: true, wantUnavailable: true},
		{name: "real failure stops", kinds: []behavior{broken, healthy}, wantFailure: true},
		{name: "empty chain", kinds: nil, wantFailure: true, wantReadOnly: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			backends := []*mocks.Store{}
			stores := []credential.Store{}

			for index, kind := range tc.kinds {
				created := backend("store-"+string(rune('0'+index)), kind, false)
				backends = append(backends, created)
				stores = append(stores, created)
			}

			store := chain.New(stores)
			secret := credential.Secret{APIKey: "new-key"}

			name, putErr := store.Put(context.Background(), "home", secret)
			if tc.wantFailure {
				assertPutFailure(t, putErr, tc.wantReadOnly, tc.wantUnavailable)

				return
			}

			if putErr != nil {
				t.Fatalf("Put: %v", putErr)
			}

			if name != tc.wantBackend {
				t.Errorf("Put stored in %q, want %q", name, tc.wantBackend)
			}

			for _, created := range backends {
				_, getErr := created.Get(context.Background(), "home")
				holds := getErr == nil && created.GetFunc == nil

				if holds != (created.Name() == tc.wantBackend) {
					t.Errorf("store %q holds secret = %v", created.Name(), holds)
				}
			}

			if setErr := store.Set(context.Background(), "other", secret); setErr != nil {
				t.Errorf("Set: %v", setErr)
			}
		})
	}
}

// assertPutFailure checks the typed cause and the advice of a failed Put.
func assertPutFailure(t *testing.T, putErr humane.Error, wantReadOnly bool, wantUnavailable bool) {
	t.Helper()

	if putErr == nil {
		t.Fatal("Put succeeded")
	}

	if credential.IsReadOnly(putErr) != wantReadOnly {
		t.Errorf("IsReadOnly = %v, want %v", !wantReadOnly, wantReadOnly)
	}

	if credential.IsUnavailable(putErr) != wantUnavailable {
		t.Errorf("IsUnavailable = %v, want %v", !wantUnavailable, wantUnavailable)
	}

	if !strings.Contains(strings.Join(putErr.Advice(), " "), "UNIFI_API_KEY") {
		t.Errorf("advice %q does not offer UNIFI_API_KEY", putErr.Advice())
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()

	type member struct {
		kind   behavior
		seeded bool
	}

	cases := []struct {
		name         string
		members      []member
		wantNotFound bool
		wantFailure  bool
	}{
		{name: "removes from the holder", members: []member{{readOnly, true}, {healthy, false}, {healthy, true}}},
		{name: "removes every copy", members: []member{{healthy, true}, {healthy, true}}},
		{name: "skips unavailable keychain", members: []member{{unavailable, false}, {healthy, true}}},
		{name: "nothing stored", members: []member{{readOnly, true}, {healthy, false}}, wantFailure: true, wantNotFound: true},
		{name: "real failure stops", members: []member{{broken, false}, {healthy, true}}, wantFailure: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			backends := []*mocks.Store{}
			stores := []credential.Store{}

			for index, entry := range tc.members {
				created := backend("store-"+string(rune('0'+index)), entry.kind, entry.seeded)
				backends = append(backends, created)
				stores = append(stores, created)
			}

			deleteErr := chain.New(stores).Delete(context.Background(), "home")
			if tc.wantFailure {
				if deleteErr == nil {
					t.Fatal("Delete succeeded")
				}

				if credential.IsNotFound(deleteErr) != tc.wantNotFound {
					t.Errorf("IsNotFound = %v, want %v", !tc.wantNotFound, tc.wantNotFound)
				}

				return
			}

			if deleteErr != nil {
				t.Fatalf("Delete: %v", deleteErr)
			}

			for index, created := range backends {
				if tc.members[index].kind != healthy {
					continue
				}

				if _, getErr := created.Get(context.Background(), "home"); !credential.IsNotFound(getErr) {
					t.Errorf("store %q still holds the secret", created.Name())
				}
			}
		})
	}
}

func TestBackendsAndName(t *testing.T) {
	t.Parallel()

	store := chain.New([]credential.Store{backend("env", readOnly, false), nil, backend("file", healthy, false)}, nil)

	if store.Name() != chain.Name {
		t.Errorf("Name() = %q", store.Name())
	}

	if got := store.Backends(); !slices.Equal(got, []string{"env", "file"}) {
		t.Errorf("Backends() = %v", got)
	}
}

func TestLoggerNeverSeesSecrets(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	logger := slog.New(slog.NewJSONHandler(&buffer, &slog.HandlerOptions{Level: slog.LevelDebug}))
	store := chain.New(
		[]credential.Store{backend("keyring", unavailable, false), backend("file", healthy, false)},
		chain.WithLogger(logger),
	)
	ctx := context.Background()

	if _, putErr := store.Put(ctx, "home", credential.Secret{APIKey: "super-secret-key", Cookie: "super-secret-cookie"}); putErr != nil {
		t.Fatalf("Put: %v", putErr)
	}

	if _, getErr := store.Get(ctx, "home"); getErr != nil {
		t.Fatalf("Get: %v", getErr)
	}

	if deleteErr := store.Delete(ctx, "home"); deleteErr != nil {
		t.Fatalf("Delete: %v", deleteErr)
	}

	logged := buffer.String()
	if strings.Contains(logged, "super-secret") {
		t.Errorf("secret leaked into the log: %s", logged)
	}

	for _, want := range []string{"credentials stored", "credential store unavailable", `"store":"file"`} {
		if !strings.Contains(logged, want) {
			t.Errorf("log lacks %q: %s", want, logged)
		}
	}
}

// The instants the stamp tests use.
var (
	earlier = time.Date(2026, time.March, 14, 10, 0, 0, 0, time.UTC)
	later   = time.Date(2026, time.March, 14, 11, 0, 0, 0, time.UTC)
)

// environment returns the real read-only store, holding key when it is not
// empty.
func environment(key string) credential.Store {
	return env.New(env.WithLookup(func(string) (string, bool) { return key, key != "" }))
}

// stamped returns a healthy store that holds key for "home", stored at the
// given instant; an empty key leaves the store empty.
func stamped(name string, key string, storedAt time.Time) *mocks.Store {
	store := mocks.NewStore(name)
	if key != "" {
		store.Seed("home", credential.Secret{APIKey: key, UpdatedAt: storedAt})
	}

	return store
}

func TestLocatePrefersTheSecretStoredLast(t *testing.T) {
	t.Parallel()

	brokenFile := backend("file", broken, false)

	cases := []struct {
		name        string
		stores      []credential.Store
		wantKey     string
		wantBackend string
	}{
		{name: "stale keychain copy loses to the newer file", stores: []credential.Store{stamped("keyring", "old", earlier), stamped("file", "new", later)}, wantKey: "new", wantBackend: "file"},
		{name: "newer keychain copy wins", stores: []credential.Store{stamped("keyring", "new", later), stamped("file", "old", earlier)}, wantKey: "new", wantBackend: "keyring"},
		{name: "same stamp goes to the higher priority", stores: []credential.Store{stamped("keyring", "first", later), stamped("file", "second", later)}, wantKey: "first", wantBackend: "keyring"},
		{name: "no stamps go to the higher priority", stores: []credential.Store{stamped("keyring", "first", time.Time{}), stamped("file", "second", time.Time{})}, wantKey: "first", wantBackend: "keyring"},
		{name: "a stamp beats a secret from before stamps", stores: []credential.Store{stamped("keyring", "legacy", time.Time{}), stamped("file", "new", earlier)}, wantKey: "new", wantBackend: "file"},
		{name: "the environment wins over any stamp", stores: []credential.Store{environment("from-env"), stamped("keyring", "old", earlier), stamped("file", "new", later)}, wantKey: "from-env", wantBackend: "env"},
		{name: "an empty environment passes on", stores: []credential.Store{environment(""), stamped("keyring", "old", earlier), stamped("file", "new", later)}, wantKey: "new", wantBackend: "file"},
		{name: "a broken lower store does not mask an answer", stores: []credential.Store{stamped("keyring", "kept", earlier), brokenFile}, wantKey: "kept", wantBackend: "keyring"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// Asking twice shows that the answer does not depend on luck.
			for range 2 {
				secret, name, locateErr := chain.New(tc.stores).Locate(context.Background(), "home")
				if locateErr != nil || secret.APIKey != tc.wantKey || name != tc.wantBackend {
					t.Fatalf("Locate = %q from %q, %v; want %q from %q", secret.APIKey, name, locateErr, tc.wantKey, tc.wantBackend)
				}
			}
		})
	}
}

func TestPutRemovesStaleCopies(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		keyring     *mocks.Store
		file        *mocks.Store
		wantBackend string
		wantKeyring string
		wantFile    string
		wantWarning bool
	}{
		{name: "the file copy goes when the keychain takes the secret", keyring: stamped("keyring", "", earlier), file: stamped("file", "old", earlier), wantBackend: "keyring", wantKeyring: "new"},
		{name: "nothing to clean", keyring: stamped("keyring", "old", earlier), file: stamped("file", "", earlier), wantBackend: "keyring", wantKeyring: "new"},
		{name: "a locked keychain keeps its copy and is logged", keyring: locked("old"), file: stamped("file", "", earlier), wantBackend: "file", wantKeyring: "old", wantFile: "new", wantWarning: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			logs := &bytes.Buffer{}
			store := chain.New([]credential.Store{environment(""), tc.keyring, tc.file},
				chain.WithLogger(slog.New(slog.NewTextHandler(logs, nil))), chain.WithClock(func() time.Time { return later }))

			name, putErr := store.Put(context.Background(), "home", credential.Secret{APIKey: "new", UpdatedAt: earlier.Add(-time.Hour)})
			if putErr != nil || name != tc.wantBackend {
				t.Fatalf("Put = %q, %v; want %q", name, putErr, tc.wantBackend)
			}

			if got := held(tc.keyring); got.APIKey != tc.wantKeyring {
				t.Errorf("keyring holds %q, want %q", got.APIKey, tc.wantKeyring)
			}

			if got := held(tc.file); got.APIKey != tc.wantFile {
				t.Errorf("file holds %q, want %q", got.APIKey, tc.wantFile)
			}

			if strings.Contains(logs.String(), "could not be removed") != tc.wantWarning {
				t.Errorf("warning logged = %v, want %v:\n%s", !tc.wantWarning, tc.wantWarning, logs.String())
			}

			for _, secret := range []string{"=new", "=old", "new-key", "old-key"} {
				if strings.Contains(logs.String(), secret) {
					t.Errorf("log leaks a secret:\n%s", logs.String())
				}
			}
		})
	}
}

// locked returns a keychain that holds key for "home" but refuses every
// call until unlock is called on it.
func locked(key string) *mocks.Store {
	store := stamped("keyring", key, earlier)
	failure := humane.Wrap(credential.UnavailableError{Store: "keyring"}, "Keychain locked.", "Unlock it.")

	store.GetFunc = func(context.Context, string) (credential.Secret, humane.Error) { return credential.Secret{}, failure }
	store.SetFunc = func(context.Context, string, credential.Secret) humane.Error { return failure }
	store.DeleteFunc = func(context.Context, string) humane.Error { return failure }

	return store
}

// unlock makes a locked keychain answer from its contents again.
func unlock(store *mocks.Store) {
	store.GetFunc, store.SetFunc, store.DeleteFunc = nil, nil, nil
}

// held returns what a store holds for "home", whatever its overrides say.
func held(store *mocks.Store) credential.Secret {
	getFunc, setFunc, deleteFunc := store.GetFunc, store.SetFunc, store.DeleteFunc

	unlock(store)

	secret, _ := store.Get(context.Background(), "home")

	store.GetFunc, store.SetFunc, store.DeleteFunc = getFunc, setFunc, deleteFunc

	return secret
}

// TestSecretSavedWhileTheKeychainWasLockedWins replays the reviewed bug: a
// key saved to the file while the keychain was locked must not lose to the
// old keychain entry once the keychain is unlocked again.
func TestSecretSavedWhileTheKeychainWasLockedWins(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	keychain := locked("old-key")
	file := mocks.NewStore("file")
	now := later
	store := chain.New([]credential.Store{environment(""), keychain, file}, chain.WithClock(func() time.Time { return now }))

	if name, putErr := store.Put(ctx, "home", credential.Secret{APIKey: "new-key"}); putErr != nil || name != "file" {
		t.Fatalf("Put while locked = %q, %v; want the file", name, putErr)
	}

	unlock(keychain)

	secret, name, locateErr := store.Locate(ctx, "home")
	if locateErr != nil || secret.APIKey != "new-key" || name != "file" || !secret.UpdatedAt.Equal(later) {
		t.Fatalf("Locate after unlock = %+v from %q, %v; want the new key from the file", secret.APIKey, name, locateErr)
	}

	// The next sign-in reaches the keychain again and leaves one copy only.
	now = later.Add(time.Hour)

	if name, putErr := store.Put(ctx, "home", credential.Secret{APIKey: "newest-key"}); putErr != nil || name != "keyring" {
		t.Fatalf("Put after unlock = %q, %v; want the keychain", name, putErr)
	}

	if _, getErr := file.Get(ctx, "home"); !credential.IsNotFound(getErr) {
		t.Errorf("the file still holds a copy: %v", getErr)
	}

	if secret, _ := store.Get(ctx, "home"); secret.APIKey != "newest-key" {
		t.Errorf("Get = %q, want the newest key", secret.APIKey)
	}
}
