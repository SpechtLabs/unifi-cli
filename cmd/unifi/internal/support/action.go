package support

import (
	"net/http"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
)

// The outcomes of an action.
const (
	// StatusOK means the action was carried out.
	StatusOK = "ok"

	// StatusUnchanged means there was nothing to do: the target already
	// was in the state the action leads to.
	StatusUnchanged = "unchanged"

	// StatusFailed means the action could not be carried out. It only
	// occurs in the results of verbs that act on several targets and go on
	// past a failure; a verb with one target returns an error instead.
	StatusFailed = "failed"
)

// The kinds of things actions target.
const (
	TargetDevice = "device"
	TargetClient = "client"
	TargetPort   = "port"
)

// ActionResult is the structured form of a completed action, the same for
// every verb that changes something.
type ActionResult struct {
	// Status is StatusOK, StatusUnchanged or StatusFailed.
	Status string `json:"status" yaml:"status"`

	// Action is the verb that was run, such as "restart" or "poe".
	Action string `json:"action" yaml:"action"`

	// Target is what the action was about.
	Target ActionTarget `json:"target" yaml:"target"`

	// Changes describes what was done, one sentence per change. It is
	// empty when nothing changed.
	Changes []string `json:"changes" yaml:"changes"`

	// Message is the line people are shown.
	Message string `json:"message" yaml:"message"`

	// DryRun reports that nothing was done: the result describes what the
	// action would do. It is left out of results of actions that ran.
	DryRun bool `json:"dryRun,omitempty" yaml:"dryRun,omitempty"`
}

// ActionTarget names what an action was about.
type ActionTarget struct {
	// Kind is TargetDevice, TargetClient or TargetPort.
	Kind string `json:"kind" yaml:"kind"`

	// Name is the name of the device or client; for ports, of the device
	// they belong to.
	Name string `json:"name" yaml:"name"`

	// ID is the target's identifier, when it has one.
	ID string `json:"id,omitempty" yaml:"id,omitempty"`

	// MAC is the MAC address of the device or client.
	MAC string `json:"mac,omitempty" yaml:"mac,omitempty"`

	// Ports lists the numbers of the ports acted on.
	Ports []int `json:"ports,omitempty" yaml:"ports,omitempty"`
}

// Changed returns the result of an action that was carried out.
func Changed(action string, target ActionTarget, changes ...string) ActionResult {
	message := ""
	if len(changes) > 0 {
		message = changes[0]
	}

	return ActionResult{Status: StatusOK, Action: action, Target: target, Changes: changes, Message: message}
}

// WouldChange returns the result of a dry run: what the action would do if
// it ran. The changes are worded as intentions, as in "Would rename port 5
// on Core Switch to \"Printer\"."; the status is the one the action would
// end with.
func WouldChange(action string, target ActionTarget, changes ...string) ActionResult {
	result := Changed(action, target, changes...)
	result.DryRun = true

	return result
}

// Unchanged returns the result of an action that had nothing to do.
func Unchanged(action string, target ActionTarget, message string) ActionResult {
	return ActionResult{Status: StatusUnchanged, Action: action, Target: target, Changes: []string{}, Message: message}
}

// Failed returns the result of an action that could not be carried out on
// one of several targets.
func Failed(action string, target ActionTarget, message string) ActionResult {
	return ActionResult{Status: StatusFailed, Action: action, Target: target, Changes: []string{}, Message: message}
}

// FailedBecause returns the result of an action that could not be carried
// out on one of several targets, with the root cause of the error after the
// message: the line of a report has no room for advice, but it has to say
// why.
func FailedBecause(action string, target ActionTarget, message string, cause error) ActionResult {
	_, _, causes := Explain(cause)

	reason := cause.Error()
	if len(causes) > 0 {
		reason = causes[len(causes)-1]
	}

	return Failed(action, target, message+" "+reason)
}

// Acted reports the result of an action on one target. People get a notice:
// a success for what was done, with further changes below the first and the
// hints after them, or a plain information for what already was the case
// and for what a dry run would do.
// Structured output gets the result and nothing else.
func (scope *Scope) Acted(result ActionResult, hints ...string) humane.Error {
	return scope.Emit(result, func() string {
		return scope.actionNotice(result, followUps(result, hints))
	})
}

// followUps returns the hints that fit a result. A hint says what to do
// after something was done ("watch it come back"); after nothing was done,
// because there was nothing to do, it could not be done or it was a dry
// run, there is nothing to follow up on.
func followUps(result ActionResult, hints []string) []string {
	if result.Status != StatusOK || result.DryRun {
		return nil
	}

	return hints
}

// ActedOnAll reports the results of a verb that takes several targets.
// Structured output is always the list, also for one target, so that its
// shape does not depend on how many names were given. A caller whose results
// may hold failures follows up with AnyFailed.
func (scope *Scope) ActedOnAll(results []ActionResult, hints ...string) humane.Error {
	return scope.Emit(results, func() string {
		blocks := make([]string, 0, len(results))

		// The hints follow up on what was done, once, under the last
		// result that did something.
		last := -1

		for index, result := range results {
			if len(followUps(result, hints)) > 0 {
				last = index
			}
		}

		for index, result := range results {
			var shown []string
			if index == last {
				shown = hints
			}

			blocks = append(blocks, scope.actionNotice(result, shown))
		}

		return layout.Rows(0, blocks...)
	})
}

// AnyFailed reports whether one of the results is a failure. A command that
// has reported such results exits with ExitCodeError{Code: ExitError}: every
// failure is already shown, so nothing further is printed.
func AnyFailed(results []ActionResult) bool {
	for _, result := range results {
		if result.Status == StatusFailed {
			return true
		}
	}

	return false
}

// actionNotice renders one result for people.
func (scope *Scope) actionNotice(result ActionResult, hints []string) string {
	kind := notice.KindSuccess

	// Nothing has succeeded in a dry run; it informs.
	switch {
	case result.Status == StatusFailed:
		kind = notice.KindError
	case result.Status == StatusUnchanged || result.DryRun:
		kind = notice.KindInfo
	}

	var details []string
	if len(result.Changes) > 1 {
		details = result.Changes[1:]
	}

	return notice.New(scope.Theme,
		notice.WithKind(kind),
		notice.WithMessage(result.Message),
		notice.WithDetails(details...),
		notice.WithHints(hints...),
	).Render(scope.Width)
}

// WriteAdvice returns the advice for a change the controller did not make.
// Only a controller that rejected the credentials (401, 403) is a reason to
// look at the API key; advising that for a mistyped profile name would send
// people the wrong way. The advice stands on its own: it does not point at
// where on the screen the cause is shown.
func WriteAdvice(cause error) []string {
	if transport.IsStatus(cause, http.StatusUnauthorized) || transport.IsStatus(cause, http.StatusForbidden) {
		return []string{"Check that your API key may change the network; read-only keys cannot."}
	}

	return []string{"Nothing was changed for this target. Correct what the controller did not accept, then run the command again."}
}
