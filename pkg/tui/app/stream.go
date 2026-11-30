// Package app holds what the interactive bubbletea programs of unifi-cli
// share: turning a progressive snapshot load into a chain of commands, so a
// program's Update never blocks and still sees every part as it arrives.
package app

import (
	tea "charm.land/bubbletea/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
)

// streamBuffer is the capacity of a load's channel: one partial snapshot
// per part and the final one, so the loading goroutine never blocks, even
// when the program quits without draining it.
const streamBuffer = 16

// Step is one stage of a progressive load.
type Step struct {
	// Snapshot is the snapshot so far; on the final step, the result.
	Snapshot dashboard.Snapshot

	// Err is why the load failed. It is only set on the final step.
	Err humane.Error

	// Final reports that the load is over and no further step follows.
	Final bool
}

// LoadFunc loads a snapshot, calling deliver with the snapshot so far each
// time a part arrives, as dashboard.Loader.Stream does.
type LoadFunc func(deliver func(dashboard.Snapshot)) (dashboard.Snapshot, humane.Error)

// Stream returns the command that starts a progressive load and yields its
// first step. wrap turns a step into the program's own message; it is given
// the command that waits for the following step, which the program returns
// from Update to keep the chain going, and which is nil on the final step.
func Stream(load LoadFunc, wrap func(step Step, next tea.Cmd) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		steps := make(chan Step, streamBuffer)

		go func() {
			defer close(steps)

			snapshot, loadErr := load(func(partial dashboard.Snapshot) {
				// One slot stays free for the final step, so this
				// goroutine always ends, even when the program has
				// stopped listening. A partial that finds no room is
				// dropped: the next one, or the result, supersedes it.
				if len(steps) < cap(steps)-1 {
					steps <- Step{Snapshot: partial}
				}
			})

			steps <- Step{Snapshot: snapshot, Err: loadErr, Final: true}
		}()

		return await(steps, wrap)()
	}
}

// await returns the command that waits for the next step of a load.
func await(steps <-chan Step, wrap func(step Step, next tea.Cmd) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		step, open := <-steps
		if !open {
			return nil
		}

		if step.Final {
			return wrap(step, nil)
		}

		return wrap(step, await(steps, wrap))
	}
}
