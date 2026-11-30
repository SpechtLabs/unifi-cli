package sitemanager

import "fmt"

// StatusError reports that the Site Manager API answered a request with an
// HTTP status that is not a success. It is the cause of the humane error a
// Client returns, so callers can react to a specific status, for example by
// asking for a new API key on 401.
type StatusError struct {
	// StatusCode is the HTTP status code of the response.
	StatusCode int

	// Message is the error message the API put in the response body, empty
	// when the body carried none.
	Message string

	// TraceID is the API's trace identifier of the request, useful when
	// contacting Ubiquiti support.
	TraceID string
}

// Error implements error.
func (statusError StatusError) Error() string {
	if statusError.Message == "" {
		return fmt.Sprintf("The Site Manager API answered with HTTP status %d.", statusError.StatusCode)
	}

	return fmt.Sprintf("The Site Manager API answered with HTTP status %d: %s", statusError.StatusCode, statusError.Message)
}
