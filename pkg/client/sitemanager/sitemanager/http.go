package sitemanager

import (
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

	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
)

const (
	// authHeader names the request header that authenticates a call.
	authHeader = "X-API-KEY"

	// maxResponseBytes bounds how much of a response is read into memory.
	maxResponseBytes = 32 << 20

	// keysHelp tells where API keys are managed.
	keysHelp = "Create a key at https://unifi.ui.com under Settings → API Keys (Control Plane → Integrations) and run `unifi login --api-key`."
)

// errorBody is the error envelope of the Site Manager API.
type errorBody struct {
	Message string `json:"message"`
	TraceID string `json:"traceId"`
}

// getJSON sends an authenticated GET request and decodes the JSON response
// into target.
func (client *Client) getJSON(ctx context.Context, path string, query url.Values, target any) humane.Error {
	if client.apiKey == "" {
		return humane.New("No Site Manager API key is configured.",
			"Run `unifi login` to store an API key, or set the UNIFI_API_KEY environment variable.",
			keysHelp,
		)
	}

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	request, requestErr := client.newRequest(ctx, path, query)
	if requestErr != nil {
		return requestErr
	}

	startedAt := client.clock()

	response, sendErr := client.httpClient.Do(request)
	if sendErr != nil {
		client.logger.ErrorContext(ctx, "site manager request failed", "method", request.Method, "path", path, "error", sendErr.Error())

		return networkError(sendErr, client.baseURL)
	}

	defer func() { _ = response.Body.Close() }()

	body, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))

	client.logger.DebugContext(ctx, "site manager request", "method", request.Method, "path", path,
		"status", response.StatusCode, "duration", client.clock().Sub(startedAt).String(), "bytes", len(body))

	if readErr != nil {
		return networkError(readErr, client.baseURL)
	}

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return statusError(response, body)
	}

	return decode(body, path, target)
}

// newRequest builds an authenticated GET request.
func (client *Client) newRequest(ctx context.Context, path string, query url.Values) (*http.Request, humane.Error) {
	target := client.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}

	request, buildErr := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if buildErr != nil {
		return nil, humane.Wrap(buildErr, fmt.Sprintf("The Site Manager API address %q is not a valid URL.", client.baseURL),
			"Check the cloud URL of the active context in the unifi-cli configuration; the default is "+DefaultBaseURL+".",
		)
	}

	request.Header.Set(authHeader, client.apiKey)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", client.userAgent)

	return request, nil
}

// decode parses a successful response body.
func decode(body []byte, path string, target any) humane.Error {
	if decodeErr := json.Unmarshal(body, target); decodeErr != nil {
		return humane.Wrap(decodeErr, fmt.Sprintf("The Site Manager API answered %q with a response unifi-cli does not understand.", path),
			"Check that the configured cloud URL points at the Site Manager API and not at a proxy login page.",
			"Update unifi-cli; the API may have changed.",
		)
	}

	return nil
}

// statusError maps an error response to a humane error with fitting advice.
func statusError(response *http.Response, body []byte) humane.Error {
	parsed := errorBody{}
	_ = json.Unmarshal(body, &parsed)

	cause := sitemanager.StatusError{
		StatusCode: response.StatusCode,
		Message:    strings.TrimSpace(parsed.Message),
		TraceID:    parsed.TraceID,
	}

	switch {
	case response.StatusCode == http.StatusUnauthorized:
		return humane.Wrap(cause, "The Site Manager API rejected the API key.",
			"The key may have been revoked, mistyped or expired.", keysHelp,
		)
	case response.StatusCode == http.StatusForbidden:
		return humane.Wrap(cause, "The API key is not allowed to perform this request.",
			"Check that the UI account that owns the key still has access to the console.",
			"Create a new key with the required access. "+keysHelp,
		)
	case response.StatusCode == http.StatusNotFound:
		return humane.Wrap(cause, "The Site Manager API does not know the requested resource.",
			"Run `unifi consoles get` to list the consoles the account can access.",
			"Update unifi-cli if the problem persists; the API may have changed.",
		)
	case response.StatusCode == http.StatusTooManyRequests:
		return rateLimitError(cause, response.Header.Get("Retry-After"))
	case response.StatusCode >= http.StatusInternalServerError:
		return humane.Wrap(cause, "The Site Manager API is having trouble answering right now.",
			"Wait a moment and retry the command.",
			"Check https://status.ui.com for an ongoing incident.",
		)
	default:
		return humane.Wrap(cause, "The Site Manager API refused the request.",
			"Update unifi-cli; the request may no longer match what the API expects.",
			"Report the problem at https://github.com/spechtlabs/unifi-cli/issues with the trace ID from the application log.",
		)
	}
}

// rateLimitError explains a 429 and how long to wait.
func rateLimitError(cause error, retryAfter string) humane.Error {
	wait := "Wait a minute before retrying the command."
	if retryAfter = strings.TrimSpace(retryAfter); retryAfter != "" {
		wait = fmt.Sprintf("Wait %s before retrying the command.", retryAfterText(retryAfter))
	}

	return humane.Wrap(cause, "The Site Manager API is rate limiting this API key.", wait,
		"Avoid running many unifi commands in parallel against the cloud; the API allows a limited number of requests per minute.",
	)
}

// retryAfterText renders a Retry-After header, which is either a number of
// seconds or an HTTP date.
func retryAfterText(retryAfter string) string {
	if seconds, parseErr := time.ParseDuration(retryAfter + "s"); parseErr == nil {
		return seconds.String()
	}

	return "until " + retryAfter
}

// networkError maps a transport failure to a humane error.
func networkError(cause error, baseURL string) humane.Error {
	var dnsError *net.DNSError

	switch {
	case errors.Is(cause, context.Canceled):
		return humane.Wrap(cause, "The request to the Site Manager API was canceled.",
			"Run the command again and let it finish.",
		)
	case errors.Is(cause, context.DeadlineExceeded) || isTimeout(cause):
		return humane.Wrap(cause, fmt.Sprintf("The Site Manager API at %q did not answer within %s.", baseURL, requestTimeout),
			"Check the internet connection and retry.",
			"Check https://status.ui.com for an ongoing incident.",
		)
	case isTLSError(cause):
		return humane.Wrap(cause, fmt.Sprintf("The TLS certificate of %q could not be verified.", baseURL),
			"Check whether a corporate proxy or captive portal intercepts HTTPS traffic.",
			"Check that the system clock is correct, because certificates are only valid for a time window.",
		)
	case errors.As(cause, &dnsError):
		return humane.Wrap(cause, fmt.Sprintf("The host name of %q could not be resolved.", baseURL),
			"Check the internet connection and the DNS settings of this machine.",
		)
	default:
		return humane.Wrap(cause, fmt.Sprintf("The Site Manager API at %q could not be reached.", baseURL),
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
