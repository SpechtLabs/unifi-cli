package events

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	"github.com/spechtlabs/unifi-cli/pkg/output"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	eventsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/events"
)

// The pacing and the limits of a follow.
const (
	// overlap is how far a poll reaches back behind the newest event seen.
	// Controllers stamp events when they happen, not when they are stored,
	// so an event can turn up slightly behind a newer one.
	overlap = 2 * time.Second

	// maxPollLimit caps how many events one poll asks for while it
	// catches up with a burst.
	maxPollLimit = 10000

	// maxFailures is how many polls in a row may fail before the follow
	// gives up.
	maxFailures = 5

	// maxBackoff caps the pause after a failed poll.
	maxBackoff = time.Minute

	// maxSeen caps the events remembered for deduplication. Events leave
	// the memory once they are older than the overlap; the cap only guards
	// against controllers that stamp everything with one time.
	maxSeen = 20000
)

// follower prints events as they arrive, each one once.
type follower struct {
	scope    *support.Scope
	session  app.Session
	selected selection
	options  eventsview.Options

	// newest is the time of the newest event printed, where the next poll
	// starts from.
	newest time.Time

	// seen remembers the events printed that a poll may return again,
	// with their times.
	seen map[string]time.Time
}

// follow prints the selected events oldest first and then keeps polling for
// new ones until the command's context ends.
//
// Every poll asks for what happened since the newest event seen, minus a
// small overlap, and grows its limit until it has all of it, so a burst
// larger than --limit is not lost. --limit only sizes the backlog shown at
// the start.
//
// A poll that fails does not end the follow: networks blip and controllers
// restart. The failure is noted on stderr and the next poll waits longer;
// only several failures in a row, or the controller rejecting the
// credentials, end it.
//
// Exit status: a follow has no natural end, so being interrupted (Ctrl-C,
// SIGTERM, a canceled context) is how it is meant to end. It then returns
// nil and the process exits 0, like `tail -f | head` or `kubectl logs -f`
// ending cleanly. This is deliberately different from every other command,
// which exits 130 when it is interrupted before it could finish its work.
// Only a log that can no longer be read is an error.
func follow(scope *support.Scope, session app.Session, selected selection, interval time.Duration, options eventsview.Options) error {
	current := &follower{
		scope: scope, session: session, selected: selected, options: options,
		newest: selected.query.Since, seen: map[string]time.Time{},
	}

	// The backlog is a plain listing; if that fails there is nothing to
	// follow yet and the error says why.
	backlog, backlogErr := selected.fetch(scope, session)

	switch {
	case scope.Context().Err() != nil:
		return nil
	case backlogErr != nil:
		return backlogErr
	}

	if printErr := current.print(backlog); printErr != nil {
		return printErr
	}

	current.prime()

	failures := 0

	for {
		if !sleep(scope, pause(interval, failures)) {
			return nil
		}

		events, pollErr := current.poll()

		switch {
		case scope.Context().Err() != nil:
			return nil
		case pollErr != nil:
			failures++

			if giveUpErr := current.failed(pollErr, failures, pause(interval, failures)); giveUpErr != nil {
				return giveUpErr
			}

			continue
		}

		if failures > 0 {
			scope.Note(notice.Info(scope.Theme, "The log can be read again.").Render(scope.Width))
		}

		failures = 0

		if printErr := current.print(events); printErr != nil {
			return printErr
		}
	}
}

// pause returns how long to wait before the next poll: the interval, doubled
// for every failure in a row, up to a minute.
func pause(interval time.Duration, failures int) time.Duration {
	wait := interval

	for range failures {
		wait *= 2

		if wait >= maxBackoff {
			return max(maxBackoff, interval)
		}
	}

	return wait
}

// sleep waits, and reports false when the command was interrupted instead.
func sleep(scope *support.Scope, wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case <-scope.Context().Done():
		return false
	case <-timer.C:
		return true
	}
}

// failed handles a poll that failed: it returns the error that ends the
// follow, or notes the failure on stderr and returns nil to try again.
func (follower *follower) failed(pollErr humane.Error, failures int, retryIn time.Duration) error {
	scope := follower.scope

	if transport.IsStatus(pollErr, http.StatusUnauthorized) || transport.IsStatus(pollErr, http.StatusForbidden) {
		return humane.Wrap(pollErr, "The controller no longer accepts the credentials, so the log cannot be followed.",
			"Sign in again with `unifi login`, then restart the command.")
	}

	if failures >= maxFailures {
		return humane.Wrap(pollErr, fmt.Sprintf("The log could not be read %d times in a row, so the follow ends.", failures),
			"Check that the controller is reachable, for example with `unifi devices get`, then restart the command.")
	}

	scope.App.Logger().Warn("following the log: poll failed", "error", pollErr.Error(), "failures", failures)
	scope.Note(notice.Warning(scope.Theme,
		fmt.Sprintf("The log could not be read (%d of %d tries): %s", failures, maxFailures, pollErr.Error()),
		fmt.Sprintf("Trying again in %s.", retryIn)).Render(scope.Width))

	return nil
}

// poll returns the events since the newest one seen, newest first. It asks
// for more until the answer is not cut off by its limit, so that a burst is
// read completely.
func (follower *follower) poll() ([]api.Event, humane.Error) {
	since := follower.newest
	if !since.IsZero() {
		since = since.Add(-overlap)
	}

	for limit := follower.selected.limit; ; limit = min(limit*2, maxPollLimit) {
		events, complete, fetchErr := follower.selected.fetchSince(follower.scope, follower.session, since, limit)
		if fetchErr != nil {
			return nil, fetchErr
		}

		if complete || limit >= maxPollLimit {
			return events, nil
		}
	}
}

// prime remembers, without printing, the events around the newest of the
// backlog that the backlog's --limit left out. The first poll reaches back
// behind that newest event and would otherwise present them as new. A prime
// that fails changes nothing: the worst case is a few old lines.
func (follower *follower) prime() {
	if follower.newest.IsZero() {
		return
	}

	events, pollErr := follower.poll()
	if pollErr != nil {
		follower.scope.App.Logger().Warn("following the log: priming failed", "error", pollErr.Error())

		return
	}

	for _, event := range events {
		if key := eventKey(event); !event.Time.After(follower.newest) {
			if _, printed := follower.seen[key]; !printed {
				follower.seen[key] = event.Time
			}
		}
	}
}

// print writes the events not seen before, oldest first, and moves on from
// the newest of them.
func (follower *follower) print(newestFirst []api.Event) humane.Error {
	for _, event := range slices.Backward(newestFirst) {
		key := eventKey(event)
		if _, printed := follower.seen[key]; printed {
			continue
		}

		follower.seen[key] = event.Time

		if event.Time.After(follower.newest) {
			follower.newest = event.Time
		}

		if writeErr := follower.write(event); writeErr != nil {
			return writeErr
		}
	}

	follower.forget()

	return nil
}

// forget drops the events no poll can return again: the ones older than the
// overlap behind the newest. Should that still leave too many, because a
// controller stamps everything alike, the oldest half goes.
func (follower *follower) forget() {
	horizon := follower.newest.Add(-overlap)

	for key, moment := range follower.seen {
		if moment.Before(horizon) {
			delete(follower.seen, key)
		}
	}

	if len(follower.seen) <= maxSeen {
		return
	}

	keys := slices.SortedFunc(maps.Keys(follower.seen), func(left, right string) int {
		return cmp.Or(follower.seen[left].Compare(follower.seen[right]), strings.Compare(left, right))
	})

	for _, key := range keys[:len(keys)/2] {
		delete(follower.seen, key)
	}
}

// write prints one event: a line for people, one JSON object per line or
// one YAML document for machines.
func (follower *follower) write(event api.Event) humane.Error {
	scope := follower.scope

	switch scope.Format {
	case output.JSON:
		encoded, encodeErr := json.Marshal(event)
		if encodeErr != nil {
			return humane.Wrap(encodeErr, "An event could not be encoded as JSON.",
				"Run the command without `--output json` to read the event.")
		}

		return scope.Print(string(encoded))
	case output.YAML:
		if printErr := scope.Print("---"); printErr != nil {
			return printErr
		}

		return output.WriteYAML(scope.Cmd.OutOrStdout(), event)
	case output.Text, output.Wide:
	}

	return scope.Print(eventsview.Line(scope.Theme, event, scope.Width, follower.options))
}

// eventKey identifies an event. Controllers that do not number their events
// are told apart by time and content.
func eventKey(event api.Event) string {
	if event.ID != "" {
		return event.ID
	}

	return event.Time.UTC().Format(time.RFC3339Nano) + "|" + event.Key + "|" + event.Message
}
