// Package cloud is a fake of Ubiquiti's cloud services for the end-to-end
// tests and the demo container: the Site Manager API (hosts, ISP metrics,
// the connector proxy) and the UI account sign-in with API key creation.
//
// A Server is an http.Handler that routes on the request path as it sees
// it, so it can be mounted anywhere with http.StripPrefix. It serves:
//
//	GET  /v1/hosts                                         two demo consoles, paginated
//	GET  /ea/isp-metrics/5m                                24 hours of 5-minute samples
//	ANY  /v1/connector/consoles/{id}/proxy/network/...     forwarded to the network handler
//	POST /api/sso/v1/login                                 sign-in with password and one-time code
//	GET  /v1/keys                                          the API keys of the demo account
//	POST /v1/keys                                          creates an API key, up to WithMaxAPIKeys (5 by default)
//	DELETE /v1/keys/{id}                                   deletes an API key
//
// Everything except the sign-in requires the X-API-KEY header to equal the
// configured key, or the session cookie the sign-in sets. The key routes
// accept only the session cookie, like the real key service.
//
// The value of the session cookie is derived from the configured API key
// (see SessionToken) and is not a constant: the key routes hand out the
// configured key, so a mock that is reachable on a network must not accept
// a session anybody can read in this source.
package cloud

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// The demo identities and secrets of the fake cloud.
const (
	// DefaultAPIKey is the API key accepted unless WithAPIKey replaces it.
	DefaultAPIKey = "demo-api-key"

	// DemoUsername is the e-mail address of the demo account.
	DemoUsername = "demo@example.com"

	// DemoPassword is the password of the demo account.
	DemoPassword = "demo-password"

	// DemoOneTimeCode is the one-time code the demo account accepts.
	DemoOneTimeCode = "123456"

	// DemoAccountID is the identifier of the demo account.
	DemoAccountID = "demo-account"

	// SessionCookieName is the name of the session cookie.
	SessionCookieName = "UBIC_AUTH"

	// ConsoleHomeID is the identifier of the "Dream Machine Pro Max" console.
	ConsoleHomeID = "demo-console-home"

	// ConsoleLakeID is the identifier of the "Lake House Gateway" console.
	ConsoleLakeID = "demo-console-lake"

	// DemoSiteID is the site the ISP metrics of each console belong to.
	DemoSiteID = "demo-site-default"
)

// headerAPIKey carries the API key.
const headerAPIKey = "X-API-KEY"

var _ http.Handler = (*Server)(nil)

// Server is the fake cloud.
type Server struct {
	network http.Handler
	apiKey  string
	clock   func() time.Time
	logger  *slog.Logger
	mux     *http.ServeMux

	// credentials is what the demo account signs in with; signInDisabled
	// refuses every sign-in.
	credentials    Credentials
	signInDisabled bool

	// keysMutex guards the API keys of the demo account.
	keysMutex sync.Mutex
	keys      []apiKey
	keySerial int
	maxKeys   int
}

// New returns a fake cloud whose connector forwards to network, the handler
// of a (mock) UniFi Network controller that serves /proxy/network/....
func New(network http.Handler, optionFunctions ...Option) *Server {
	resolved := resolveOptions(optionFunctions)

	if network == nil {
		network = http.NotFoundHandler()
	}

	server := &Server{
		network: network,
		apiKey:  resolved.apiKey,
		clock:   resolved.clock,
		logger:  resolved.logger,
		mux:     http.NewServeMux(),
		maxKeys: resolved.maxKeys,

		credentials:    resolved.credentials,
		signInDisabled: resolved.signInDisabled,
	}

	server.mux.Handle("GET /v1/hosts", server.authenticated(server.handleHosts))
	server.mux.Handle("GET /ea/isp-metrics/5m", server.authenticated(server.handleISPMetrics))
	server.mux.Handle("/v1/connector/consoles/{id}/proxy/network", server.authenticated(server.handleConnector))
	server.mux.Handle("/v1/connector/consoles/{id}/proxy/network/{rest...}", server.authenticated(server.handleConnector))
	server.mux.HandleFunc("POST /api/sso/v1/login", server.handleLogin)
	server.mux.Handle("GET /v1/keys", server.signedIn(server.handleListKeys))
	server.mux.Handle("POST /v1/keys", server.signedIn(server.handleCreateKey))
	server.mux.Handle("DELETE /v1/keys/{id}", server.signedIn(server.handleDeleteKey))
	server.mux.HandleFunc("/", server.handleNotFound)

	return server
}

// ServeHTTP implements http.Handler.
func (server *Server) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	server.logger.DebugContext(request.Context(), "mock cloud request", "method", request.Method, "path", request.URL.Path)
	server.mux.ServeHTTP(writer, request)
}

// authenticated guards a handler with the API key or the session cookie.
func (server *Server) authenticated(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !server.authorized(request) {
			writeError(writer, http.StatusUnauthorized, "unauthorized", "The API key or session is missing or invalid.")

			return
		}

		next(writer, request)
	})
}

// authorized reports whether a request carries the key or the demo session.
func (server *Server) authorized(request *http.Request) bool {
	if key := request.Header.Get(headerAPIKey); key != "" {
		return key == server.apiKey
	}

	cookie, cookieErr := request.Cookie(SessionCookieName)

	return cookieErr == nil && server.validSession(cookie.Value)
}

// handleNotFound answers unknown paths in the API's error format.
func (server *Server) handleNotFound(writer http.ResponseWriter, _ *http.Request) {
	writeError(writer, http.StatusNotFound, "not_found", "The requested resource does not exist.")
}

// writeJSON writes a JSON response.
func writeJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(body)
}

// writeError writes an error in the Site Manager API's envelope.
func writeError(writer http.ResponseWriter, status int, code string, message string) {
	writeJSON(writer, status, map[string]any{
		"code":           code,
		"httpStatusCode": status,
		"message":        message,
		"traceId":        "demo-trace",
	})
}
