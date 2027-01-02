package buckle

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	sdk "github.com/SierraSoftworks/buckle/sdk/go"
	humane "github.com/sierrasoftworks/humane-errors-go"
)

// ControllerError marks the cause of a failure of the controller, or of the
// way to it, rather than of the configuration: Buckle shows it as the
// system's, not as one for whoever wrote the unit.
type ControllerError struct {
	// Cause is what the client reported.
	Cause error
}

// Error implements error.
func (controller ControllerError) Error() string { return controller.Cause.Error() }

// Unwrap returns what the client reported, so that its advice stays
// reachable.
//
//nolint:golint-sl,nolintlint // humaneerror: Unwrap has the signature errors.Unwrap looks for; golint-sl honors the directive itself, which nolintlint then takes for unused
func (controller ControllerError) Unwrap() error { return controller.Cause }

// controllerFailure marks an error as the controller's.
func controllerFailure(failure humane.Error) humane.Error {
	return humane.Wrap(ControllerError{Cause: failure}, "The UniFi controller did not do what was asked.",
		"Check that it answers, and that its API key may change the site.")
}

// systemText is the text of a system error, as the SDK passes it on.
type systemText string

// Error returns the text.
func (text systemText) Error() string { return string(text) }

// forSDK is an error as the SDK shows it: the person who runs the system sees
// its message, those of its causes and all of their advice.
func forSDK(failure humane.Error) error {
	if failure == nil {
		return nil
	}

	message, advice := flatten(failure)

	if _, fromController := errors.AsType[ControllerError](failure); fromController {
		return systemText(strings.Join(append([]string{message}, advice...), " "))
	}

	return sdk.NeedsUser(message, advice...)
}

// flatten joins the messages of an error's chain, and gathers the advice of
// every link, the innermost first.
func flatten(failure humane.Error) (string, []string) {
	messages := []string{sentence(failure.Error())}
	advice := failure.Advice()

	for cause := failure.Cause(); cause != nil; cause = errors.Unwrap(cause) {
		if _, marker := cause.(ControllerError); marker {
			continue
		}

		messages = append(messages, sentence(cause.Error()))

		if linked, isHumane := cause.(humane.Error); isHumane {
			advice = append(linked.Advice(), advice...)
		}
	}

	return strings.Join(messages, " "), advice
}

// sentence ends a text with a full stop where it has none.
func sentence(text string) string {
	text = strings.TrimSpace(text)
	if text == "" || strings.HasSuffix(text, ".") || strings.HasSuffix(text, "?") || strings.HasSuffix(text, "!") {
		return text
	}

	text = strings.ToUpper(text[:1]) + text[1:]

	return text + "."
}

// decodeSpec reads a spec into value, and refuses keys that value lacks.
func decodeSpec(spec json.RawMessage, value any, of string) humane.Error {
	if len(bytes.TrimSpace(spec)) == 0 {
		return nil
	}

	decoder := json.NewDecoder(bytes.NewReader(spec))
	decoder.DisallowUnknownFields()

	if decodeErr := decoder.Decode(value); decodeErr != nil {
		return humane.Wrap(decodeErr, fmt.Sprintf("The spec of %s can't be read.", of),
			"Compare it with the driver's schema in `docs/guides/buckle.md`.")
	}

	return nil
}
