// Package unifi is the real client for a UniFi Network controller.
//
// It speaks three API families below the Network application's root URL:
// the official integration API (/integration/v1), the controller's internal
// API (/api/s/{site}) and the internal v2 API (/v2/api/site/{site}). The
// official API is authoritative wherever it covers an operation; the internal
// APIs enrich its answers and serve what it lacks. When an internal endpoint
// fails, reads degrade to what the official API alone provides.
//
//	client.go     the Client, its constructor and the request helpers
//	options.go    functional options
//	wire.go       wire formats of both API generations
//	sites.go      controller information, sites and administrators
//	devices.go    device listing and enrichment
//	ports.go      port configuration and PoE power cycling
//	clients.go    client listing, enrichment and actions
//	events.go     the system log
//	stats.go      site health and traffic series
//	resources.go  generic CRUD for the kinds of the resource registry
//	convert.go    small conversions shared by the files above
//	errors.go     humane errors of the internal API
package unifi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	contract "github.com/spechtlabs/unifi-cli/pkg/client/unifi"
)

const (
	integrationRoot = "/integration/v1"
	networkSuffix   = "/proxy/network"
	usersSuffix     = "/proxy/users"
)

// Client talks to one UniFi Network controller.
type Client struct {
	transport *transport.Client
	users     *transport.Client
	logger    *slog.Logger
	clock     func() time.Time
	pageSize  int
	blocked   bool
	fallbacks *fallbackLog
}

var _ contract.Client = (*Client)(nil)

// New returns a client for the Network application rooted at baseURL, for
// example "https://192.168.1.1/proxy/network" on a UniFi OS console or
// "https://api.ui.com/v1/connector/consoles/<id>/proxy/network" through the
// cloud connector.
func New(baseURL string, setters ...Option) *Client {
	resolved := resolve(setters)

	// The Network and the users application live on the same host: one HTTP
	// client gives them one connection pool and one TLS session cache. When
	// it cannot be built, each transport reports why on its first request.
	if resolved.httpClient == nil {
		if shared, buildErr := transport.HTTPClient(resolved.transportOptions()...); buildErr == nil {
			resolved.httpClient = shared
		}
	}

	// On a UniFi OS console the administrators live in the users application
	// next to the Network application.
	var users *transport.Client
	if console, onConsole := strings.CutSuffix(strings.TrimRight(baseURL, "/"), networkSuffix); onConsole {
		users = transport.New(console+usersSuffix, resolved.transportOptions()...)
	}

	return &Client{
		transport: transport.New(baseURL, resolved.transportOptions()...),
		users:     users,
		logger:    resolved.logger,
		clock:     resolved.clock,
		pageSize:  resolved.pageSize,
		blocked:   !resolved.skipBlocked,
		fallbacks: &fallbackLog{seen: map[string]bool{}},
	}
}

// sitePath is the official API's prefix for a site.
func sitePath(site api.Site) string {
	return integrationRoot + "/sites/" + url.PathEscape(site.ID)
}

// legacyPath is the internal API's prefix for a site.
func legacyPath(site api.Site) string {
	return "/api/s/" + url.PathEscape(internalReference(site))
}

// v2Path is the internal v2 API's prefix for a site.
func v2Path(site api.Site) string {
	return "/v2/api/site/" + url.PathEscape(internalReference(site))
}

// internalReference falls back to "default", the reference of the only site
// on single-site controllers.
func internalReference(site api.Site) string {
	if site.InternalReference == "" {
		return "default"
	}

	return site.InternalReference
}

// maxPages bounds a paged listing, so a server that ignores the offset
// cannot keep the client fetching forever.
const maxPages = 1000

// pageSink receives the pages of an official list endpoint. Each page is
// decoded straight into the slice chunk points at; keep then adds that
// slice to the result and reports how many items it held.
type pageSink interface {
	chunk() any
	keep() int
}

// rawSink collects undecoded items.
type rawSink struct {
	all  []json.RawMessage
	part []json.RawMessage
}

func (sink *rawSink) chunk() any {
	sink.part = nil

	return &sink.part
}

func (sink *rawSink) keep() int {
	sink.all = append(sink.all, sink.part...)

	return len(sink.part)
}

// listAll fetches every page of an official list endpoint as raw items.
func (client *Client) listAll(ctx context.Context, path string) ([]json.RawMessage, humane.Error) {
	sink := &rawSink{all: []json.RawMessage{}}
	if err := client.listInto(ctx, path, sink); err != nil {
		return nil, err
	}

	return sink.all, nil
}

// listInto fetches every page of an official list endpoint into sink.
//
// The envelope normally says how many items there are in total. When it
// does not, paging goes on until a page comes back shorter than asked for.
func (client *Client) listInto(ctx context.Context, path string, sink pageSink) humane.Error {
	offset := 0

	for range maxPages {
		query := url.Values{"offset": {strconv.Itoa(offset)}, "limit": {strconv.Itoa(client.pageSize)}}

		var raw json.RawMessage
		if err := client.transport.Do(ctx, http.MethodGet, path, query, nil, &raw); err != nil {
			return err
		}

		total, bare, decodeErr := decodePage(raw, sink.chunk())
		if decodeErr != nil {
			return decodeErr
		}

		count := sink.keep()
		offset += count

		if bare || count == 0 || (total > 0 && offset >= total) || (total == 0 && count < client.pageSize) {
			return nil
		}
	}

	return nil
}

// decodePage decodes a list response into target and returns the total the
// envelope names. Some endpoints answer with a bare array instead of the
// envelope; those are complete in one response. Anything else, such as an
// HTML page answered with status 200, is an error and never an empty list.
func decodePage(raw json.RawMessage, target any) (int, bool, humane.Error) {
	trimmed := bytes.TrimSpace(raw)

	var (
		envelope struct {
			TotalCount int `json:"totalCount"`
			Data       any `json:"data"`
		}
		decodeErr error
		bare      bool
	)

	switch {
	case bytes.HasPrefix(trimmed, []byte("[")):
		bare = true
		decodeErr = json.Unmarshal(trimmed, target)
	case bytes.HasPrefix(trimmed, []byte("{")) && bytes.Contains(trimmed, []byte(`"data"`)):
		envelope.Data = target
		decodeErr = json.Unmarshal(trimmed, &envelope)
	default:
		decodeErr = notAListError{}
	}

	if decodeErr != nil {
		return 0, false, unexpectedShape(decodeErr)
	}

	return envelope.TotalCount, bare, nil
}

// notAListError is the cause of a list response that is neither the list
// envelope nor an array.
type notAListError struct{}

// Error implements error.
func (notAListError) Error() string {
	return "the response is neither a list envelope nor an array"
}

// unexpectedShape explains an answer that is JSON, or was answered with
// status 200, but is not what the endpoint should return.
func unexpectedShape(cause error) humane.Error {
	return humane.Wrap(cause, "The controller's answer is not the JSON this version of unifi-cli expects.",
		"Check that the context's address points at the UniFi Network application and not at a login page or another service.",
		"Set `UNIFI_LOG_LEVEL=debug` (or `unifi config set log.level debug`), rerun, and report the logged request.",
		"Update unifi-cli; the controller may be newer than this version understands.")
}

// legacyMeta is the status part of every answer of the internal API.
type legacyMeta struct {
	RC  string `json:"rc"`
	Msg string `json:"msg"`
}

// legacyEnvelope wraps every answer of the internal API.
type legacyEnvelope struct {
	Meta legacyMeta        `json:"meta"`
	Data []json.RawMessage `json:"data"`
}

// legacyTyped is the envelope with its data decoded straight into the
// caller's slice, without an intermediate copy.
type legacyTyped struct {
	Meta legacyMeta `json:"meta"`
	Data any        `json:"data"`
}

// legacy calls the internal API and unwraps its envelope. A GET is a read;
// every other method is a write.
func (client *Client) legacy(ctx context.Context, method, path string, body any) ([]json.RawMessage, humane.Error) {
	var envelope legacyEnvelope
	if err := client.transport.Do(ctx, method, path, nil, body, &envelope); err != nil {
		return nil, explainLegacy(err)
	}

	if envelope.Meta.RC == legacyFailed {
		return nil, legacyProblem(envelope.Meta.Msg, nil)
	}

	return envelope.Data, nil
}

// legacyFailed is the result code of a failed internal API call.
const legacyFailed = "error"

// legacyGet reads from the internal API and decodes its data array into out.
func (client *Client) legacyGet(ctx context.Context, path string, out any) humane.Error {
	envelope := legacyTyped{Data: out}
	if err := client.transport.Do(ctx, http.MethodGet, path, nil, nil, &envelope); err != nil {
		return explainLegacy(err)
	}

	if envelope.Meta.RC == legacyFailed {
		return legacyProblem(envelope.Meta.Msg, nil)
	}

	return nil
}

// legacyQuery posts a query to the internal API: a request that carries its
// parameters in the body but only reads, such as a statistics report. Unlike
// a write it is shared, reused and retried like a GET.
func (client *Client) legacyQuery(ctx context.Context, path string, body, out any) humane.Error {
	envelope := legacyTyped{Data: out}
	if err := client.transport.Query(ctx, http.MethodPost, path, nil, body, &envelope); err != nil {
		return explainLegacy(err)
	}

	if envelope.Meta.RC == legacyFailed {
		return legacyProblem(envelope.Meta.Msg, nil)
	}

	return nil
}

// fallbackLog remembers which fallbacks were already announced.
type fallbackLog struct {
	mutex sync.Mutex
	seen  map[string]bool
}

// first reports whether endpoint is announced for the first time.
func (log *fallbackLog) first(endpoint string) bool {
	log.mutex.Lock()
	defer log.mutex.Unlock()

	if log.seen[endpoint] {
		return false
	}

	log.seen[endpoint] = true

	return true
}

// optional marks the requests of a source the client can do without. See
// transport.ExpectMiss.
func optional(ctx context.Context) context.Context {
	return transport.ExpectMiss(ctx)
}

// degraded records that a source the client can do without did not answer.
// A controller that simply does not have the endpoint (an official-API-only
// connection, no v2 system log) is announced once per client at info and
// then stays silent; any other failure is a warning every time.
func (client *Client) degraded(ctx context.Context, err humane.Error, endpoint, using string) {
	if !isMissing(err) {
		client.logger.WarnContext(ctx, endpoint+" is unavailable; using "+using, "error", err.Error())

		return
	}

	if client.fallbacks.first(endpoint) {
		client.logger.InfoContext(ctx, "the controller does not serve "+endpoint+"; using "+using)
	}
}

// parallel runs independent tasks at the same time and waits for all of
// them. The transport bounds how many requests are in flight, so a call
// costs about its slowest request instead of the sum of all.
func parallel(tasks ...func()) {
	var group sync.WaitGroup

	for _, task := range tasks {
		group.Go(task)
	}

	group.Wait()
}
