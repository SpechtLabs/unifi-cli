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
	running := startFollowing(t, env, "events", "get", "-f", "--audit", "--interval", "100ms", "--limit", "3", "--output", "json")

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

// logPath is where the mock controller serves the system log.
const logPath = "/v2/api/site/default/system-log"

// waitForErr blocks until the followed stderr holds the text.
func (following *following) waitForErr(t *testing.T, text string) {
	t.Helper()

	deadline := time.Now().Add(patience)

	for !strings.Contains(strings.Join(strings.Fields(following.stderr.String()), " "), text) {
		if time.Now().After(deadline) {
			t.Fatalf("stderr never showed %q:\n%s", text, following.stderr.String())
		}

		select {
		case executeErr := <-following.done:
			t.Fatalf("the command ended early (%v) without showing %q on stderr:\n%s", executeErr, text, following.stderr.String())
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func TestFollowDoesNotLoseABurstLargerThanTheLimit(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	// A long interval makes sure that everything below happens between two
	// polls: one poll has to bring back far more than --limit 1.
	running := startFollowing(t, env, "events", "get", "--follow", "--audit", "--interval", "1500ms", "--limit", "1", "-o", "json")
	running.waitFor(t, "admin signed in from 192.168.10.20.")

	devices := []string{"AP Office", "AP Living Room", "Core Switch", "Office Switch", "Garage Switch", "AP Hallway Mesh"}
	for _, device := range devices {
		expect(t, run(t, env, "devices", "restart", device, "--yes"), 0, "Restarting "+device+".")
	}

	for _, device := range devices {
		running.waitFor(t, "admin restarted "+device+".")
	}

	if executeErr := running.stop(t); executeErr != nil {
		t.Errorf("an interrupted follow failed: %v", executeErr)
	}

	final := running.stdout.String()
	for _, device := range devices {
		if count := strings.Count(final, "admin restarted "+device+"."); count != 1 {
			t.Errorf("the restart of %s was printed %d times, want once", device, count)
		}
	}

	// The burst arrives in the order it happened.
	if strings.Index(final, "admin restarted AP Office.") > strings.Index(final, "admin restarted AP Hallway Mesh.") {
		t.Errorf("the burst is not printed oldest first:\n%s", final)
	}
}

func TestFollowSurvivesATransientFailure(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	running := startFollowing(t, env, "events", "get", "--follow", "--interval", "100ms", "--limit", "2")
	running.waitFor(t, "iPad Air connected")

	env.Controller.InjectFailure(logPath, 500)
	running.waitForErr(t, "The log could not be read (1 of 5 tries)")

	// What happens during the outage is not lost.
	env.Controller.ClearFailures()
	expect(t, run(t, env, "devices", "restart", "AP Office", "--yes"), 0, "Restarting AP Office.")

	running.waitFor(t, "AP Office")
	running.waitForErr(t, "The log can be read again.")

	if executeErr := running.stop(t); executeErr != nil {
		t.Errorf("a follow that recovered failed in the end: %v", executeErr)
	}
}

func TestFollowGivesUpAfterSeveralFailuresInARow(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	running := startFollowing(t, env, "events", "get", "--follow", "--interval", "100ms", "--limit", "2")
	running.waitFor(t, "iPad Air connected")

	env.Controller.InjectFailure(logPath, 500)

	select {
	case executeErr := <-running.done:
		if executeErr == nil {
			t.Fatalf("the follow ended without an error although the log stayed unreadable")
		}

		if !strings.Contains(executeErr.Error(), "5 times in a row") {
			t.Errorf("the error does not say why the follow ended: %v", executeErr)
		}
	case <-time.After(2 * patience):
		t.Fatalf("the follow never gave up")
	}

	if tries := strings.Count(running.stderr.String(), "The log could not be read ("); tries != 4 {
		t.Errorf("stderr notes %d failed tries, want 4 before the fifth ends the follow:\n%s", tries, running.stderr.String())
	}
}

func TestFollowEndsAtOnceWhenTheCredentialsAreRejected(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	running := startFollowing(t, env, "events", "get", "--follow", "--interval", "100ms", "--limit", "2")
	running.waitFor(t, "iPad Air connected")

	env.Controller.InjectFailure(logPath, 401)

	select {
	case executeErr := <-running.done:
		if executeErr == nil || !strings.Contains(executeErr.Error(), "no longer accepts the credentials") {
			t.Errorf("the follow ended with %v, want the credentials error", executeErr)
		}
	case <-time.After(patience):
		t.Fatalf("the follow kept trying with rejected credentials")
	}

	if strings.Contains(running.stderr.String(), "tries") {
		t.Errorf("the follow retried although the credentials were rejected:\n%s", running.stderr.String())
	}
}

func TestFollowDoesNotPresentTheRestOfTheBacklogAsNew(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	// Several events with the same timestamp as the newest one: more than
	// the backlog's --limit shows.
	for _, device := range []string{"AP Office", "AP Living Room", "Core Switch"} {
		expect(t, run(t, env, "devices", "restart", device, "--yes"), 0, "Restarting "+device+".")
	}

	running := startFollowing(t, env, "events", "get", "--follow", "--interval", "100ms", "--limit", "1", "-o", "json")
	running.waitFor(t, "\n")

	// Let it poll a few times; nothing new happens.
	time.Sleep(600 * time.Millisecond)

	if executeErr := running.stop(t); executeErr != nil {
		t.Errorf("an interrupted follow failed: %v", executeErr)
	}

	if lines := strings.Count(running.stdout.String(), "\n"); lines != 1 {
		t.Errorf("the follow printed %d events, want only the one of the backlog:\n%s", lines, running.stdout.String())
	}
}
