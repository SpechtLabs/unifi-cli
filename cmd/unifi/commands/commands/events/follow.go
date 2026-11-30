package events

import (
	"encoding/json"
	"slices"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/output"
	eventsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/events"
)

// follower prints events as they arrive, each one once.
type follower struct {
	scope   *support.Scope
	options eventsview.Options
	seen    map[string]bool
}

// follow prints the selected events oldest first and then keeps polling for
// new ones until the command's context ends.
//
// Exit status: a follow has no natural end, so being interrupted (Ctrl-C,
// SIGTERM, a canceled context) is how it is meant to end. It then returns
// nil and the process exits 0, like `tail -f | head` or `kubectl logs -f`
// ending cleanly. This is deliberately different from every other command,
// which exits 130 when it is interrupted before it could finish its work.
// Only a log that can no longer be read is an error.
func follow(scope *support.Scope, session app.Session, selected selection, interval time.Duration, options eventsview.Options) error {
	current := &follower{scope: scope, options: options, seen: map[string]bool{}}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		events, eventsErr := selected.fetch(scope, session)

		switch {
		case scope.Context().Err() != nil:
			return nil
		case eventsErr != nil:
			return eventsErr
		}

		if printErr := current.print(events); printErr != nil {
			return printErr
		}

		select {
		case <-scope.Context().Done():
			return nil
		case <-ticker.C:
		}
	}
}

// print writes the events not seen before, oldest first.
func (follower *follower) print(newestFirst []api.Event) humane.Error {
	for _, event := range slices.Backward(newestFirst) {
		key := eventKey(event)
		if follower.seen[key] {
			continue
		}

		follower.seen[key] = true

		if writeErr := follower.write(event); writeErr != nil {
			return writeErr
		}
	}

	return nil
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
