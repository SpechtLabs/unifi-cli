// Package mockcontroller is a stateful in-memory fake of a UniFi OS console's
// Network application. It serves the wire formats of the official
// integration API, the internal ("legacy") API and the internal v2 API under
// /proxy/network, backed by a hand-crafted home-lab data set.
//
// It exists for end-to-end tests, golden tests, documentation screenshots and
// demos: writes are kept in memory and show up in later reads, and with a
// fixed clock every response is byte-for-byte reproducible.
//
//	server.go       the Server, authentication and routing
//	options.go      functional options
//	state.go        the in-memory model
//	integration.go  the official integration API
//	legacy.go       the internal API: stat, cmd and device endpoints
//	resources.go    generic CRUD for every configuration kind
//	events.go       the system log
//	stats.go        health, reports and generated series
//	render.go       devices and clients in their wire formats
//	fixture*.go     the demo data set
package mockcontroller

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// maxBodyBytes caps the size of a request body.
const maxBodyBytes = 4 << 20

// Action is one device, port or client command the mock received.
type Action struct {
	// Site is the internal reference of the site the action targeted.
	Site string

	// Command is the command name, for example "restart" or "block-sta".
	Command string

	// MAC is the MAC address of the targeted device or client.
	MAC string

	// PortIdx is the targeted port, zero when the action is not about a port.
	PortIdx int

	// Admin is the name of the administrator whose API key was used.
	Admin string
}

// Server is the fake controller. It implements http.Handler.
type Server struct {
	apiKey         string
	readOnlyAPIKey string
	logger         *slog.Logger
	latency        time.Duration
	extraHandlers  []extraHandler
	guard          *guard
	requests       *requestLog
}

const (
	// maxRequestKeys bounds how many distinct requests are counted one by
	// one; a long-running demo server would otherwise grow without end.
	maxRequestKeys = 4096

	// maxActions bounds how many commands Actions remembers; the oldest are
	// dropped first.
	maxActions = 1000

	// maxEvents bounds a site's system log; the oldest entries are dropped
	// first.
	maxEvents = 2000

	// OtherRequests is the key under which Requests counts everything
	// beyond the first distinct requests it tracks individually.
	OtherRequests = "(other)"
)

// requestLog counts the requests the server received.
type requestLog struct {
	mutex  sync.Mutex
	counts map[string]int
}

// add counts one request.
func (log *requestLog) add(key string) {
	log.mutex.Lock()
	defer log.mutex.Unlock()

	if _, known := log.counts[key]; !known && len(log.counts) >= maxRequestKeys {
		key = OtherRequests
	}

	log.counts[key]++
}

// snapshot returns a copy of the counts.
func (log *requestLog) snapshot() map[string]int {
	log.mutex.Lock()
	defer log.mutex.Unlock()

	return maps.Clone(log.counts)
}

// reset forgets every counted request.
func (log *requestLog) reset() {
	log.mutex.Lock()
	defer log.mutex.Unlock()

	log.counts = map[string]int{}
}

// Requests returns how often each request was received, keyed by method and
// path with query, for example "GET /proxy/network/api/s/default/stat/device".
// Tests use it to pin how many requests a client operation costs.
func (server *Server) Requests() map[string]int {
	return server.requests.snapshot()
}

// RequestCount returns the total number of requests received.
func (server *Server) RequestCount() int {
	total := 0
	for _, count := range server.requests.snapshot() {
		total += count
	}

	return total
}

// ResetRequests forgets the requests counted so far.
func (server *Server) ResetRequests() {
	server.requests.reset()
}

var _ http.Handler = (*Server)(nil)

// application is the Network application behind the server: its data and
// the handlers that read and change it. It is not safe for concurrent use;
// the server serializes access through a guard.
type application struct {
	clock    func() time.Time
	seed     int64
	names    map[string]string
	state    *state
	failures []failure
	actions  []Action
}

// guard serializes access to the application.
type guard struct {
	mutex       sync.Mutex
	application *application
}

// with runs action while holding the lock.
func (guard *guard) with(action func(application *application)) {
	guard.mutex.Lock()
	defer guard.mutex.Unlock()

	action(guard.application)
}

// New returns a server seeded with the demo data set.
func New(setters ...Option) *Server {
	resolved := resolve(setters)

	return &Server{
		apiKey:         resolved.apiKey,
		readOnlyAPIKey: resolved.readOnlyAPIKey,
		logger:         resolved.logger,
		latency:        resolved.latency,
		extraHandlers:  resolved.extraHandlers,
		requests:       &requestLog{counts: map[string]int{}},
		guard: &guard{application: &application{
			clock:    resolved.clock,
			seed:     resolved.seed,
			names:    nameFields(),
			state:    newFixture(resolved.clock()),
			failures: slices.Clone(resolved.failures),
		}},
	}
}

// nameFields maps every configuration collection to the field its objects
// are named by.
func nameFields() map[string]string {
	fields := map[string]string{}

	for _, descriptor := range resource.Builtin().All() {
		key := collectionKey(descriptor.Family, descriptor.Path)
		if _, known := fields[key]; !known {
			fields[key] = descriptor.NameField
		}
	}

	return fields
}

// Actions returns the device, port and client commands received so far.
func (server *Server) Actions() []Action {
	var actions []Action

	server.guard.with(func(application *application) { actions = slices.Clone(application.actions) })

	return actions
}

// InjectFailure makes requests below pathPrefix fail from now on, like
// WithFailure.
func (server *Server) InjectFailure(pathPrefix string, status int) {
	server.guard.with(func(application *application) {
		application.failures = append(application.failures, failure{prefix: pathPrefix, status: status})
	})
}

// ClearFailures removes every injected failure.
func (server *Server) ClearFailures() {
	server.guard.with(func(application *application) { application.failures = nil })
}

// call is one request on its way through the handlers.
type call struct {
	writer   http.ResponseWriter
	request  *http.Request
	path     string
	readOnly bool
	admin    string
}

// ServeHTTP implements http.Handler.
func (server *Server) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	recorder := &statusRecorder{ResponseWriter: writer, status: http.StatusOK}

	server.requests.add(request.Method + " " + request.URL.RequestURI())

	server.route(recorder, request)

	server.logger.InfoContext(request.Context(), "request",
		"method", request.Method, "path", request.URL.Path, "status", recorder.status)
}

func (server *Server) route(writer http.ResponseWriter, request *http.Request) {
	for _, extra := range server.extraHandlers {
		if strings.HasPrefix(request.URL.Path, extra.pattern) {
			extra.handler.ServeHTTP(writer, request)

			return
		}
	}

	path, inNetwork := strings.CutPrefix(request.URL.Path, PathPrefix)
	if path == "/status" {
		writeStatus(writer)

		return
	}

	if request.URL.Path == UsersPath {
		current := &call{writer: writer, request: request, path: request.URL.Path}
		if server.authenticate(current) {
			server.guard.with(func(application *application) { application.handleUsers(current) })
		}

		return
	}

	if !inNetwork {
		writeJSON(writer, http.StatusNotFound, object{"error": object{"code": http.StatusNotFound, "message": "Not Found"}})

		return
	}

	current := &call{writer: writer, request: request, path: path}
	if !server.authenticate(current) {
		return
	}

	if !wait(request.Context(), server.latency) {
		return
	}

	server.guard.with(func(application *application) { application.serve(current) })
}

// authenticate checks the API key and tells the caller's role.
func (server *Server) authenticate(current *call) bool {
	key := current.request.Header.Get("X-API-KEY")

	switch {
	case key != "" && key == server.apiKey:
		current.admin = ownerName
	case key != "" && key == server.readOnlyAPIKey:
		current.admin = viewerName
		current.readOnly = true
	default:
		writeJSON(current.writer, http.StatusUnauthorized, object{
			"error": object{"code": http.StatusUnauthorized, "message": "Unauthorized"},
		})

		return false
	}

	return true
}

// serve answers an authenticated call.
func (application *application) serve(current *call) {
	if status := application.failureFor(current.path); status != 0 {
		application.fail(current, status, "Injected failure.")

		return
	}

	application.dispatch(current)
}

func (application *application) failureFor(path string) int {
	for _, candidate := range application.failures {
		if strings.HasPrefix(path, candidate.prefix) {
			return candidate.status
		}
	}

	return 0
}

// dispatch routes a call to its API family.
func (application *application) dispatch(current *call) {
	segments := strings.Split(strings.Trim(current.path, "/"), "/")

	switch {
	case hasPrefix(segments, "integration", "v1"):
		application.routeIntegration(current, segments[2:])
	case hasPrefix(segments, "api", "s") && len(segments) >= 4:
		application.routeLegacy(current, segments[2], segments[3:])
	case hasPrefix(segments, "api", "stat", "admin"):
		application.handleAdmins(current)
	case hasPrefix(segments, "api", "self"):
		application.handleSelf(current)
	case hasPrefix(segments, "v2", "api", "site") && len(segments) >= 5:
		application.routeV2(current, segments[3], segments[4:])
	default:
		application.fail(current, http.StatusNotFound, "Not Found")
	}
}

// fail writes an error in the format of the API family the path belongs to.
func (application *application) fail(current *call, status int, message string) {
	switch {
	case strings.HasPrefix(current.path, "/integration/"):
		writeJSON(current.writer, status, object{
			"statusCode":  status,
			"statusName":  strings.ToUpper(strings.ReplaceAll(http.StatusText(status), " ", "_")),
			"message":     message,
			"timestamp":   application.clock().UTC().Format(time.RFC3339),
			"requestPath": current.request.URL.Path,
		})
	case strings.HasPrefix(current.path, "/api/"):
		writeJSON(current.writer, status, object{"meta": object{"rc": "error", "msg": message}, "data": []any{}})
	default:
		writeJSON(current.writer, status, object{"code": strings.ToUpper(strings.ReplaceAll(http.StatusText(status), " ", "_")), "message": message})
	}
}

// requireWrite rejects the call when the API key may only read.
func (application *application) requireWrite(current *call) bool {
	if !current.readOnly {
		return true
	}

	message := "This API key belongs to a view-only administrator."
	if strings.HasPrefix(current.path, "/api/") {
		message = "api.err.NoPermission"
	}

	application.fail(current, http.StatusForbidden, message)

	return false
}

// body decodes the JSON request body, keeping numbers exact.
func (application *application) body(current *call) (object, bool) {
	decoder := json.NewDecoder(http.MaxBytesReader(current.writer, current.request.Body, maxBodyBytes))
	decoder.UseNumber()

	decoded := object{}
	if decodeErr := decoder.Decode(&decoded); decodeErr != nil {
		message := "The request body is not a JSON object."
		if strings.HasPrefix(current.path, "/api/") {
			message = "api.err.InvalidPayload"
		}

		application.fail(current, http.StatusBadRequest, message)

		return nil, false
	}

	return decoded, true
}

// writeStatus answers the unauthenticated status probe.
func writeStatus(writer http.ResponseWriter) {
	writeJSON(writer, http.StatusOK, object{
		"meta": object{
			"rc":             "ok",
			"up":             true,
			"server_version": ApplicationVersion,
			"uuid":           uuidFor("controller"),
		},
		"data": []any{},
	})
}

// record remembers a command for Actions.
func (application *application) record(current *call, site *site, command, mac string, portIdx int) {
	application.actions = append(application.actions, Action{
		Site: site.ref, Command: command, MAC: mac, PortIdx: portIdx, Admin: current.admin,
	})

	if excess := len(application.actions) - maxActions; excess > 0 {
		application.actions = slices.Clone(application.actions[excess:])
	}
}

func hasPrefix(segments []string, prefix ...string) bool {
	return len(segments) >= len(prefix) && slices.Equal(segments[:len(prefix)], prefix)
}

// wait sleeps for the injected latency and reports false when the request
// was abandoned first.
func wait(ctx context.Context, latency time.Duration) bool {
	if latency <= 0 {
		return true
	}

	sleepCtx, cancel := context.WithTimeout(ctx, latency)
	defer cancel()

	<-sleepCtx.Done()

	return ctx.Err() == nil
}

// writeJSON writes a JSON response. Map keys are sorted by encoding/json, so
// equal values always produce equal bytes.
func writeJSON(writer http.ResponseWriter, status int, value any) {
	payload, marshalErr := json.Marshal(value)
	if marshalErr != nil {
		http.Error(writer, `{"message":"encoding failed"}`, http.StatusInternalServerError)

		return
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = writer.Write(append(payload, '\n'))
}

// writeLegacy writes the internal API's success envelope.
func writeLegacy(writer http.ResponseWriter, data []any) {
	if data == nil {
		data = []any{}
	}

	writeJSON(writer, http.StatusOK, object{"meta": object{"rc": "ok"}, "data": data})
}

// statusRecorder remembers the status code for the request log.
type statusRecorder struct {
	http.ResponseWriter

	status int
}

// WriteHeader implements http.ResponseWriter.
func (recorder *statusRecorder) WriteHeader(status int) {
	recorder.status = status
	recorder.ResponseWriter.WriteHeader(status)
}
