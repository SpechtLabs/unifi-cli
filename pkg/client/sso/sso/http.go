package sso

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// maxResponseBytes bounds how much of a response is read into memory.
const maxResponseBytes = 1 << 20

// reply is what the client keeps of an HTTP response.
type reply struct {
	// status is the HTTP status code.
	status int

	// body is the response body, bounded by maxResponseBytes.
	body []byte

	// cookie holds every cookie the response set, as a Cookie header value
	// ("name=value; other=value").
	cookie string

	// retryAfter is the Retry-After header.
	retryAfter string
}

// call describes one request to the UI account services.
type call struct {
	// method is the HTTP method.
	method string

	// target is the absolute URL.
	target string

	// cookie authenticates the request when it is not empty.
	cookie string

	// payload is sent as the JSON body when it is not nil.
	payload any

	// fromWebApp adds the Origin and Referer headers of the Site Manager
	// web app, whose backend the key endpoints are.
	fromWebApp bool
}

// postJSON sends payload as JSON and returns the reply whatever its status.
// A non-empty cookie authenticates the request.
func (client *Client) postJSON(ctx context.Context, target string, cookie string, payload any) (reply, humane.Error) {
	return client.send(ctx, call{method: http.MethodPost, target: target, cookie: cookie, payload: payload})
}

// send performs a call and returns the reply whatever its status. Only the
// path, the status and the duration are logged; bodies and headers hold
// secrets.
func (client *Client) send(ctx context.Context, sent call) (reply, humane.Error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	request, buildErr := client.newRequest(ctx, sent)
	if buildErr != nil {
		return reply{}, buildErr
	}

	startedAt := client.clock()

	response, sendErr := client.httpClient.Do(request)
	if sendErr != nil {
		client.logger.ErrorContext(ctx, "sso request failed", "path", request.URL.Path, "error", sendErr.Error())

		return reply{}, networkError(sendErr, request.URL.Host)
	}

	defer func() { _ = response.Body.Close() }()

	body, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if readErr != nil {
		return reply{}, networkError(readErr, request.URL.Host)
	}

	client.logger.DebugContext(ctx, "sso request", "path", request.URL.Path,
		"status", response.StatusCode, "duration", client.clock().Sub(startedAt).String())

	return reply{
		status:     response.StatusCode,
		body:       body,
		cookie:     cookieHeader(response.Cookies()),
		retryAfter: response.Header.Get("Retry-After"),
	}, nil
}

// newRequest builds the HTTP request of a call.
func (client *Client) newRequest(ctx context.Context, sent call) (*http.Request, humane.Error) {
	body := io.Reader(http.NoBody)

	if sent.payload != nil {
		encoded, encodeErr := json.Marshal(sent.payload)
		if encodeErr != nil {
			return nil, humane.Wrap(encodeErr, "The request could not be encoded as JSON.",
				"Report the problem at https://github.com/spechtlabs/unifi-cli/issues.",
			)
		}

		body = bytes.NewReader(encoded)
	}

	request, buildErr := http.NewRequestWithContext(ctx, sent.method, sent.target, body)
	if buildErr != nil {
		return nil, humane.New(fmt.Sprintf("The address %q is not a valid URL.", redactURL(sent.target)),
			"Check the SSO and cloud URLs of the active context in the unifi-cli configuration.",
		)
	}

	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", client.userAgent)

	if sent.payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	if sent.cookie != "" {
		request.Header.Set("Cookie", sent.cookie)
	}

	if sent.fromWebApp {
		request.Header.Set("Origin", WebAppOrigin)
		request.Header.Set("Referer", WebAppOrigin+"/")
	}

	return request, nil
}

// cookieHeader joins the cookies a response set into a Cookie header value.
// Every cookie is kept whatever its domain or path: which ones carry the
// session is not documented, and the key service on another ui.com host
// needs the ones scoped to ui.com (UBIC_AUTH at the time of writing).
func cookieHeader(cookies []*http.Cookie) string {
	pairs := make([]string, 0, len(cookies))

	for _, cookie := range cookies {
		if cookie.Name == "" || cookie.Value == "" {
			continue
		}

		pairs = append(pairs, cookie.Name+"="+cookie.Value)
	}

	return strings.Join(pairs, "; ")
}

// statusCause is the cause recorded for an unexpected HTTP status.
type statusCause int

// Error implements error.
func (status statusCause) Error() string {
	return fmt.Sprintf("the service answered with HTTP status %d", int(status))
}

// retryAfterText renders a Retry-After header, which is either a number of
// seconds or an HTTP date; a missing header becomes "a few minutes".
func retryAfterText(retryAfter string) string {
	retryAfter = strings.TrimSpace(retryAfter)
	if retryAfter == "" {
		return "a few minutes"
	}

	if seconds, parseErr := time.ParseDuration(retryAfter + "s"); parseErr == nil {
		return seconds.String()
	}

	return "until " + retryAfter
}

// redactURL drops everything but scheme, host and path from an address.
func redactURL(target string) string {
	parsed, parseErr := url.Parse(target)
	if parseErr != nil {
		return "(unparseable)"
	}

	return parsed.Scheme + "://" + parsed.Host + parsed.Path
}

// networkError maps a transport failure to a humane error.
func networkError(cause error, host string) humane.Error {
	var dnsError *net.DNSError

	switch {
	case errors.Is(cause, context.Canceled):
		return humane.Wrap(cause, fmt.Sprintf("The request to %q was canceled.", host),
			"Run the command again and let it finish.",
		)
	case errors.Is(cause, context.DeadlineExceeded) || isTimeout(cause):
		return humane.Wrap(cause, fmt.Sprintf("The service at %q did not answer within %s.", host, requestTimeout),
			"Check the internet connection and retry.",
			"Check https://status.ui.com for an ongoing incident.",
		)
	case isTLSError(cause):
		return humane.Wrap(cause, fmt.Sprintf("The TLS certificate of %q could not be verified.", host),
			"Check whether a corporate proxy or captive portal intercepts HTTPS traffic.",
			"Check that the system clock is correct, because certificates are only valid for a time window.",
		)
	case errors.As(cause, &dnsError):
		return humane.Wrap(cause, fmt.Sprintf("The host name %q could not be resolved.", host),
			"Check the internet connection and the DNS settings of this machine.",
		)
	default:
		return humane.Wrap(cause, fmt.Sprintf("The service at %q could not be reached.", host),
			"Check the internet connection and any proxy settings (HTTPS_PROXY).",
			"Check https://status.ui.com for an ongoing incident.",
		)
	}
}

// isTimeout reports whether a transport error is a timeout.
func isTimeout(cause error) bool {
	var netError net.Error

	return errors.As(cause, &netError) && netError.Timeout()
}

// isTLSError reports whether a transport error is a certificate problem.
func isTLSError(cause error) bool {
	var (
		verification *tls.CertificateVerificationError
		authority    x509.UnknownAuthorityError
		hostname     x509.HostnameError
		invalid      x509.CertificateInvalidError
	)

	return errors.As(cause, &verification) || errors.As(cause, &authority) ||
		errors.As(cause, &hostname) || errors.As(cause, &invalid)
}
