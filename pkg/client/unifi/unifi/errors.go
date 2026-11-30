package unifi

import (
	"errors"
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

const legacyErrorPrefix = "api.err."

// LegacyError is a failure the controller's internal API reported in its
// response envelope, such as "api.err.NameDuplicated".
type LegacyError struct {
	// Code is the controller's error code including the "api.err." prefix.
	Code string
}

// Error implements error.
func (legacyError *LegacyError) Error() string {
	return "the controller says: " + transport.PlainMessage(legacyError.Code)
}

// explainLegacy adds the meaning of an internal API error code to a failed
// request, when the response carried one.
func explainLegacy(err humane.Error) humane.Error {
	var statusError *transport.StatusError
	if !errors.As(err, &statusError) || !strings.HasPrefix(statusError.Message, legacyErrorPrefix) {
		return err
	}

	return legacyProblem(statusError.Message, err)
}

// legacyProblem maps an internal API error code to a humane error.
func legacyProblem(code string, cause error) humane.Error {
	if cause == nil {
		cause = &LegacyError{Code: code}
	}

	switch strings.TrimPrefix(code, legacyErrorPrefix) {
	case "NameDuplicated":
		return humane.Wrap(cause, "The controller already has an object with this name.",
			"Pick a different name, or update the existing object instead of creating a new one.")
	case "NoPermission", "LoginRequired":
		return humane.Wrap(cause, "The API key is not allowed to do this.",
			"Use an API key that belongs to an administrator with write access to the site.",
			"Run `unifi login` to switch to a different API key.")
	case "NoSiteContext", "InvalidSite":
		return humane.Wrap(cause, "The controller does not know this site.",
			"Run `unifi sites get` to see the sites the API key can access.")
	case "UnknownDevice":
		return humane.Wrap(cause, "The controller does not know this device.",
			"Run `unifi devices get` to check that the device still exists on the site.")
	case "UnknownUser", "UnknownStation":
		return humane.Wrap(cause, "The controller does not know this client.",
			"Run `unifi clients get` to check that the client still exists on the site.")
	case "InvalidPortIdx", "PortPoeNotSupported":
		return humane.Wrap(cause, "The device rejected the port operation.",
			"Run `unifi ports get <device>` to check the port number and whether the port supplies PoE.")
	case "InvalidObject", "InvalidPayload", "InvalidArgs":
		return humane.Wrap(cause, "The controller rejected the object as invalid.",
			"Compare the manifest with one exported from the controller using `unifi export`.",
			"Check that every required field is set and referenced objects exist.")
	case "ObjectNotFound", "IdInvalid":
		return humane.Wrap(cause, "The controller cannot find the object.",
			"List the objects again; it may have been deleted or its identifier changed.")
	default:
		return humane.Wrap(cause, fmt.Sprintf("The controller rejected the request: %s.", transport.PlainMessage(code)),
			"Check the values you sent; the code names the field or rule that failed.",
			"Try the same change in the controller's web interface to see its full explanation.")
	}
}

// PartialResultError reports that a listing of full objects is incomplete:
// the list was read, but the complete configuration of some objects was
// not. ListResources fails with it instead of passing summaries off as
// complete objects.
type PartialResultError struct {
	// Kind is the kind that was listed.
	Kind api.Kind

	// FailedIDs holds the identifiers of the objects that could not be read
	// completely, sorted.
	FailedIDs []string

	// Total is the number of objects the list named.
	Total int
}

// Error implements error.
func (partial *PartialResultError) Error() string {
	return fmt.Sprintf("%d of %d %s objects could not be read completely: %s",
		len(partial.FailedIDs), partial.Total, partial.Kind, strings.Join(partial.FailedIDs, ", "))
}
