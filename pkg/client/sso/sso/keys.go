package sso

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/client/sso"
)

// This file talks to the key service behind the API Keys page of the Site
// Manager web app. Its contract was read from the web app's code and could
// not be verified against the real service:
//
//	POST   {apiBase}/v1/keys       {"name", "expiration", "hostIds", "appScope"}
//	                               → {"data": {"id", "name", "fullApiKey", "expiresAt", …}, "traceId"}
//	GET    {apiBase}/v1/keys       → {"data": [{"id", "name", "maskedApiKey", "createdAt", "expiresAt", "lastUsedAt", …}]}
//	DELETE {apiBase}/v1/keys/{id}
//	errors                         {"code": "bad_request"|"unauthorized"|"forbidden"|
//	                                "not_found"|"server_error"|"bad_gateway", "traceId"}
//
// Requests are authenticated only by the cookies of the sign-in and carry
// the Origin and Referer of the web app.

// minKeyNameLength is the shortest key name the service accepts.
const minKeyNameLength = 2

// The error codes the key service refuses a call with.
const (
	refusalInvalid  = "bad_request"
	refusalSession  = "unauthorized"
	refusalKeyLimit = "forbidden"
	refusalMissing  = "not_found"
)

// adviceKeyLimit tells what to do when the account has no room for a key.
const adviceKeyLimit = "Your UI account reached the maximum number of API keys. Delete one at https://unifi.ui.com/settings/api-keys or pass an existing key with `unifi login --api-key`."

// createKeyRequest is the JSON body of the key-creation call.
type createKeyRequest struct {
	Name       string   `json:"name"`
	Expiration string   `json:"expiration"`
	HostIDs    []string `json:"hostIds"`
	AppScope   []string `json:"appScope"`
}

// keyEnvelope is the body of a key-creation response and of an error.
type keyEnvelope struct {
	Data    map[string]any `json:"data"`
	Code    string         `json:"code"`
	TraceID string         `json:"traceId"`
}

// keyServiceCause is the cause recorded when the key service refuses a call.
type keyServiceCause struct {
	status  int
	code    string
	traceID string
}

// Error implements error. The trace ID is what Ubiquiti support and a bug
// report need to find the request.
func (cause keyServiceCause) Error() string {
	return fmt.Sprintf("the key service answered with HTTP status %d (code %q, trace ID %q)", cause.status, cause.code, cause.traceID)
}

// CreateAPIKey creates a Site Manager API key with the session's cookies.
// The endpoint is not documented, so every failure ends with the manual
// steps.
func (client *Client) CreateAPIKey(ctx context.Context, session sso.Session, request sso.APIKeyRequest) (sso.APIKey, humane.Error) {
	if session.Cookie == "" {
		return sso.APIKey{}, missingCookie()
	}

	payload, invalid := keyPayload(request)
	if invalid != nil {
		return sso.APIKey{}, invalid
	}

	answer, sendErr := client.send(ctx, call{
		method: http.MethodPost, target: client.apiBaseURL + client.apiKeyPath,
		cookie: session.Cookie, payload: payload, fromWebApp: true,
	})
	if sendErr != nil {
		return sso.APIKey{}, humane.Wrap(sendErr, "The API key could not be created automatically.", adviceManualKey)
	}

	if answer.status < http.StatusOK || answer.status >= http.StatusMultipleChoices {
		return sso.APIKey{}, keyFailure(answer, "create")
	}

	created := createdKey(answer.body, payload.Name)
	if created.Key == "" {
		return sso.APIKey{}, humane.New("The UI account service answered the creation of an API key without a key.",
			"Automatic key creation relies on an undocumented endpoint whose response may have changed; update unifi-cli.",
			adviceManualKey,
		)
	}

	return created, nil
}

// ListAPIKeys lists the Site Manager API keys of the session's UI account,
// in the order the service returns them. Listing changes nothing, so it is
// retried like every idempotent call.
func (client *Client) ListAPIKeys(ctx context.Context, session sso.Session) ([]sso.APIKeyInfo, humane.Error) {
	if session.Cookie == "" {
		return nil, missingCookie()
	}

	answer, sendErr := client.send(ctx, call{
		method: http.MethodGet, target: client.apiBaseURL + client.apiKeyPath,
		cookie: session.Cookie, fromWebApp: true, idempotent: true,
	})
	if sendErr != nil {
		return nil, humane.Wrap(sendErr, "The API keys of the UI account could not be listed.", adviceManualKey)
	}

	if answer.status < http.StatusOK || answer.status >= http.StatusMultipleChoices {
		return nil, keyFailure(answer, "list")
	}

	listing := struct {
		Data []map[string]any `json:"data"`
	}{}

	if decodeErr := json.Unmarshal(answer.body, &listing); decodeErr != nil {
		return nil, humane.Wrap(decodeErr, "The UI account service answered the listing of API keys with something unifi-cli does not understand.",
			"Key management relies on an undocumented endpoint whose response may have changed; update unifi-cli.",
			adviceManualKey,
		)
	}

	keys := make([]sso.APIKeyInfo, 0, len(listing.Data))
	for _, entry := range listing.Data {
		keys = append(keys, sso.APIKeyInfo{
			ID:         text(entry, "id"),
			Name:       text(entry, "name"),
			CreatedAt:  expiry(text(entry, "createdAt")),
			ExpiresAt:  expiry(text(entry, "expiresAt")),
			LastUsedAt: expiry(text(entry, "lastUsedAt")),
		})
	}

	return keys, nil
}

// DeleteAPIKey deletes a Site Manager API key with the session's cookies.
func (client *Client) DeleteAPIKey(ctx context.Context, session sso.Session, id string) humane.Error {
	if session.Cookie == "" {
		return missingCookie()
	}

	if strings.TrimSpace(id) == "" {
		return humane.New("An API key can only be deleted by its identifier, and none was given.",
			"Delete the key by hand at https://unifi.ui.com/settings/api-keys.",
		)
	}

	answer, sendErr := client.send(ctx, call{
		method: http.MethodDelete, target: client.apiBaseURL + client.apiKeyPath + "/" + url.PathEscape(strings.TrimSpace(id)),
		cookie: session.Cookie, fromWebApp: true, idempotent: true,
	})
	if sendErr != nil {
		return humane.Wrap(sendErr, "The API key could not be deleted.",
			"Delete the key by hand at https://unifi.ui.com/settings/api-keys.",
		)
	}

	if answer.status < http.StatusOK || answer.status >= http.StatusMultipleChoices {
		return keyFailure(answer, "delete")
	}

	return nil
}

// missingCookie reports a session that cannot authenticate key calls.
func missingCookie() humane.Error {
	return humane.New("The session carries no cookie to authenticate with the API key service.",
		"Sign in again with `unifi login --sso`.", adviceManualKey,
	)
}

// keyPayload fills the defaults into a request and validates it the way the
// service does, so that mistakes are explained before anything is sent.
func keyPayload(request sso.APIKeyRequest) (createKeyRequest, humane.Error) {
	payload := createKeyRequest{
		Name:       strings.TrimSpace(request.Name),
		Expiration: string(request.Expiration),
		HostIDs:    request.HostIDs,
		AppScope:   request.Applications,
	}

	if payload.Name == "" {
		payload.Name = sso.DefaultKeyName
	}

	if payload.Expiration == "" {
		payload.Expiration = string(sso.DefaultKeyExpiration)
	}

	if len(payload.HostIDs) == 0 {
		payload.HostIDs = []string{sso.AllHosts}
	}

	if len(payload.AppScope) == 0 {
		payload.AppScope = sso.DefaultKeyApplications()
	}

	if len([]rune(payload.Name)) < minKeyNameLength {
		return createKeyRequest{}, humane.New(fmt.Sprintf("The API key name %q is too short.", payload.Name),
			"Use a name of at least two characters.",
		)
	}

	if !slices.Contains(sso.KeyExpirations(), sso.KeyExpiration(payload.Expiration)) {
		return createKeyRequest{}, humane.New(fmt.Sprintf("%q is not a lifetime an API key can have.", payload.Expiration),
			"Use one of "+expirationList()+".",
		)
	}

	return payload, nil
}

// expirationList renders the valid lifetimes for advice.
func expirationList() string {
	names := make([]string, 0, len(sso.KeyExpirations()))
	for _, expiration := range sso.KeyExpirations() {
		names = append(names, string(expiration))
	}

	return strings.Join(names, ", ")
}

// createdKey reads the key from a creation response.
//
// The secret is "fullApiKey" under "data". Because the contract is not
// verified, the names an earlier guess used ("key", "apiKey", "api_key",
// "plainTextKey", "token") are still accepted, under "data" and at the top
// level.
func createdKey(body []byte, requestedName string) sso.APIKey {
	root := map[string]any{}
	if decodeErr := json.Unmarshal(body, &root); decodeErr != nil {
		return sso.APIKey{}
	}

	data, _ := root["data"].(map[string]any)
	names := []string{"fullApiKey", "key", "apiKey", "api_key", "plainTextKey", "token"}

	return sso.APIKey{
		ID:        text(data, "id"),
		Name:      firstNonEmpty(text(data, "name"), requestedName),
		Key:       firstNonEmpty(text(data, names...), text(root, names...)),
		ExpiresAt: expiry(text(data, "expiresAt")),
	}
}

// expiry parses a timestamp of a key, such as its expiry; null and anything
// unreadable give the zero time, which for an expiry means that the key
// never expires as far as unifi-cli can tell.
func expiry(value string) time.Time {
	parsed, parseErr := time.Parse(time.RFC3339Nano, value)
	if parseErr != nil {
		return time.Time{}
	}

	return parsed.UTC()
}

// keyFailure maps an error response of the key service to a humane error.
// The manual steps are always the last advice.
func keyFailure(reply reply, verb string) humane.Error {
	envelope := keyEnvelope{}
	_ = json.Unmarshal(reply.body, &envelope)

	cause := keyServiceCause{status: reply.status, code: envelope.Code, traceID: envelope.TraceID}
	problem := fmt.Sprintf("The UI account service refused to %s the API key.", verb)

	switch {
	case cause.is(refusalKeyLimit, http.StatusForbidden):
		return humane.Wrap(cause, problem, adviceKeyLimit, adviceManualKey)
	case cause.is(refusalSession, http.StatusUnauthorized):
		return humane.Wrap(cause, "The UI account service did not accept the session for managing API keys.",
			"Sign in again with `unifi login --sso`; the session may have expired.",
			adviceManualKey,
		)
	case cause.is(refusalInvalid, http.StatusBadRequest):
		return humane.Wrap(cause, problem,
			fmt.Sprintf("The service called the request invalid, which is a bug in unifi-cli: report it at https://github.com/spechtlabs/unifi-cli/issues with the trace ID %q.", cause.traceID),
			adviceManualKey,
		)
	case cause.is(refusalMissing, http.StatusNotFound):
		return humane.Wrap(cause, problem,
			"The key or the undocumented endpoint no longer exists; update unifi-cli if a newer version is available.",
			adviceManualKey,
		)
	case reply.status == http.StatusTooManyRequests:
		return humane.Wrap(cause, problem, "Wait "+retryAfterText(reply.retryAfter)+" before trying again.", adviceManualKey)
	case reply.status >= http.StatusInternalServerError:
		return humane.Wrap(cause, "The UI account service is having trouble managing API keys right now.",
			"Try again later; check https://status.ui.com for an ongoing incident.",
			adviceManualKey,
		)
	default:
		return humane.Wrap(cause, problem,
			"Automatic key management relies on an undocumented endpoint that may have changed; update unifi-cli.",
			adviceManualKey,
		)
	}
}

// StatusCode returns the HTTP status the service answered with, for callers
// that tell an expired session from an outage: see statusCause.StatusCode.
func (cause keyServiceCause) StatusCode() int {
	return cause.status
}

// is reports whether the failure carries the code, or has the status when
// the response named no code.
func (cause keyServiceCause) is(code string, status int) bool {
	if cause.code != "" {
		return cause.code == code
	}

	return cause.status == status
}
