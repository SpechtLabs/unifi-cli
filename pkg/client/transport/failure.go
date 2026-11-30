package transport

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

// failedRequest is what the application log records about a request that
// did not succeed: enough to find it again, and nothing that could carry a
// secret. Headers, bodies, query strings and keys are never part of it.
type failedRequest struct {
	// service names the cloud service; empty for a controller.
	service string

	method string

	// path is the request path without its query string.
	path string

	// status is the HTTP status of the last attempt, zero when the server
	// was not reached.
	status int

	// attempts is how often the request was tried.
	attempts int

	duration time.Duration

	// message is the server's own explanation, already shortened.
	message string

	// cause is the failure when the server was not reached.
	cause error

	// missExpected says that the caller has a fallback for an endpoint the
	// server does not have.
	missExpected bool
}

// expectMissKey marks a context whose requests may miss.
type expectMissKey struct{}

// ExpectMiss marks the requests made with the returned context as ones
// whose endpoint the server may simply not have, because the caller falls
// back to another one. A 404 or 405 answer to such a request is still
// returned as an error, but it is logged at debug instead of as a failure:
// a controller that lacks an endpoint must not fill the log with warnings.
func ExpectMiss(ctx context.Context) context.Context {
	return context.WithValue(ctx, expectMissKey{}, true)
}

// missExpected reports whether ctx was marked with ExpectMiss.
func missExpected(ctx context.Context) bool {
	expected, _ := ctx.Value(expectMissKey{}).(bool)

	return expected
}

// failureMessage is the message of the line a failed request leaves in the
// log.
const failureMessage = "request failed"

// record returns the level and the attributes of the one line a failed
// request leaves at the default log level: an error when the server failed
// or could not be reached, a warning when it refused the request. A request
// the caller canceled is no failure of the server and stays at debug.
func (failed failedRequest) record() (slog.Level, []any) {
	level := slog.LevelWarn

	switch {
	case failed.missExpected && (failed.status == http.StatusNotFound || failed.status == http.StatusMethodNotAllowed):
		level = slog.LevelDebug
	case failed.cause != nil && errors.Is(failed.cause, context.Canceled):
		level = slog.LevelDebug
	case failed.status == 0 || failed.status >= http.StatusInternalServerError:
		level = slog.LevelError
	}

	attributes := []any{
		"method", failed.method,
		"path", failed.path,
		"status", failed.status,
		"duration", failed.duration.String(),
		"attempts", failed.attempts,
	}

	if failed.service != "" {
		attributes = append(attributes, "service", failed.service)
	}

	if failed.message != "" {
		attributes = append(attributes, "message", failed.message)
	}

	if failed.cause != nil {
		attributes = append(attributes, "error", withoutURL(failed.cause).Error())
	}

	return level, attributes
}

// withoutURL drops the request URL the HTTP client prefixes its errors
// with: the URL carries the query string, which stays out of the log.
func withoutURL(cause error) error {
	var urlError *url.Error
	if errors.As(cause, &urlError) && urlError.Err != nil {
		return urlError.Err
	}

	return cause
}
