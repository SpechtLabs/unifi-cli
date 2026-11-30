package keyring_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	gokeyring "github.com/zalando/go-keyring"

	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/credential/keyring"
)

// The tests share go-keyring's process-wide mock provider, so none of them
// runs in parallel.

func TestRoundTrip(t *testing.T) {
	gokeyring.MockInit()

	ctx := context.Background()
	store := keyring.New()

	cases := []struct {
		name   string
		secret credential.Secret
	}{
		{name: "api key only", secret: credential.Secret{APIKey: "key-1"}},
		{name: "api key and cookie", secret: credential.Secret{APIKey: "key-2", Cookie: "UBIC_AUTH=abc; Path=/"}},
		{name: "empty", secret: credential.Secret{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if setErr := store.Set(ctx, tc.name, tc.secret); setErr != nil {
				t.Fatalf("Set: %v", setErr)
			}

			got, getErr := store.Get(ctx, tc.name)
			if getErr != nil {
				t.Fatalf("Get: %v", getErr)
			}

			if got != tc.secret {
				t.Errorf("Get = %+v, want %+v", got, tc.secret)
			}

			if deleteErr := store.Delete(ctx, tc.name); deleteErr != nil {
				t.Fatalf("Delete: %v", deleteErr)
			}

			if _, afterErr := store.Get(ctx, tc.name); !credential.IsNotFound(afterErr) {
				t.Errorf("Get after Delete = %v, want NotFoundError", afterErr)
			}
		})
	}
}

func TestStoredAsOneJSONEntryUnderServiceName(t *testing.T) {
	gokeyring.MockInit()

	store := keyring.New()
	if setErr := store.Set(context.Background(), "home", credential.Secret{APIKey: "k", Cookie: "c"}); setErr != nil {
		t.Fatalf("Set: %v", setErr)
	}

	raw, rawErr := gokeyring.Get(keyring.DefaultService, "home")
	if rawErr != nil {
		t.Fatalf("raw keychain read: %v", rawErr)
	}

	if raw != `{"apiKey":"k","cookie":"c"}` {
		t.Errorf("raw entry = %s", raw)
	}
}

func TestWithService(t *testing.T) {
	gokeyring.MockInit()

	ctx := context.Background()
	custom := keyring.New(keyring.WithService("unifi-cli-test"), nil)

	if setErr := custom.Set(ctx, "home", credential.Secret{APIKey: "k"}); setErr != nil {
		t.Fatalf("Set: %v", setErr)
	}

	if _, getErr := keyring.New().Get(ctx, "home"); !credential.IsNotFound(getErr) {
		t.Errorf("default service sees the custom service's entry: %v", getErr)
	}
}

func TestNotFound(t *testing.T) {
	gokeyring.MockInit()

	ctx := context.Background()
	store := keyring.New()

	cases := []struct {
		name string
		call func() error
	}{
		{name: "get", call: func() error { _, getErr := store.Get(ctx, "missing"); return getErr }},
		{name: "delete", call: func() error { return store.Delete(ctx, "missing") }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			callErr := tc.call()
			if !credential.IsNotFound(callErr) {
				t.Fatalf("error = %v, want NotFoundError", callErr)
			}

			var notFound credential.NotFoundError
			if !errors.As(callErr, &notFound) || notFound.Account != "missing" {
				t.Errorf("NotFoundError account = %q, want %q", notFound.Account, "missing")
			}
		})
	}
}

func TestUnavailableKeychain(t *testing.T) {
	gokeyring.MockInitWithError(errors.New("dbus: no session bus; secret=hunter2"))
	t.Cleanup(gokeyring.MockInit)

	ctx := context.Background()
	store := keyring.New()

	cases := []struct {
		name string
		call func() error
	}{
		{name: "get", call: func() error { _, getErr := store.Get(ctx, "home"); return getErr }},
		{name: "set", call: func() error { return store.Set(ctx, "home", credential.Secret{APIKey: "k"}) }},
		{name: "delete", call: func() error { return store.Delete(ctx, "home") }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			callErr := tc.call()
			if !credential.IsUnavailable(callErr) {
				t.Fatalf("error = %v, want UnavailableError", callErr)
			}

			var humaneErr interface{ Advice() []string }
			if !errors.As(callErr, &humaneErr) {
				t.Fatalf("error %T carries no advice", callErr)
			}

			advice := strings.Join(humaneErr.Advice(), " ")
			for _, want := range []string{"UNIFI_API_KEY", "`UNIFI_CREDENTIAL_STORE=file unifi login`"} {
				if !strings.Contains(advice, want) {
					t.Errorf("advice %q does not mention %q", advice, want)
				}
			}

			if strings.Contains(callErr.Error()+advice, "hunter2") {
				t.Errorf("backend message leaked into the error: %v", callErr)
			}
		})
	}
}

func TestMalformedEntry(t *testing.T) {
	gokeyring.MockInit()

	if rawErr := gokeyring.Set(keyring.DefaultService, "home", "not-json-secret"); rawErr != nil {
		t.Fatalf("seeding keychain: %v", rawErr)
	}

	_, getErr := keyring.New().Get(context.Background(), "home")
	if getErr == nil {
		t.Fatal("Get succeeded on a malformed entry")
	}

	if strings.Contains(getErr.Display(), "not-json-secret") {
		t.Errorf("malformed value leaked into the error: %s", getErr.Display())
	}

	if !strings.Contains(strings.Join(getErr.Advice(), " "), "`unifi login`") {
		t.Errorf("advice %q does not tell the user to sign in again", getErr.Advice())
	}
}

func TestCanceledContext(t *testing.T) {
	gokeyring.MockInit()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	store := keyring.New()

	if _, getErr := store.Get(ctx, "home"); !errors.Is(getErr, context.Canceled) {
		t.Errorf("Get = %v, want context.Canceled", getErr)
	}

	if setErr := store.Set(ctx, "home", credential.Secret{}); !errors.Is(setErr, context.Canceled) {
		t.Errorf("Set = %v, want context.Canceled", setErr)
	}

	if deleteErr := store.Delete(ctx, "home"); !errors.Is(deleteErr, context.Canceled) {
		t.Errorf("Delete = %v, want context.Canceled", deleteErr)
	}

	if store.Name() != keyring.Name {
		t.Errorf("Name() = %q", store.Name())
	}
}

// blockingBackend returns a backend whose calls wait until release is
// closed, and a counter of the calls that returned afterwards.
func blockingBackend(release <-chan struct{}, finished chan<- string) keyring.Backend {
	return keyring.Backend{
		Get: func(string, string) (string, error) {
			<-release
			finished <- "get"

			return `{"apiKey":"late-key"}`, nil
		},
		Set: func(string, string, string) error {
			<-release
			finished <- "set"

			return nil
		},
		Delete: func(string, string) error {
			<-release
			finished <- "delete"

			return nil
		},
	}
}

func TestBlockedKeychainIsUnavailableAfterTheTimeout(t *testing.T) {
	t.Parallel()

	const timeout = 20 * time.Millisecond

	cases := []struct {
		name string
		call func(ctx context.Context, store *keyring.Store) (credential.Secret, error)
	}{
		{name: "get", call: func(ctx context.Context, store *keyring.Store) (credential.Secret, error) {
			secret, getErr := store.Get(ctx, "home")
			if getErr == nil {
				return secret, nil
			}

			return secret, getErr
		}},
		{name: "set", call: func(ctx context.Context, store *keyring.Store) (credential.Secret, error) {
			if setErr := store.Set(ctx, "home", credential.Secret{APIKey: "key"}); setErr != nil {
				return credential.Secret{}, setErr
			}

			return credential.Secret{}, nil
		}},
		{name: "delete", call: func(ctx context.Context, store *keyring.Store) (credential.Secret, error) {
			if deleteErr := store.Delete(ctx, "home"); deleteErr != nil {
				return credential.Secret{}, deleteErr
			}

			return credential.Secret{}, nil
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			release := make(chan struct{})
			finished := make(chan string, 1)
			store := keyring.New(keyring.WithBackend(blockingBackend(release, finished)), keyring.WithTimeout(timeout))

			started := time.Now()
			secret, callErr := tc.call(context.Background(), store)
			elapsed := time.Since(started)

			if callErr == nil || !credential.IsUnavailable(callErr) {
				t.Fatalf("error = %v, want a cause of UnavailableError", callErr)
			}

			if elapsed < timeout || elapsed > 100*timeout {
				t.Errorf("the call returned after %s, want about %s", elapsed, timeout)
			}

			humaneErr, isHumane := errors.AsType[humane.Error](callErr)
			if !isHumane {
				t.Fatalf("error %v is not humane", callErr)
			}

			if advice := strings.Join(humaneErr.Advice(), " "); !strings.Contains(advice, "`UNIFI_CREDENTIAL_STORE=file unifi login`") {
				t.Errorf("advice %q does not name the file store", advice)
			}

			// The abandoned call finishes later; what it returns reaches
			// nobody.
			close(release)

			if got := <-finished; got != tc.name {
				t.Errorf("the abandoned call was %q, want %q", got, tc.name)
			}

			if secret != (credential.Secret{}) {
				t.Errorf("a timed-out call returned the secret %+v", secret)
			}
		})
	}
}

func TestCanceledWhileTheKeychainBlocks(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	finished := make(chan string, 1)
	store := keyring.New(keyring.WithBackend(blockingBackend(release, finished)), keyring.WithTimeout(time.Minute))

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)

	setErr := store.Set(ctx, "home", credential.Secret{APIKey: "key"})
	if setErr == nil || !errors.Is(setErr, context.Canceled) {
		t.Fatalf("Set = %v, want a cause of context.Canceled", setErr)
	}

	if credential.IsUnavailable(setErr) {
		t.Errorf("a canceled call reports the keychain as unavailable, which would make a chain fall back: %v", setErr)
	}

	close(release)
	<-finished
}

func TestBackendFailuresAreTranslated(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name            string
		failure         error
		wantNotFound    bool
		wantUnavailable bool
	}{
		{name: "missing entry", failure: gokeyring.ErrNotFound, wantNotFound: true},
		{name: "no keychain", failure: errors.New("exec: \"dbus-launch\": executable file not found in $PATH"), wantUnavailable: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			store := keyring.New(keyring.WithBackend(keyring.Backend{
				Get: func(string, string) (string, error) { return "", tc.failure },
			}))

			_, getErr := store.Get(context.Background(), "home")
			if credential.IsNotFound(getErr) != tc.wantNotFound || credential.IsUnavailable(getErr) != tc.wantUnavailable {
				t.Errorf("Get = %v, want not found %t, unavailable %t", getErr, tc.wantNotFound, tc.wantUnavailable)
			}
		})
	}
}

// lockedBuffer is a log sink that is safe to read while a late keychain
// call still writes to it.
type lockedBuffer struct {
	mutex   sync.Mutex
	content strings.Builder
}

// Write implements io.Writer.
func (buffer *lockedBuffer) Write(data []byte) (int, error) {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()

	return buffer.content.Write(data)
}

// String returns what was logged so far.
func (buffer *lockedBuffer) String() string {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()

	return buffer.content.String()
}

// TestAbandonedCallsAreLogged covers a keychain call that is given up on
// after the timeout and completes later: both moments reach the log with
// the account name, and the secret never does.
func TestAbandonedCallsAreLogged(t *testing.T) {
	const timeout = 20 * time.Millisecond

	cases := []struct {
		name string
		verb string
		call func(store *keyring.Store) humane.Error
	}{
		{
			name: "late write", verb: "write",
			call: func(store *keyring.Store) humane.Error {
				return store.Set(context.Background(), "home", credential.Secret{APIKey: "very-secret-key"})
			},
		},
		{
			name: "late delete", verb: "delete",
			call: func(store *keyring.Store) humane.Error { return store.Delete(context.Background(), "home") },
		},
		{
			name: "late read", verb: "read",
			call: func(store *keyring.Store) humane.Error {
				_, getErr := store.Get(context.Background(), "home")

				return getErr
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			release := make(chan struct{})
			finished := make(chan string, 1)
			logs := &lockedBuffer{}

			store := keyring.New(
				keyring.WithBackend(blockingBackend(release, finished)),
				keyring.WithTimeout(timeout),
				keyring.WithLogger(slog.New(slog.NewTextHandler(logs, nil))),
			)

			if callErr := tc.call(store); !credential.IsUnavailable(callErr) {
				t.Fatalf("call error = %v, want the keychain reported unavailable", callErr)
			}

			if abandoned := logs.String(); !strings.Contains(abandoned, "abandoned after the timeout") || !strings.Contains(abandoned, "account=home") {
				t.Errorf("the abandonment was not logged with the account:\n%s", abandoned)
			}

			close(release)
			<-finished

			deadline := time.Now().Add(5 * time.Second)
			for !strings.Contains(logs.String(), "completed after it was abandoned") && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}

			logged := logs.String()
			for _, want := range []string{"level=WARN", "completed after it was abandoned", "account=home", "operation=" + tc.verb, "succeeded=true"} {
				if !strings.Contains(logged, want) {
					t.Errorf("log lacks %q:\n%s", want, logged)
				}
			}

			for _, secret := range []string{"very-secret-key", "late-key"} {
				if strings.Contains(logged, secret) {
					t.Errorf("log leaks a secret:\n%s", logged)
				}
			}
		})
	}
}
