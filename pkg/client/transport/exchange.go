package transport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// Exchanger sends raw HTTP requests to a cloud service of Ubiquiti and hands
// back the answer whatever its status. It is the plumbing of the clients
// that cannot use Client: they speak to more than one host, need the
// response's cookies, or map statuses to their own errors.
//
// An Exchanger bounds every attempt with a timeout, retries idempotent
// requests like Client retries reads, never follows a redirect to another
// origin, logs every exchange without headers or bodies, and maps failures
// to reach the service to humane errors.
type Exchanger struct {
	service      string
	httpClient   *http.Client
	buildErr     humane.Error
	logger       *slog.Logger
	userAgent    string
	timeout      time.Duration
	retryBackoff time.Duration
	clock        func() time.Time
	maxBytes     int64
}

// Exchange is one request to a cloud service.
type Exchange struct {
	// Method is the HTTP method.
	Method string

	// URL is the absolute address of the request.
	URL string

	// Header holds the request headers, including the credentials. The
	// Exchanger adds User-Agent, and Content-Type when Body is set.
	Header http.Header

	// Body is the JSON body; nil sends none.
	Body []byte

	// Idempotent says that repeating the request is harmless. Only then is
	// it retried on 429, 502, 503, 504 and dropped connections. A request
	// that is not idempotent, such as a sign-in, is sent exactly once.
	Idempotent bool
}

// Reply is the answer to an Exchange.
type Reply struct {
	// StatusCode is the HTTP status code.
	StatusCode int

	// Header holds the response headers.
	Header http.Header

	// Body is the response body.
	Body []byte

	// Cookies holds the cookies the response set.
	Cookies []*http.Cookie
}

// NewExchanger returns an Exchanger for the named service, for example
// "Site Manager API"; the name appears in its errors and log lines. It
// honors WithHTTPClient, the TLS options, WithLogger, WithUserAgent,
// WithTimeout, WithRetryBackoff, WithMaxResponseBytes and WithClock. Construction never fails; a
// broken TLS configuration surfaces on the first request.
//
// An injected HTTP client is copied, so that the redirect policy can be
// enforced without changing the caller's client.
func NewExchanger(service string, setters ...Option) *Exchanger {
	resolved := resolve(setters)

	httpClient, buildErr := buildHTTPClient(resolved)
	if httpClient != nil {
		httpClient = sameOriginOnly(httpClient)
	}

	return &Exchanger{
		service:      service,
		httpClient:   httpClient,
		buildErr:     buildErr,
		logger:       resolved.logger,
		userAgent:    resolved.userAgent,
		timeout:      resolved.timeout,
		retryBackoff: resolved.retryBackoff,
		clock:        resolved.clock,
		maxBytes:     resolved.maxResponseBytes,
	}
}

// Send performs an exchange with its retries. A response of any status is a
// Reply; an error means that the service could not be reached or redirected
// to another origin (the cause is then a *RedirectError), or answered with
// more than WithMaxResponseBytes allows (a *TooLargeError).
func (exchanger *Exchanger) Send(ctx context.Context, exchange Exchange) (Reply, humane.Error) {
	if exchanger.buildErr != nil {
		return Reply{}, exchanger.buildErr
	}

	started := exchanger.clock()

	reply, err, attempts := exchanger.try(ctx, exchange)
	if err != nil || reply.StatusCode >= http.StatusBadRequest {
		failed := failedRequest{
			service: exchanger.service, method: exchange.Method, path: requestPath(exchange.URL),
			status: reply.StatusCode, attempts: attempts, duration: exchanger.clock().Sub(started),
		}

		if err != nil {
			failed.cause = err.Cause()
		} else {
			failed.message = serverMessage(reply.Body)
		}

		level, attributes := failed.record()
		exchanger.logger.Log(ctx, level, failureMessage, attributes...)
	}

	return reply, err
}

// try performs the attempts of an exchange and returns the last reply, the
// last error and how many attempts were made.
func (exchanger *Exchanger) try(ctx context.Context, exchange Exchange) (Reply, humane.Error, int) {
	for attempt := 1; ; attempt++ {
		result := exchanger.attempt(ctx, exchange)
		reply := result.reply

		if !exchange.Idempotent || !result.retryable || attempt == MaxAttempts {
			return reply, result.err, attempt
		}

		wait := retryWait(exchanger.retryBackoff, attempt, parseRetryAfter(reply.Header.Get("Retry-After"), exchanger.clock()))
		if wait > MaxRetryAfter {
			return reply, result.err, attempt
		}

		exchanger.logger.DebugContext(ctx, "retrying request", "service", exchanger.service,
			"method", exchange.Method, "path", requestPath(exchange.URL), "attempt", attempt, "wait", wait.String(), "status", reply.StatusCode)

		if !sleep(ctx, wait) {
			return Reply{}, exchanger.problem(ctx.Err(), exchange.URL), attempt
		}
	}
}

// exchangeResult is the outcome of one attempt.
type exchangeResult struct {
	reply Reply
	err   humane.Error

	// retryable says whether repeating the attempt could help.
	retryable bool
}

// attempt performs one HTTP exchange.
func (exchanger *Exchanger) attempt(ctx context.Context, exchange Exchange) exchangeResult {
	ctx, cancel := context.WithTimeout(ctx, exchanger.timeout)
	defer cancel()

	request, buildErr := exchanger.newRequest(ctx, exchange)
	if buildErr != nil {
		return exchangeResult{err: buildErr}
	}

	started := exchanger.clock()

	response, doErr := exchanger.httpClient.Do(request)
	if doErr != nil {
		exchanger.logger.DebugContext(ctx, "attempt failed", "service", exchanger.service,
			"method", exchange.Method, "path", request.URL.Path, "duration", exchanger.clock().Sub(started).String(), "error", doErr.Error())

		return exchangeResult{err: exchanger.problem(doErr, exchange.URL), retryable: isConnectionDrop(doErr)}
	}
	defer response.Body.Close() //nolint:errcheck // nothing useful to do when closing a response body fails

	body, readErr := io.ReadAll(io.LimitReader(response.Body, exchanger.maxBytes+1))

	exchanger.logger.DebugContext(ctx, "request", "service", exchanger.service, "method", exchange.Method, "path", request.URL.Path,
		"status", response.StatusCode, "duration", exchanger.clock().Sub(started).String(), "bytes", len(body))

	if readErr != nil {
		return exchangeResult{err: exchanger.problem(readErr, exchange.URL), retryable: isConnectionDrop(readErr)}
	}

	if int64(len(body)) > exchanger.maxBytes {
		return exchangeResult{err: exchanger.problem(&TooLargeError{Limit: exchanger.maxBytes}, exchange.URL)}
	}

	reply := Reply{StatusCode: response.StatusCode, Header: response.Header, Body: body, Cookies: response.Cookies()}

	return exchangeResult{reply: reply, retryable: isRetryableStatus(response.StatusCode)}
}

// newRequest builds the HTTP request of an exchange.
func (exchanger *Exchanger) newRequest(ctx context.Context, exchange Exchange) (*http.Request, humane.Error) {
	var reader io.Reader
	if exchange.Body != nil {
		reader = bytes.NewReader(exchange.Body)
	}

	request, requestErr := http.NewRequestWithContext(ctx, exchange.Method, exchange.URL, reader)
	if requestErr != nil {
		// The cause is left out: it quotes the whole URL.
		return nil, humane.New(fmt.Sprintf("The address of the %s is not a valid URL.", exchanger.service),
			"Check the cloud address of the context with `unifi ctx get`; it must be a full URL such as `https://api.ui.com`.")
	}

	for name, values := range exchange.Header {
		request.Header[name] = append([]string(nil), values...)
	}

	request.Header.Set("User-Agent", exchanger.userAgent)

	if exchange.Body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	return request, nil
}

// problem maps a failure to reach the service to a humane error.
func (exchanger *Exchanger) problem(err error, target string) humane.Error {
	var (
		redirectError *RedirectError
		tooLarge      *TooLargeError
		dnsError      *net.DNSError
	)

	at := requestOrigin(target)

	switch {
	case errors.As(err, &redirectError) && redirectError.Loop:
		return humane.Wrap(redirectError, fmt.Sprintf("The %s at %q keeps redirecting the request.", exchanger.service, at),
			"Check the cloud address of the context with `unifi ctx get`; it must be the service's own URL.",
			"Check whether a corporate proxy or captive portal intercepts the connection.")
	case errors.As(err, &tooLarge):
		return humane.Wrap(tooLarge, fmt.Sprintf("The %s answered with more data than unifi-cli is willing to read.", exchanger.service),
			"Check that the cloud address of the context points at the service and not at something else.",
			"Report the problem at https://github.com/spechtlabs/unifi-cli/issues if the address is right.")
	case errors.As(err, &redirectError):
		return humane.Wrap(redirectError, fmt.Sprintf("The %s redirected the request to another origin, %q, and unifi-cli did not follow.", exchanger.service, redirectError.To),
			"The API key or session is only ever sent to the address it was configured for.",
			"Check the cloud address of the context with `unifi ctx get`; it must be the service's own URL.",
			"Check whether a corporate proxy or captive portal intercepts the connection.")
	case errors.Is(err, context.Canceled):
		return humane.Wrap(err, fmt.Sprintf("The request to the %s was canceled.", exchanger.service),
			"Run the command again and let it finish.")
	case isTimeout(err):
		return humane.Wrap(err, fmt.Sprintf("The %s at %q did not answer within %s.", exchanger.service, at, exchanger.timeout),
			"Check the internet connection and retry.",
			"Check https://status.ui.com for an ongoing incident.")
	case isCertificateError(err):
		return humane.Wrap(err, fmt.Sprintf("The TLS certificate of %q could not be verified.", at),
			"Check whether a corporate proxy or captive portal intercepts HTTPS traffic.",
			"Check that the system clock is correct, because certificates are only valid for a time window.")
	case errors.As(err, &dnsError):
		return humane.Wrap(err, fmt.Sprintf("The host name of %q could not be resolved.", at),
			"Check the internet connection and the DNS settings of this machine.")
	default:
		return humane.Wrap(err, fmt.Sprintf("The %s at %q could not be reached.", exchanger.service, at),
			"Check the internet connection and any proxy settings (HTTPS_PROXY).",
			"Check https://status.ui.com for an ongoing incident.")
	}
}

// RetryAfterText renders a Retry-After header for advice: "42s" for a number
// of seconds, "until <date>" for an HTTP date, and "" for no header.
func RetryAfterText(header string) string {
	header = strings.TrimSpace(header)
	if header == "" {
		return ""
	}

	if seconds, parseErr := time.ParseDuration(header + "s"); parseErr == nil {
		return seconds.String()
	}

	return "until " + header
}

// sameOriginOnly returns a copy of httpClient that applies
// sameOriginRedirects before the client's own redirect policy, so that
// credentials never leave the origin whoever built the client. The caller's
// client is not changed.
func sameOriginOnly(httpClient *http.Client) *http.Client {
	guarded := *httpClient
	inner := httpClient.CheckRedirect

	guarded.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if refused := sameOriginRedirects(request, via); refused != nil {
			return refused
		}

		if inner != nil {
			return inner(request, via)
		}

		return nil
	}

	return &guarded
}

// requestOrigin returns scheme and host of an address for an error message,
// without the path, the query or user information.
func requestOrigin(target string) string {
	parsed, parseErr := url.Parse(target)
	if parseErr != nil {
		return "(unparseable)"
	}

	return parsed.Scheme + "://" + parsed.Host
}

// requestPath returns the path of an address for a log line.
func requestPath(target string) string {
	parsed, parseErr := url.Parse(target)
	if parseErr != nil {
		return ""
	}

	return parsed.Path
}

// retryWait returns the wait before the next attempt: exactly what the
// server asked for, else the backoff doubled per attempt and spread by a
// little jitter.
func retryWait(backoff time.Duration, attempt int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		return retryAfter
	}

	wait := min(backoff<<(attempt-1), MaxRetryBackoff)
	spread := 1 - RetryJitter + 2*RetryJitter*rand.Float64() //nolint:gosec // jitter needs no cryptographic randomness

	return time.Duration(float64(wait) * spread)
}
