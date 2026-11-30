package events_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

// patience bounds how long a follow test waits for output.
const patience = 10 * time.Second

// stream is an output buffer that can be read while a command writes to it.
type stream struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

// Write implements io.Writer.
func (stream *stream) Write(data []byte) (int, error) {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	return stream.buffer.Write(data)
}

// String returns what was written so far.
func (stream *stream) String() string {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	return stream.buffer.String()
}

// following is a `unifi events get --follow` running in the background.
type following struct {
	stdout *stream
	stderr *stream
	cancel context.CancelFunc
	done   chan error
}

// startFollowing runs `unifi <args>` until stop is called.
func startFollowing(t *testing.T, env *clitest.Env, args ...string) *following {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	application := env.App()

	root := support.Structural(&cobra.Command{Use: "unifi", SilenceErrors: true, SilenceUsage: true})
	root.AddGroup(support.Groups()...)
	support.AddGlobalFlags(root)
	root.AddCommand(subjects(application)...)

	running := &following{stdout: &stream{}, stderr: &stream{}, cancel: cancel, done: make(chan error, 1)}

	root.SetArgs(args)
	root.SetIn(strings.NewReader(""))
	root.SetOut(running.stdout)
	root.SetErr(running.stderr)

	go func() {
		running.done <- root.ExecuteContext(ctx)

		application.Close(context.WithoutCancel(ctx))
	}()

	t.Cleanup(cancel)

	return running
}

// waitFor blocks until the followed output holds the text.
func (following *following) waitFor(t *testing.T, text string) {
	t.Helper()

	deadline := time.Now().Add(patience)

	for !strings.Contains(following.stdout.String(), text) {
		if time.Now().After(deadline) {
			t.Fatalf("the followed log never showed %q:\n%s\nstderr:\n%s", text, following.stdout.String(), following.stderr.String())
		}

		select {
		case executeErr := <-following.done:
			t.Fatalf("the command ended early (%v) without showing %q:\n%s", executeErr, text, following.stdout.String())
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// stop interrupts the command and returns its error.
func (following *following) stop(t *testing.T) error {
	t.Helper()

	following.cancel()

	select {
	case executeErr := <-following.done:
		return executeErr
	case <-time.After(patience):
		t.Fatalf("the command did not stop after it was interrupted")

		return nil
	}
}

func TestFollowPrintsNewEventsUntilInterrupted(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	running := startFollowing(t, env, "events", "get", "--follow", "--interval", "100ms", "--limit", "5")

	// The backlog comes first, oldest of it first.
	running.waitFor(t, "iPad Air connected")

	backlog := running.stdout.String()
	if strings.Index(backlog, "Pixel 9 Pro roamed") > strings.Index(backlog, "iPad Air connected") {
		t.Errorf("the backlog is not printed oldest first:\n%s", backlog)
	}

	if strings.Contains(backlog, "TIME") {
		t.Errorf("the followed log has a table header:\n%s", backlog)
	}

	expect(t, run(t, env, "devices", "restart", "AP Office", "--yes"), 0, "Restarting AP Office.")
	running.waitFor(t, "admin restarted AP Office.")

	if executeErr := running.stop(t); executeErr != nil {
		t.Errorf("an interrupted follow failed: %v", executeErr)
	}

	final := running.stdout.String()
	if count := strings.Count(final, "iPad Air connected"); count != 1 {
		t.Errorf("an event was printed %d times, want once:\n%s", count, final)
	}

	if running.stderr.String() != "" {
		t.Errorf("an interrupted follow wrote to stderr:\n%s", running.stderr.String())
	}
}

func TestFollowStructuredEmitsOneObjectPerLine(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	running := startFollowing(t, env, "events", "get", "--follow", "--audit", "--interval", "100ms", "--limit", "3", "--output", "json")

	running.waitFor(t, "admin signed in from 192.168.10.20.")
	expect(t, run(t, env, "devices", "restart", "Core Switch", "--yes"), 0, "Restarting Core Switch.")
	running.waitFor(t, "admin restarted Core Switch.")

	if executeErr := running.stop(t); executeErr != nil {
		t.Errorf("an interrupted follow failed: %v", executeErr)
	}

	lines := strings.Split(strings.TrimSpace(running.stdout.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("followed %d lines, want the 3 of the backlog and the new one:\n%s", len(lines), running.stdout.String())
	}

	for _, line := range lines {
		var event api.Event

		if decodeErr := json.Unmarshal([]byte(line), &event); decodeErr != nil {
			t.Fatalf("a line is not one JSON object: %v\n%s", decodeErr, line)
		}

		if event.Category != api.CategoryAdmin || event.ID == "" {
			t.Errorf("unexpected event on a line: %+v", event)
		}
	}
}

func TestFollowStructuredYAMLEmitsDocuments(t *testing.T) {
	t.Parallel()

	running := startFollowing(t, clitest.New(t), "events", "get", "--follow", "--interval", "100ms", "--limit", "2", "-o", "yaml")

	running.waitFor(t, "iPad Air connected")

	if executeErr := running.stop(t); executeErr != nil {
		t.Errorf("an interrupted follow failed: %v", executeErr)
	}

	if documents := strings.Count(running.stdout.String(), "---\n"); documents != 2 {
		t.Errorf("followed %d YAML documents, want 2:\n%s", documents, running.stdout.String())
	}
}

func TestFollowInterruptedWhileConnectingExitsCleanly(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	application := env.App()
	defer application.Close(context.WithoutCancel(ctx))

	root := support.Structural(&cobra.Command{Use: "unifi", SilenceErrors: true, SilenceUsage: true})
	support.AddGlobalFlags(root)
	root.AddGroup(support.Groups()...)
	root.AddCommand(subjects(application)...)
	root.SetArgs([]string{"events", "get", "--follow"})
	root.SetOut(&stream{})
	root.SetErr(&stream{})

	finished := make(chan error, 1)

	go func() { finished <- root.ExecuteContext(ctx) }()

	select {
	case executeErr := <-finished:
		if executeErr != nil {
			t.Errorf("a follow interrupted while connecting failed: %v", executeErr)
		}
	case <-time.After(patience):
		t.Fatalf("the command did not stop on a canceled context")
	}
}

func TestOtherCommandsInterruptedMidFlightExit130(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// The same interruption that ends a follow with status 0 is a failure
	// for a listing: it could not do what it was asked to.
	if result := env.RunContext(ctx, "events", "get"); result.Code != support.ExitCanceled {
		t.Errorf("an interrupted listing exited %d, want %d\nstderr:\n%s", result.Code, support.ExitCanceled, result.Stderr)
	}
}

func TestFollowExitsZeroWhenInterrupted(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	running := startFollowing(t, env, "events", "get", "--follow", "--interval", "100ms", "--limit", "1")

	running.waitFor(t, "iPad Air connected")

	// main turns a nil error into exit status 0 and anything else into a
	// rendered error with a non-zero status.
	if executeErr := running.stop(t); executeErr != nil {
		t.Errorf("an interrupted follow returned %v, want nil for exit status 0", executeErr)
	}
}
