// Package transport is the HTTP plumbing shared by every API client of
// unifi-cli: authentication headers, TLS setup, JSON encoding, bounded
// retries, request logging and the mapping of failures to humane errors.
//
//	transport.go  the Client and its request loop
//	options.go    functional options and defaults
//	errors.go     StatusError and the humane error mapping
//	tls.go        construction of the HTTP client
package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// maxResponseBytes caps how much of a response body is read.
const maxResponseBytes = 64 << 20

// Client sends JSON requests to one API root.
type Client struct {
	baseURL      string
	apiKey       string
	headers      map[string]string
	cookie       string
	httpClient   *http.Client
	buildErr     humane.Error
	logger       *slog.Logger
	userAgent    string
	timeout      time.Duration
	retryBackoff time.Duration
	clock        func() time.Time
}

// New returns a client for the API rooted at baseURL. Construction never
// fails; a broken TLS configuration surfaces on the first request.
func New(baseURL string, setters ...Option) *Client {
	resolved := resolve(setters)

	httpClient, buildErr := buildHTTPClient(resolved)

	return &Client{
		baseURL:      strings.TrimRight(baseURL, "/"),
		apiKey:       resolved.apiKey,
		headers:      resolved.headers,
		cookie:       resolved.cookie,
		httpClient:   httpClient,
		buildErr:     buildErr,
		logger:       resolved.logger,
		userAgent:    resolved.userAgent,
		timeout:      resolved.timeout,
		retryBackoff: resolved.retryBackoff,
		clock:        resolved.clock,
	}
}

// BaseURL returns the API root without a trailing slash.
func (client *Client) BaseURL() string {
	return client.baseURL
}

// Do sends one request and decodes the JSON response into out.
//
// path is appended to the base URL. A non-nil body is sent as JSON. out may
// be nil to discard the response; a *json.RawMessage receives it verbatim.
// GET requests are retried on 429, 502, 503, 504 and dropped connections.
func (client *Client) Do(ctx context.Context, method, path string, query url.Values, body, out any) humane.Error {
	if client.buildErr != nil {
		return client.buildErr
	}

	payload, encodeErr := encodeBody(body)
	if encodeErr != nil {
		return encodeErr
	}

	request := attemptRequest{method: method, path: path, query: query, payload: payload}

	var lastErr humane.Error

	for attempt := 1; attempt <= MaxAttempts; attempt++ {
		result := client.attempt(ctx, request)
		if result.err == nil {
			return decodeBody(result.body, out)
		}

		lastErr = result.err
		if !result.retryable || method != http.MethodGet || attempt == MaxAttempts {
			break
		}

		wait := client.backoff(attempt, result.retryAfter)
		client.logger.WarnContext(ctx, "retrying request",
			"method", method, "path", path, "attempt", attempt, "wait", wait.String(), "error", result.err.Error())

		if !sleep(ctx, wait) {
			return transportProblem(ctx.Err(), client.baseURL)
		}
	}

	return lastErr
}

type attemptRequest struct {
	method  string
	path    string
	query   url.Values
	payload []byte
}

type attemptResult struct {
	body       []byte
	err        humane.Error
	retryable  bool
	retryAfter time.Duration
}

// attempt performs one HTTP exchange.
func (client *Client) attempt(ctx context.Context, request attemptRequest) attemptResult {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	httpRequest, buildErr := client.newRequest(ctx, request)
	if buildErr != nil {
		return attemptResult{err: buildErr}
	}

	started := client.clock()

	response, doErr := client.httpClient.Do(httpRequest)
	if doErr != nil {
		client.logger.DebugContext(ctx, "request failed",
			"method", request.method, "path", request.path, "duration", client.clock().Sub(started).String(), "error", doErr.Error())

		return attemptResult{err: transportProblem(doErr, client.baseURL), retryable: isConnectionDrop(doErr)}
	}
	defer response.Body.Close() //nolint:errcheck // nothing useful to do when closing a response body fails

	responseBody, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))

	client.logger.DebugContext(ctx, "request",
		"method", request.method, "path", request.path, "status", response.StatusCode, "duration", client.clock().Sub(started).String())

	if readErr != nil {
		return attemptResult{err: transportProblem(readErr, client.baseURL), retryable: isConnectionDrop(readErr)}
	}

	if response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices {
		return attemptResult{body: responseBody}
	}

	statusError := &StatusError{
		StatusCode: response.StatusCode,
		Method:     request.method,
		Path:       request.path,
		Message:    serverMessage(responseBody),
	}

	return attemptResult{
		err:        statusError.problem(),
		retryable:  isRetryableStatus(response.StatusCode),
		retryAfter: parseRetryAfter(response.Header.Get("Retry-After"), client.clock()),
	}
}

func (client *Client) newRequest(ctx context.Context, request attemptRequest) (*http.Request, humane.Error) {
	target := client.baseURL + "/" + strings.TrimLeft(request.path, "/")
	if len(request.query) > 0 {
		target += "?" + request.query.Encode()
	}

	var reader io.Reader
	if request.payload != nil {
		reader = bytes.NewReader(request.payload)
	}

	httpRequest, requestErr := http.NewRequestWithContext(ctx, request.method, target, reader)
	if requestErr != nil {
		return nil, humane.Wrap(requestErr, "The request URL is invalid.",
			"Check the controller address with `unifi ctx get`; it must be a full URL such as `https://192.168.1.1`.")
	}

	for name, value := range client.headers {
		httpRequest.Header.Set(name, value)
	}

	httpRequest.Header.Set("Accept", "application/json")
	httpRequest.Header.Set("User-Agent", client.userAgent)

	if request.payload != nil {
		httpRequest.Header.Set("Content-Type", "application/json")
	}

	// UniFi APIs read the API key from the X-API-KEY header.
	if client.apiKey != "" {
		httpRequest.Header.Set("X-API-KEY", client.apiKey)
	}

	if client.cookie != "" {
		httpRequest.Header.Set("Cookie", client.cookie)
	}

	return httpRequest, nil
}

// backoff returns the wait before the next attempt.
func (client *Client) backoff(attempt int, retryAfter time.Duration) time.Duration {
	wait := client.retryBackoff << (attempt - 1)
	if retryAfter > 0 {
		wait = retryAfter
	}

	return min(wait, MaxRetryBackoff)
}

func encodeBody(body any) ([]byte, humane.Error) {
	if body == nil {
		return nil, nil
	}

	payload, marshalErr := json.Marshal(body)
	if marshalErr != nil {
		return nil, humane.Wrap(marshalErr, "The request body cannot be encoded as JSON.",
			"Check the manifest for values JSON cannot represent, such as NaN.",
			"Report this as a bug if the input was valid.")
	}

	return payload, nil
}

func decodeBody(body []byte, out any) humane.Error {
	if out == nil || len(bytes.TrimSpace(body)) == 0 {
		return nil
	}

	if raw, isRaw := out.(*json.RawMessage); isRaw {
		*raw = append((*raw)[:0], body...)

		return nil
	}

	if unmarshalErr := json.Unmarshal(body, out); unmarshalErr != nil {
		return humane.Wrap(unmarshalErr, "The controller's answer is not the JSON this version of unifi-cli expects.",
			"Check that the context's address points at the UniFi Network application and not at a login page or another service.",
			"Update unifi-cli; the controller may be newer than this version understands.")
	}

	return nil
}

func isRetryableStatus(statusCode int) bool {
	switch statusCode {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// isConnectionDrop reports whether the connection broke mid-flight, which is
// safe to retry for idempotent requests.
func isConnectionDrop(err error) bool {
	return errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

// parseRetryAfter reads a Retry-After header given in seconds or as a date
// relative to now.
func parseRetryAfter(value string, now time.Time) time.Duration {
	if value == "" {
		return 0
	}

	if seconds, parseErr := strconv.Atoi(value); parseErr == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}

	if when, parseErr := http.ParseTime(value); parseErr == nil {
		return max(when.Sub(now), 0)
	}

	return 0
}

// sleep waits for the duration and reports false when ctx ended first.
func sleep(ctx context.Context, wait time.Duration) bool {
	sleepCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()

	<-sleepCtx.Done()

	return ctx.Err() == nil
}
