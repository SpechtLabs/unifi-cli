package sitemanager

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

const (
	// authHeader names the request header that authenticates a call.
	authHeader = "X-API-KEY"

	// keysHelp tells where API keys are managed.
	keysHelp = "Create a key at https://unifi.ui.com under Settings → API Keys (Control Plane → Integrations) and run `unifi login --api-key`."
)

// errorBody is the error envelope of the Site Manager API.
type errorBody struct {
	Message string `json:"message"`
	TraceID string `json:"traceId"`
}

// getJSON sends an authenticated GET request and decodes the JSON response
// into target. A GET is idempotent, so the exchanger retries it on 429,
// 502, 503, 504 and dropped connections.
func (client *Client) getJSON(ctx context.Context, path string, query url.Values, target any) humane.Error {
	if client.apiKey == "" {
		return humane.New("No Site Manager API key is configured.",
			"Run `unifi login` to store an API key, or set the UNIFI_API_KEY environment variable.",
			keysHelp,
		)
	}

	address := client.baseURL + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}

	if _, parseErr := url.Parse(address); parseErr != nil {
		return humane.Wrap(parseErr, fmt.Sprintf("The Site Manager API address %q is not a valid URL.", client.baseURL),
			"Check the cloud URL of the active context in the unifi-cli configuration; the default is "+DefaultBaseURL+".",
		)
	}

	reply, sendErr := client.exchanger.Send(ctx, transport.Exchange{
		Method:     http.MethodGet,
		URL:        address,
		Header:     http.Header{authHeader: []string{client.apiKey}, "Accept": []string{"application/json"}},
		Idempotent: true,
	})
	if sendErr != nil {
		return sendErr
	}

	if reply.StatusCode < http.StatusOK || reply.StatusCode >= http.StatusMultipleChoices {
		return statusError(reply)
	}

	return decode(reply.Body, path, target)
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
func statusError(response transport.Reply) humane.Error {
	parsed := errorBody{}
	_ = json.Unmarshal(response.Body, &parsed)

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
	if text := transport.RetryAfterText(retryAfter); text != "" {
		wait = fmt.Sprintf("Wait %s before retrying the command.", text)
	}

	return humane.Wrap(cause, "The Site Manager API is rate limiting this API key.", wait,
		"Avoid running many unifi commands in parallel against the cloud; the API allows a limited number of requests per minute.",
	)
}
