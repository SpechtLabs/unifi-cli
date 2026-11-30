package cloud

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// This file fakes the key service behind the API Keys page of the Site
// Manager web app (developer.svc.ui.com/v1/keys) in the shapes the web app
// uses. Unlike the Site Manager API it accepts only the session cookie, and
// its errors carry nothing but a code and a trace ID.

const (
	// DefaultMaxAPIKeys is how many API keys the demo account can hold
	// unless WithMaxAPIKeys says otherwise; creating one more answers
	// "forbidden", like a real account at its limit.
	DefaultMaxAPIKeys = 5

	// minKeyNameLength is the shortest key name the service accepts.
	minKeyNameLength = 2

	// maskedKey is how the secret of an existing key is listed.
	maskedKey = "****************"

	// traceID is the trace identifier of every response.
	traceID = "demo-trace"
)

// apiKey is one API key of the demo account.
type apiKey struct {
	id        string
	name      string
	appScope  []string
	hostIDs   []string
	createdAt time.Time

	// expiresAt is zero for a key that never expires.
	expiresAt time.Time
}

// createKeyRequest is the body of POST /v1/keys.
type createKeyRequest struct {
	Name       string   `json:"name"`
	Expiration string   `json:"expiration"`
	HostIDs    []string `json:"hostIds"`
	AppScope   []string `json:"appScope"`
}

// expirations maps the lifetimes the service offers to months; zero months
// means the key never expires.
func expirations() map[string]int {
	return map[string]int{"1m": 1, "3m": 3, "6m": 6, "1y": 12, "3y": 36, "never": 0}
}

// knownApplications lists the application names a key can be scoped to.
func knownApplications() []string {
	return []string{"fabric", "network", "protect", "access", "innerspace"}
}

// signedIn guards a handler with the session cookie. API keys cannot manage
// API keys.
func (server *Server) signedIn(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		cookie, cookieErr := request.Cookie(SessionCookieName)
		if cookieErr != nil || !server.validSession(cookie.Value) {
			writeKeyError(writer, http.StatusUnauthorized, "unauthorized")

			return
		}

		next(writer, request)
	})
}

// handleListKeys serves GET /v1/keys.
func (server *Server) handleListKeys(writer http.ResponseWriter, _ *http.Request) {
	server.keysMutex.Lock()
	defer server.keysMutex.Unlock()

	data := make([]map[string]any, 0, len(server.keys))
	for _, key := range server.keys {
		listed := key.render()
		listed["maskedApiKey"] = maskedKey
		data = append(data, listed)
	}

	writeJSON(writer, http.StatusOK, map[string]any{"data": data, "httpStatusCode": http.StatusOK, "traceId": traceID})
}

// handleCreateKey serves POST /v1/keys. The created key's secret is the
// server's configured API key, so it works against the fake cloud.
func (server *Server) handleCreateKey(writer http.ResponseWriter, request *http.Request) {
	body := createKeyRequest{}
	if decodeErr := json.NewDecoder(io.LimitReader(request.Body, maxRequestBytes)).Decode(&body); decodeErr != nil || !body.valid() {
		writeKeyError(writer, http.StatusBadRequest, "bad_request")

		return
	}

	server.keysMutex.Lock()
	defer server.keysMutex.Unlock()

	if len(server.keys) >= server.maxKeys {
		writeKeyError(writer, http.StatusForbidden, "forbidden")

		return
	}

	now := server.clock().UTC().Truncate(time.Second)
	server.keySerial++

	created := apiKey{
		id:        fmt.Sprintf("demo-key-%d", server.keySerial),
		name:      strings.TrimSpace(body.Name),
		appScope:  body.AppScope,
		hostIDs:   body.HostIDs,
		createdAt: now,
	}

	if months := expirations()[body.Expiration]; months > 0 {
		created.expiresAt = now.AddDate(0, months, 0)
	}

	server.keys = append(server.keys, created)

	data := created.render()
	data["fullApiKey"] = server.apiKey

	writeJSON(writer, http.StatusOK, map[string]any{"data": data, "traceId": traceID})
}

// handleDeleteKey serves DELETE /v1/keys/{id}.
func (server *Server) handleDeleteKey(writer http.ResponseWriter, request *http.Request) {
	server.keysMutex.Lock()
	defer server.keysMutex.Unlock()

	id := request.PathValue("id")
	index := slices.IndexFunc(server.keys, func(key apiKey) bool { return key.id == id })

	if index < 0 {
		writeKeyError(writer, http.StatusNotFound, "not_found")

		return
	}

	server.keys = slices.Delete(server.keys, index, index+1)

	writeJSON(writer, http.StatusOK, map[string]any{"httpStatusCode": http.StatusOK, "traceId": traceID})
}

// valid reports whether a creation request passes the service's schema.
func (body createKeyRequest) valid() bool {
	if len([]rune(strings.TrimSpace(body.Name))) < minKeyNameLength {
		return false
	}

	if _, known := expirations()[body.Expiration]; !known {
		return false
	}

	if len(body.HostIDs) == 0 || len(body.AppScope) == 0 {
		return false
	}

	for _, application := range body.AppScope {
		if !slices.Contains(knownApplications(), application) {
			return false
		}
	}

	return true
}

// render returns the fields a key has in both the listing and the creation
// response; the caller adds the masked or the full secret.
func (key apiKey) render() map[string]any {
	var expiresAt any
	if !key.expiresAt.IsZero() {
		expiresAt = key.expiresAt.Format(time.RFC3339)
	}

	return map[string]any{
		"id":       key.id,
		"name":     key.name,
		"type":     "SITE_MANAGER",
		"scope":    []string{"read:all"},
		"appScope": key.appScope,
		"grants": []map[string]any{
			{"surface": "site-manager", "access": "read"},
			{"surface": "connector", "access": "full", "apps": key.appScope, "hostIds": key.hostIDs},
		},
		"hostIds":           key.hostIDs,
		"hostIdsTotalCount": len(key.hostIDs),
		"creator":           map[string]any{"id": DemoAccountID, "name": "Demo User", "email": DemoUsername, "picture": nil},
		"orgId":             nil,
		"createdAt":         key.createdAt.Format(time.RFC3339),
		"updatedAt":         key.createdAt.Format(time.RFC3339),
		"expiresAt":         expiresAt,
		"lastUsedAt":        nil,
		"lastUsedOriginIp":  nil,
	}
}

// writeKeyError writes an error in the key service's envelope.
func writeKeyError(writer http.ResponseWriter, status int, code string) {
	writeJSON(writer, status, map[string]any{"code": code, "traceId": traceID})
}
