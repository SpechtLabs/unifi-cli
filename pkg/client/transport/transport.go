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
	"fmt"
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

// maxResponseBytes caps how much of a response body is read by default.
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
	cache        *responseCache
	limiter      *limiter

	maxResponseBytes int64
}

// New returns a client for the API rooted at baseURL. Construction never
// fails; a broken TLS configuration surfaces on the first request.
func New(baseURL string, setters ...Option) *Client {
	resolved := resolve(setters)

	httpClient, buildErr := buildHTTPClient(resolved)
	// An injected client gets the same redirect policy as a built one.
	if resolved.httpClient != nil {
		httpClient = sameOriginOnly(httpClient)
	}

	var cache *responseCache
	if resolved.cacheTTL > 0 {
		cache = newResponseCache(resolved.cacheTTL, resolved.clock)
	}

	return &Client{
		maxResponseBytes: resolved.maxResponseBytes,
		cache:            cache,
		limiter:          newLimiter(resolved.maxConcurrency),
		baseURL:          strings.TrimRight(baseURL, "/"),
		apiKey:           resolved.apiKey,
		headers:          resolved.headers,
		cookie:           resolved.cookie,
		httpClient:       httpClient,
		buildErr:         buildErr,
		logger:           resolved.logger,
		userAgent:        resolved.userAgent,
		timeout:          resolved.timeout,
		retryBackoff:     resolved.retryBackoff,
		clock:            resolved.clock,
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
//
// A GET is a read: it is retried on 429, 502, 503, 504 and dropped
// connections, and with WithCacheTTL its response is shared and reused.
// Every other method is a write: it is retried only on 429, which says the
// server did not act on it, and its success forgets the cached responses.
func (client *Client) Do(ctx context.Context, method, path string, query url.Values, body, out any) humane.Error {
	return client.run(ctx, attemptRequest{method: method, path: path, query: query, read: method == http.MethodGet}, body, out)
}

// Query is Do for requests that only read although they are not a GET, such
// as a POST that carries a search in its body. They are retried, shared and
// reused like a GET and do not forget the cached responses.
func (client *Client) Query(ctx context.Context, method, path string, query url.Values, body, out any) humane.Error {
	return client.run(ctx, attemptRequest{method: method, path: path, query: query, read: true}, body, out)
}

// Invalidate forgets every cached response, so the next read is fresh. Use
// it before a read whose result is written back.
func (client *Client) Invalidate() {
	if client.cache != nil {
		client.cache.invalidate()
	}
}

// MaxConcurrency returns how many requests the client currently allows in
// flight. It is lower than configured after the server rate limited it.
func (client *Client) MaxConcurrency() int {
	return client.limiter.bound()
}

func (client *Client) run(ctx context.Context, request attemptRequest, body, out any) humane.Error {
	if client.buildErr != nil {
		return client.buildErr
	}

	payload, encodeErr := encodeBody(body)
	if encodeErr != nil {
		return encodeErr
	}

	request.payload = payload

	var (
		response []byte
		err      humane.Error
	)

	switch {
	case !request.read:
		response, err = client.send(ctx, request)
		if err == nil {
			client.Invalidate()
		}
	case client.cache == nil:
		response, err = client.send(ctx, request)
	default:
		response, err = client.cache.fetch(ctx, request.key(), func() ([]byte, humane.Error) { return client.send(ctx, request) })
	}

	if err != nil {
		return err
	}

	return decodeBody(response, out)
}

// send performs a request with its retries and leaves one line in the log
// when it fails for good.
func (client *Client) send(ctx context.Context, request attemptRequest) ([]byte, humane.Error) {
	started := client.clock()

	body, last, attempts := client.try(ctx, request)
	if last.err == nil {
		return body, nil
	}

	level, attributes := failedRequest{
		method: request.method, path: request.path, status: last.status, attempts: attempts,
		duration: client.clock().Sub(started), message: last.message, cause: last.cause,
		missExpected: missExpected(ctx),
	}.record()
	client.logger.Log(ctx, level, failureMessage, attributes...)

	return nil, last.err
}

// try performs the attempts of a request. It returns the response body, or
// the result of the last attempt, and how many attempts were made.
func (client *Client) try(ctx context.Context, request attemptRequest) ([]byte, attemptResult, int) {
	for attempt := 1; ; attempt++ {
		if !client.limiter.acquire(ctx) {
			return nil, attemptResult{err: transportProblem(ctx.Err(), client.baseURL), cause: ctx.Err()}, attempt - 1
		}

		result := client.attempt(ctx, request)
		client.limiter.release()

		if result.err == nil {
			return result.body, attemptResult{}, attempt
		}

		if result.status == http.StatusTooManyRequests {
			client.throttled(ctx, request)
		}

		if attempt == MaxAttempts || !result.retry(request.read) {
			return nil, result, attempt
		}

		if pauseErr := client.pause(ctx, request, attempt, result); pauseErr != nil {
			result.err = pauseErr

			return nil, result, attempt
		}
	}
}

// pause waits before the next attempt. It returns an error when the wait
// the server asks for is too long to sit out, or ctx ends during the wait.
func (client *Client) pause(ctx context.Context, request attemptRequest, attempt int, result attemptResult) humane.Error {
	wait := client.backoff(attempt, result.retryAfter)
	if wait > MaxRetryAfter {
		return humane.Wrap(result.err, "The controller asks to wait "+wait.Round(time.Second).String()+" before the next request.",
			"Run the command again after that time.",
			"Reduce how often scripts call the CLI against this controller.")
	}

	// Retries are detail; what reaches the default log level is the one
	// line of a request that failed for good.
	client.logger.DebugContext(ctx, "retrying request",
		"method", request.method, "path", request.path, "attempt", attempt, "wait", wait.String(), "status", result.status)

	if !sleep(ctx, wait) {
		return transportProblem(ctx.Err(), client.baseURL)
	}

	return nil
}

// throttled reacts to a rate limit: the client sends fewer requests at once
// from now on, and says so once per step down.
func (client *Client) throttled(ctx context.Context, request attemptRequest) {
	if limit, lowered := client.limiter.throttle(); lowered {
		client.logger.InfoContext(ctx, "the controller is rate limiting requests, sending fewer at once",
			"path", request.path, "concurrency", limit)
	}
}

type attemptRequest struct {
	method  string
	path    string
	query   url.Values
	payload []byte
	read    bool
}

// key identifies requests that are identical for the response cache.
func (request attemptRequest) key() string {
	return request.method + " " + request.path + "?" + request.query.Encode() + " " + string(request.payload)
}

type attemptResult struct {
	body       []byte
	err        humane.Error
	status     int
	retryable  bool
	retryAfter time.Duration

	// message is the server's explanation of a failed response, and cause
	// the failure to reach the server at all; both are for the log.
	message string
	cause   error
}

// retry reports whether another attempt makes sense. A rate limited request
// was not acted on, so any request may be repeated; other failures are only
// safe to repeat for reads.
func (result attemptResult) retry(read bool) bool {
	return result.status == http.StatusTooManyRequests || (read && result.retryable)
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
		client.logger.DebugContext(ctx, "attempt failed",
			"method", request.method, "path", request.path, "duration", client.clock().Sub(started).String(), "error", doErr.Error())

		return attemptResult{err: transportProblem(doErr, client.baseURL), retryable: isConnectionDrop(doErr), cause: doErr}
	}
	defer response.Body.Close() //nolint:errcheck // nothing useful to do when closing a response body fails

	// One byte more than the cap tells a response of exactly the cap from
	// one that was cut off.
	responseBody, readErr := io.ReadAll(io.LimitReader(response.Body, client.maxResponseBytes+1))

	client.logger.DebugContext(ctx, "request",
		"method", request.method, "path", request.path, "status", response.StatusCode, "duration", client.clock().Sub(started).String())

	if readErr != nil {
		return attemptResult{err: transportProblem(readErr, client.baseURL), retryable: isConnectionDrop(readErr), cause: readErr}
	}

	if int64(len(responseBody)) > client.maxResponseBytes {
		tooLarge := &TooLargeError{Limit: client.maxResponseBytes}

		return attemptResult{err: humane.Wrap(tooLarge, fmt.Sprintf("The answer to %s %q is too large to read.", request.method, request.path),
			"Narrow the request, for example with a smaller limit or a shorter time range.",
			"Report this as a bug if the command offers no way to narrow it.")}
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
		status:     response.StatusCode,
		message:    statusError.Message,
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

// backoff returns the wait before the next attempt: exactly what the server
// asked for, else 500 ms, 1 s, 2 s spread by a little jitter.
func (client *Client) backoff(attempt int, retryAfter time.Duration) time.Duration {
	return retryWait(client.retryBackoff, attempt, retryAfter)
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
		if !json.Valid(body) {
			return notJSON(invalidJSONError{})
		}

		*raw = append((*raw)[:0], body...)

		return nil
	}

	if unmarshalErr := json.Unmarshal(body, out); unmarshalErr != nil {
		return notJSON(unmarshalErr)
	}

	return nil
}

// invalidJSONError is the cause of a response that is no JSON at all.
type invalidJSONError struct{}

// Error implements error.
func (invalidJSONError) Error() string {
	return "the response body is not valid JSON"
}

// notJSON explains a response that is not what an API would send, typically
// an HTML page answered with status 200.
func notJSON(cause error) humane.Error {
	return humane.Wrap(cause, "The controller's answer is not the JSON this version of unifi-cli expects.",
		"Check that the context's address points at the UniFi Network application and not at a login page or another service.",
		"Update unifi-cli; the controller may be newer than this version understands.")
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
