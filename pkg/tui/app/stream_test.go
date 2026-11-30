package app_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	tuiapp "github.com/spechtlabs/unifi-cli/pkg/tui/app"
)

// stepMsg is the message the test wraps steps into.
type stepMsg struct {
	step tuiapp.Step
	next tea.Cmd
}

// drain runs a stream to its end and returns the steps in order.
func drain(t *testing.T, cmd tea.Cmd) []tuiapp.Step {
	t.Helper()

	steps := []tuiapp.Step{}

	for cmd != nil {
		msg, isStep := cmd().(stepMsg)
		if !isStep {
			t.Fatalf("the stream yielded %T", msg)
		}

		steps = append(steps, msg.step)
		cmd = msg.next
	}

	return steps
}

func TestStream(t *testing.T) {
	t.Parallel()

	wrap := func(step tuiapp.Step, next tea.Cmd) tea.Msg { return stepMsg{step: step, next: next} }

	cases := []struct {
		name         string
		partials     int
		err          humane.Error
		wantContexts []string
	}{
		{name: "only the result", wantContexts: []string{"final"}},
		{name: "partials then the result", partials: 3, wantContexts: []string{"partial", "partial", "partial", "final"}},
		{name: "more partials than the buffer holds are dropped, never blocking", partials: 64},
		{name: "a failure ends the stream", partials: 1, err: humane.New("The load failed.", "Try again."), wantContexts: []string{"partial", "final"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			steps := drain(t, tuiapp.Stream(func(deliver func(dashboard.Snapshot)) (dashboard.Snapshot, humane.Error) {
				for range tc.partials {
					deliver(dashboard.Snapshot{Context: "partial"})
				}

				return dashboard.Snapshot{Context: "final"}, tc.err
			}, wrap))

			last := steps[len(steps)-1]
			if !last.Final || last.Snapshot.Context != "final" || (last.Err != nil) != (tc.err != nil) {
				t.Fatalf("the last step is not the result: %+v", last)
			}

			for _, step := range steps[:len(steps)-1] {
				if step.Final || step.Err != nil {
					t.Errorf("a partial step is marked final or failed: %+v", step)
				}
			}

			if tc.wantContexts == nil {
				return
			}

			if len(steps) != len(tc.wantContexts) {
				t.Fatalf("got %d steps, want %d", len(steps), len(tc.wantContexts))
			}

			for index, want := range tc.wantContexts {
				if steps[index].Snapshot.Context != want {
					t.Errorf("step %d is %q, want %q", index, steps[index].Snapshot.Context, want)
				}
			}
		})
	}
}
