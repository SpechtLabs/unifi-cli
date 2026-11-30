package disk_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/cache"
	"github.com/spechtlabs/unifi-cli/pkg/cache/disk"
)

// clock is a settable clock.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func newClock() *clock {
	return &clock{now: time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)}
}

func (clock *clock) Now() time.Time {
	clock.mu.Lock()
	defer clock.mu.Unlock()

	return clock.now
}

func (clock *clock) Advance(duration time.Duration) {
	clock.mu.Lock()
	defer clock.mu.Unlock()

	clock.now = clock.now.Add(duration)
}

type site struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// files lists the entry files of a namespace.
func files(t *testing.T, directory, namespace string) []string {
	t.Helper()

	listed, listErr := os.ReadDir(filepath.Join(directory, namespace))
	if listErr != nil {
		return nil
	}

	names := []string{}
	for _, file := range listed {
		names = append(names, file.Name())
	}

	return names
}

func TestRoundTripAndExpiry(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	directory := filepath.Join(t.TempDir(), "cache")
	now := newClock()
	store := disk.New(directory, disk.WithClock(now.Now))

	if store.Location() != directory {
		t.Errorf("Location = %q, want %q", store.Location(), directory)
	}

	var got []site
	if store.Get(ctx, "sites", "udm|local", &got) {
		t.Fatalf("an empty cache had a hit")
	}

	want := []site{{ID: "1", Name: "Default"}, {ID: "2", Name: "Lake House"}}
	if setErr := store.Set(ctx, "sites", "udm|local", want, 10*time.Minute); setErr != nil {
		t.Fatalf("Set: %v", setErr)
	}

	if !store.Get(ctx, "sites", "udm|local", &got) || len(got) != 2 || got[1] != want[1] {
		t.Fatalf("Get = %+v, want %+v", got, want)
	}

	// Another key and another namespace are other entries.
	if store.Get(ctx, "sites", "udm|cloud", &got) || store.Get(ctx, "completion", "udm|local", &got) {
		t.Errorf("a different key or namespace hit")
	}

	now.Advance(10*time.Minute - time.Second)

	if !store.Get(ctx, "sites", "udm|local", &got) {
		t.Errorf("the entry expired early")
	}

	now.Advance(time.Second)

	if store.Get(ctx, "sites", "udm|local", &got) {
		t.Errorf("the entry outlived its time to live")
	}

	if left := files(t, directory, "sites"); len(left) != 0 {
		t.Errorf("the expired entry was not removed: %v", left)
	}
}

func TestPermissionsAndAtomicWrites(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	directory := filepath.Join(t.TempDir(), "state", "cache")
	store := disk.New(directory)

	if setErr := store.Set(ctx, "sites", "key", []string{"a"}, time.Hour); setErr != nil {
		t.Fatalf("Set: %v", setErr)
	}

	for _, checked := range []struct {
		path string
		want os.FileMode
	}{
		{path: directory, want: 0o700},
		{path: filepath.Join(directory, "sites"), want: 0o700},
		{path: filepath.Join(directory, "sites", files(t, directory, "sites")[0]), want: 0o600},
	} {
		info, statErr := os.Stat(checked.path)
		if statErr != nil {
			t.Fatalf("stat %s: %v", checked.path, statErr)
		}

		if info.Mode().Perm() != checked.want {
			t.Errorf("%s has mode %o, want %o", checked.path, info.Mode().Perm(), checked.want)
		}
	}

	// Many writers and readers of one key never see a torn entry, and no
	// temporary file is left behind.
	var group sync.WaitGroup

	for writer := range 8 {
		group.Go(func() {
			for round := range 50 {
				_ = store.Set(ctx, "sites", "key", []string{fmt.Sprintf("writer-%d-%d", writer, round)}, time.Hour)

				var got []string
				if store.Get(ctx, "sites", "key", &got) && (len(got) != 1 || !strings.HasPrefix(got[0], "writer-")) {
					t.Errorf("read a torn entry: %q", got)
				}
			}
		})
	}

	group.Wait()

	if left := files(t, directory, "sites"); len(left) != 1 || !strings.HasSuffix(left[0], ".json") {
		t.Errorf("files after concurrent writes: %v, want one entry", left)
	}
}

func TestCorruptEntriesAreMisses(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		content string
	}{
		{name: "not JSON", content: "\x00\x01 garbage"},
		{name: "truncated", content: `{"key":"key","storedAt":"2026-03-14T12:00:00Z","expi`},
		{name: "empty", content: ""},
		{name: "another shape", content: `["not", "an", "entry"]`},
		{name: "a value of another type", content: `{"key":"key","storedAt":"2026-03-14T12:00:00Z","expiresAt":"2099-01-01T00:00:00Z","value":{"an":"object"}}`},
		{name: "the entry of another key with the same file", content: `{"key":"other","storedAt":"2026-03-14T12:00:00Z","expiresAt":"2099-01-01T00:00:00Z","value":["x"]}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			directory := t.TempDir()
			store := disk.New(directory)

			if setErr := store.Set(ctx, "sites", "key", []string{"a"}, time.Hour); setErr != nil {
				t.Fatalf("Set: %v", setErr)
			}

			path := filepath.Join(directory, "sites", files(t, directory, "sites")[0])
			if writeErr := os.WriteFile(path, []byte(tc.content), 0o600); writeErr != nil {
				t.Fatalf("corrupt the entry: %v", writeErr)
			}

			var got []string
			if store.Get(ctx, "sites", "key", &got) {
				t.Fatalf("a corrupt entry was a hit: %q", got)
			}

			// The store recovers: the next write is served again.
			if setErr := store.Set(ctx, "sites", "key", []string{"b"}, time.Hour); setErr != nil {
				t.Fatalf("Set after corruption: %v", setErr)
			}

			if !store.Get(ctx, "sites", "key", &got) || got[0] != "b" {
				t.Errorf("Get after rewrite = %q", got)
			}
		})
	}
}

func TestSecretsAreRefused(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	directory := t.TempDir()
	store := disk.New(directory)

	setErr := store.Set(ctx, "snapshot", "key", map[string]any{"wifi": map[string]any{"x_passphrase": "hunter2"}}, time.Hour)
	if setErr == nil || !cache.IsSecret(setErr) {
		t.Fatalf("Set error = %v, want a SecretError", setErr)
	}

	if left := files(t, directory, "snapshot"); len(left) != 0 {
		t.Errorf("a refused value left files behind: %v", left)
	}

	lenient := disk.New(directory, disk.WithSecretMatcher(func(string, string) bool { return false }))
	if lenientErr := lenient.Set(ctx, "snapshot", "key", map[string]any{"x_note": "fine"}, time.Hour); lenientErr != nil {
		t.Errorf("a custom matcher was not used: %v", lenientErr)
	}
}

func TestBounds(t *testing.T) {
	t.Parallel()

	t.Run("expired entries go first, then the oldest", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		directory := t.TempDir()
		now := newClock()
		store := disk.New(directory, disk.WithClock(now.Now), disk.WithMaxEntries(3))

		_ = store.Set(ctx, "completion", "short-lived", "x", time.Minute)
		now.Advance(time.Second)
		_ = store.Set(ctx, "completion", "oldest", "x", time.Hour)
		now.Advance(time.Second)
		_ = store.Set(ctx, "completion", "middle", "x", time.Hour)
		now.Advance(2 * time.Minute)
		_ = store.Set(ctx, "completion", "newer", "x", time.Hour)

		// Four entries exceed the bound: the expired one is evicted.
		var got string

		for key, want := range map[string]bool{"short-lived": false, "oldest": true, "middle": true, "newer": true} {
			if hit := store.Get(ctx, "completion", key, &got); hit != want {
				t.Errorf("after the first eviction, %q hit = %t, want %t", key, hit, want)
			}
		}

		now.Advance(time.Second)
		_ = store.Set(ctx, "completion", "newest", "x", time.Hour)

		// Nothing is expired now: the oldest entry is evicted.
		for key, want := range map[string]bool{"oldest": false, "middle": true, "newer": true, "newest": true} {
			if hit := store.Get(ctx, "completion", key, &got); hit != want {
				t.Errorf("after the second eviction, %q hit = %t, want %t", key, hit, want)
			}
		}
	})

	t.Run("a value over the size bound is not stored", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		store := disk.New(t.TempDir(), disk.WithMaxValueBytes(16))

		if setErr := store.Set(ctx, "sites", "key", strings.Repeat("x", 64), time.Hour); setErr != nil {
			t.Fatalf("Set: %v", setErr)
		}

		var got string
		if store.Get(ctx, "sites", "key", &got) {
			t.Errorf("an oversized value was stored")
		}
	})

	t.Run("a time to live of zero stores nothing and drops the old entry", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		store := disk.New(t.TempDir())

		_ = store.Set(ctx, "sites", "key", "old", time.Hour)
		_ = store.Set(ctx, "sites", "key", "new", 0)

		var got string
		if store.Get(ctx, "sites", "key", &got) {
			t.Errorf("Get = %q, want a miss", got)
		}
	})
}

func TestDeleteAndClear(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	directory := t.TempDir()
	store := disk.New(directory)

	seed := func() {
		_ = store.Set(ctx, "sites", "a", "x", time.Hour)
		_ = store.Set(ctx, "sites", "b", "x", time.Hour)
		_ = store.Set(ctx, "completion", "a", "x", time.Hour)
		_ = store.Set(ctx, "terminal", "a", "x", time.Hour)
	}

	hits := func() string {
		var got string

		found := []string{}

		for _, entry := range [][2]string{{"sites", "a"}, {"sites", "b"}, {"completion", "a"}, {"terminal", "a"}} {
			if store.Get(ctx, entry[0], entry[1], &got) {
				found = append(found, entry[0]+"/"+entry[1])
			}
		}

		return strings.Join(found, " ")
	}

	seed()

	if deleteErr := store.Delete(ctx, "sites", "a"); deleteErr != nil {
		t.Fatalf("Delete: %v", deleteErr)
	}

	if deleteErr := store.Delete(ctx, "sites", "never-stored"); deleteErr != nil {
		t.Errorf("deleting a missing entry failed: %v", deleteErr)
	}

	if got := hits(); got != "sites/b completion/a terminal/a" {
		t.Errorf("after Delete: %s", got)
	}

	if clearErr := store.Clear(ctx, "sites", "completion"); clearErr != nil {
		t.Fatalf("Clear: %v", clearErr)
	}

	if got := hits(); got != "terminal/a" {
		t.Errorf("after clearing two namespaces: %s", got)
	}

	seed()

	if clearErr := store.Clear(ctx); clearErr != nil {
		t.Fatalf("Clear: %v", clearErr)
	}

	if got := hits(); got != "" {
		t.Errorf("after clearing everything: %s", got)
	}

	// A cleared cache works again.
	seed()

	if got := hits(); got != "sites/a sites/b completion/a terminal/a" {
		t.Errorf("after reseeding: %s", got)
	}
}

func TestNamespaces(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	directory := t.TempDir()
	store := disk.New(directory)

	for _, namespace := range []string{"", "../escape", "a/b", "UPPER", "with space", strings.Repeat("x", 33), "."} {
		if setErr := store.Set(ctx, namespace, "key", "x", time.Hour); setErr == nil {
			t.Errorf("namespace %q was accepted by Set", namespace)
		}

		var got string
		if store.Get(ctx, namespace, "key", &got) {
			t.Errorf("namespace %q had a hit", namespace)
		}

		if clearErr := store.Clear(ctx, namespace); clearErr == nil {
			t.Errorf("namespace %q was accepted by Clear", namespace)
		}
	}

	if listed, _ := os.ReadDir(filepath.Dir(directory)); len(listed) != 1 {
		t.Errorf("a bad namespace wrote outside the cache directory: %v", listed)
	}
}

func TestUnwritableDirectory(t *testing.T) {
	t.Parallel()

	// A file where the directory should be: nothing can be written, and the
	// store says so with advice instead of panicking.
	blocker := filepath.Join(t.TempDir(), "cache")
	if writeErr := os.WriteFile(blocker, []byte("in the way"), 0o600); writeErr != nil {
		t.Fatalf("prepare: %v", writeErr)
	}

	store := disk.New(blocker)

	setErr := store.Set(t.Context(), "sites", "key", "x", time.Hour)
	if setErr == nil || len(setErr.Advice()) == 0 {
		t.Fatalf("Set error = %v, want a failure with advice", setErr)
	}

	var got string
	if store.Get(t.Context(), "sites", "key", &got) {
		t.Errorf("an unwritable cache had a hit")
	}
}
