package file_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/credential/file"
)

func TestRoundTrip(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nested", "credentials.yaml")
	store := file.New(path)

	if store.Name() != file.Name || store.Path() != path {
		t.Fatalf("Name/Path = %q/%q", store.Name(), store.Path())
	}

	if _, getErr := store.Get(ctx, "home"); !credential.IsNotFound(getErr) {
		t.Fatalf("Get before any Set = %v, want NotFoundError", getErr)
	}

	home := credential.Secret{APIKey: "key-home"}
	lake := credential.Secret{APIKey: "key-lake", Cookie: "UBIC_AUTH=abc"}

	for account, secret := range map[string]credential.Secret{"home": home, "lake": lake} {
		if setErr := store.Set(ctx, account, secret); setErr != nil {
			t.Fatalf("Set(%q): %v", account, setErr)
		}
	}

	// A second store on the same path proves the data is on disk.
	reopened := file.New(path)

	cases := []struct {
		account string
		want    credential.Secret
	}{
		{account: "home", want: home},
		{account: "lake", want: lake},
	}

	for _, tc := range cases {
		t.Run(tc.account, func(t *testing.T) {
			got, getErr := reopened.Get(ctx, tc.account)
			if getErr != nil {
				t.Fatalf("Get: %v", getErr)
			}

			if got != tc.want {
				t.Errorf("Get = %+v, want %+v", got, tc.want)
			}
		})
	}

	if deleteErr := reopened.Delete(ctx, "home"); deleteErr != nil {
		t.Fatalf("Delete: %v", deleteErr)
	}

	if _, getErr := store.Get(ctx, "home"); !credential.IsNotFound(getErr) {
		t.Errorf("Get after Delete = %v, want NotFoundError", getErr)
	}

	if deleteErr := store.Delete(ctx, "home"); !credential.IsNotFound(deleteErr) {
		t.Errorf("second Delete = %v, want NotFoundError", deleteErr)
	}

	if got, getErr := store.Get(ctx, "lake"); getErr != nil || got != lake {
		t.Errorf("other account changed by Delete: %+v, %v", got, getErr)
	}
}

func TestFileIsOwnerOnly(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("permission bits do not exist on Windows")
	}

	directory := filepath.Join(t.TempDir(), "state")
	path := filepath.Join(directory, "credentials.yaml")
	store := file.New(path)

	for _, account := range []string{"one", "two"} {
		if setErr := store.Set(context.Background(), account, credential.Secret{APIKey: "k"}); setErr != nil {
			t.Fatalf("Set: %v", setErr)
		}
	}

	cases := []struct {
		name string
		path string
		want os.FileMode
	}{
		{name: "file", path: path, want: 0o600},
		{name: "directory", path: directory, want: 0o700},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			info, statErr := os.Stat(tc.path)
			if statErr != nil {
				t.Fatalf("stat: %v", statErr)
			}

			if got := info.Mode().Perm(); got != tc.want {
				t.Errorf("mode = %04o, want %04o", got, tc.want)
			}
		})
	}

	entries, readErr := os.ReadDir(directory)
	if readErr != nil {
		t.Fatalf("read directory: %v", readErr)
	}

	if len(entries) != 1 {
		t.Errorf("directory holds %d entries, want only the credentials file", len(entries))
	}
}

func TestRefusesExposedFile(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("permission bits do not exist on Windows")
	}

	cases := []struct {
		name string
		mode os.FileMode
	}{
		{name: "group readable", mode: 0o640},
		{name: "world readable", mode: 0o604},
		{name: "default umask", mode: 0o644},
		{name: "group writable", mode: 0o620},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "credentials.yaml")
			content := "accounts:\n  home:\n    apiKey: top-secret\n"

			if writeErr := os.WriteFile(path, []byte(content), 0o600); writeErr != nil {
				t.Fatalf("seed: %v", writeErr)
			}

			if chmodErr := os.Chmod(path, tc.mode); chmodErr != nil {
				t.Fatalf("chmod: %v", chmodErr)
			}

			store := file.New(path)

			_, getErr := store.Get(context.Background(), "home")
			if getErr == nil {
				t.Fatal("Get read a file other users can access")
			}

			if credential.IsNotFound(getErr) {
				t.Fatalf("exposed file reported as NotFoundError: %v", getErr)
			}

			advice := strings.Join(getErr.Advice(), " ")
			if !strings.Contains(advice, "`chmod 600 "+path+"`") {
				t.Errorf("advice %q does not give the chmod command", advice)
			}

			if strings.Contains(getErr.Display(), "top-secret") {
				t.Errorf("secret leaked into the error: %s", getErr.Display())
			}

			if setErr := store.Set(context.Background(), "home", credential.Secret{APIKey: "new"}); setErr == nil {
				t.Error("Set wrote into a file other users can access")
			}
		})
	}
}

func TestBrokenFiles(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		prepare    func(t *testing.T, path string)
		wantAdvice string
	}{
		{
			name: "invalid yaml",
			prepare: func(t *testing.T, path string) {
				t.Helper()

				if writeErr := os.WriteFile(path, []byte("accounts: [top-secret\n"), 0o600); writeErr != nil {
					t.Fatalf("seed: %v", writeErr)
				}
			},
			wantAdvice: "`accounts:`",
		},
		{
			name: "wrong shape",
			prepare: func(t *testing.T, path string) {
				t.Helper()

				if writeErr := os.WriteFile(path, []byte("accounts: top-secret\n"), 0o600); writeErr != nil {
					t.Fatalf("seed: %v", writeErr)
				}
			},
			wantAdvice: "`accounts:`",
		},
		{
			name: "directory",
			prepare: func(t *testing.T, path string) {
				t.Helper()

				if mkdirErr := os.Mkdir(path, 0o700); mkdirErr != nil {
					t.Fatalf("seed: %v", mkdirErr)
				}
			},
			wantAdvice: "remove the directory",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "credentials.yaml")
			tc.prepare(t, path)

			_, getErr := file.New(path).Get(context.Background(), "home")
			if getErr == nil {
				t.Fatal("Get succeeded on a broken file")
			}

			if !strings.Contains(strings.Join(getErr.Advice(), " "), tc.wantAdvice) {
				t.Errorf("advice %q does not contain %q", getErr.Advice(), tc.wantAdvice)
			}

			if strings.Contains(getErr.Display(), "top-secret") {
				t.Errorf("file content leaked into the error: %s", getErr.Display())
			}
		})
	}
}

func TestEmptyPath(t *testing.T) {
	t.Parallel()

	store := file.New("")

	if _, getErr := store.Get(context.Background(), "home"); getErr == nil || credential.IsNotFound(getErr) {
		t.Errorf("Get with empty path = %v, want a configuration error", getErr)
	}

	if setErr := store.Set(context.Background(), "home", credential.Secret{}); setErr == nil {
		t.Error("Set with empty path succeeded")
	}
}

func TestUnwritableDirectory(t *testing.T) {
	t.Parallel()

	// A regular file where the directory should be makes MkdirAll fail on
	// every platform, also when the tests run as root.
	blocker := filepath.Join(t.TempDir(), "blocker")
	if writeErr := os.WriteFile(blocker, nil, 0o600); writeErr != nil {
		t.Fatalf("seed: %v", writeErr)
	}

	store := file.New(filepath.Join(blocker, "credentials.yaml"))

	setErr := store.Set(context.Background(), "home", credential.Secret{APIKey: "k"})
	if setErr == nil {
		t.Fatal("Set succeeded below a regular file")
	}

	if !strings.Contains(strings.Join(setErr.Advice(), " "), "UNIFI_API_KEY") {
		t.Errorf("advice %q does not offer UNIFI_API_KEY", setErr.Advice())
	}
}

func TestConcurrentSets(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := file.New(filepath.Join(t.TempDir(), "credentials.yaml"))
	accounts := []string{"a", "b", "c", "d", "e", "f"}

	var group sync.WaitGroup
	for _, account := range accounts {
		group.Go(func() {
			if setErr := store.Set(ctx, account, credential.Secret{APIKey: "key-" + account}); setErr != nil {
				t.Errorf("Set(%q): %v", account, setErr)
			}
		})
	}

	group.Wait()

	for _, account := range accounts {
		got, getErr := store.Get(ctx, account)
		if getErr != nil || got.APIKey != "key-"+account {
			t.Errorf("Get(%q) = %+v, %v", account, got, getErr)
		}
	}
}

// TestConcurrentStoresDoNotLoseUpdates stands in for several unifi
// processes: every Store has its own mutex, so only the lock file keeps one
// from overwriting what another just wrote.
func TestConcurrentStoresDoNotLoseUpdates(t *testing.T) {
	t.Parallel()

	const writers = 24

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "credentials.yaml")

	var group sync.WaitGroup
	for writer := range writers {
		group.Go(func() {
			account := "account-" + strconv.Itoa(writer)
			if setErr := file.New(path).Set(ctx, account, credential.Secret{APIKey: "key-" + account}); setErr != nil {
				t.Errorf("Set(%q): %v", account, setErr)
			}
		})
	}

	group.Wait()

	for writer := range writers {
		account := "account-" + strconv.Itoa(writer)
		if got, getErr := file.New(path).Get(ctx, account); getErr != nil || got.APIKey != "key-"+account {
			t.Errorf("Get(%q) = %+v, %v: an update was lost", account, got.APIKey, getErr)
		}
	}

	if _, statErr := os.Stat(path + ".lock"); !os.IsNotExist(statErr) {
		t.Errorf("the lock file was left behind: %v", statErr)
	}
}

func TestLockFile(t *testing.T) {
	t.Parallel()

	canceledLater := func() (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.Background(), 40*time.Millisecond)
	}

	cases := []struct {
		name        string
		lockAge     time.Duration
		options     []file.Option
		ctx         func() (context.Context, context.CancelFunc)
		wantMessage string
		wantAdvice  string
		wantLock    bool
	}{
		{name: "a fresh lock of another process blocks until the timeout", lockAge: 0, options: []file.Option{file.WithLockTimeout(60 * time.Millisecond)}, wantMessage: "is locked by another unifi process", wantAdvice: "remove the leftover lock with `rm ", wantLock: true},
		{name: "a stale lock is taken over", lockAge: time.Minute},
		{name: "the stale age is configurable", lockAge: 2 * time.Second, options: []file.Option{file.WithStaleLockAge(time.Second)}},
		{name: "a lock just below the stale age still blocks", lockAge: 20 * time.Second, options: []file.Option{file.WithLockTimeout(60 * time.Millisecond)}, wantMessage: "is locked by another unifi process", wantAdvice: "Wait for the other", wantLock: true},
		{name: "cancellation ends the wait", lockAge: 0, ctx: canceledLater, wantMessage: "canceled while waiting for its lock", wantAdvice: "Run the command again", wantLock: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "credentials.yaml")
			lockPath := path + ".lock"

			seeded := file.New(path)
			if setErr := seeded.Set(context.Background(), "home", credential.Secret{APIKey: "old"}); setErr != nil {
				t.Fatalf("seed: %v", setErr)
			}

			if writeErr := os.WriteFile(lockPath, []byte("1\n"), 0o600); writeErr != nil {
				t.Fatalf("create lock: %v", writeErr)
			}

			created := time.Now().Add(-tc.lockAge)
			if chtimesErr := os.Chtimes(lockPath, created, created); chtimesErr != nil {
				t.Fatalf("age lock: %v", chtimesErr)
			}

			ctx, cancel := context.Background(), context.CancelFunc(func() {})
			if tc.ctx != nil {
				ctx, cancel = tc.ctx()
			}
			defer cancel()

			setErr := file.New(path, tc.options...).Set(ctx, "home", credential.Secret{APIKey: "new"})

			_, statErr := os.Stat(lockPath)
			if (statErr == nil) != tc.wantLock {
				t.Errorf("lock file exists = %v, want %v", statErr == nil, tc.wantLock)
			}

			_ = os.Remove(lockPath)
			got, _ := seeded.Get(context.Background(), "home")

			if tc.wantMessage == "" {
				if setErr != nil || got.APIKey != "new" {
					t.Fatalf("Set = %v, file holds %q; want the new key", setErr, got.APIKey)
				}

				return
			}

			if setErr == nil {
				t.Fatal("Set succeeded although the file was locked")
			}

			if display := setErr.Display(); !strings.Contains(display, tc.wantMessage) || !strings.Contains(display, tc.wantAdvice) {
				t.Errorf("Display() = %q, want %q and %q", display, tc.wantMessage, tc.wantAdvice)
			}

			if got.APIKey != "old" {
				t.Errorf("the file was changed without the lock: %q", got.APIKey)
			}
		})
	}
}

func TestLockIsReleased(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		change  func(store *file.Store) error
		wantErr bool
	}{
		{name: "after a set", change: func(store *file.Store) error {
			return asError(store.Set(context.Background(), "home", credential.Secret{APIKey: "k"}))
		}},
		{name: "after a failed delete", wantErr: true, change: func(store *file.Store) error {
			return asError(store.Delete(context.Background(), "missing"))
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "nested", "credentials.yaml")

			if changeErr := tc.change(file.New(path)); (changeErr != nil) != tc.wantErr {
				t.Fatalf("change error = %v, want failure %v", changeErr, tc.wantErr)
			}

			if _, statErr := os.Stat(path + ".lock"); !os.IsNotExist(statErr) {
				t.Errorf("the lock file was left behind: %v", statErr)
			}
		})
	}
}

// asError turns a nil humane error into a nil error.
func asError(humaneErr humane.Error) error {
	if humaneErr == nil {
		return nil
	}

	return humaneErr
}
