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
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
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
}

var _ contract.Client = (*Client)(nil)

// New returns a client for the Network application rooted at baseURL, for
// example "https://192.168.1.1/proxy/network" on a UniFi OS console or
// "https://api.ui.com/v1/connector/consoles/<id>/proxy/network" through the
// cloud connector.
func New(baseURL string, setters ...Option) *Client {
	resolved := resolve(setters)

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

// page is the list envelope of the official API.
type page struct {
	Offset     int               `json:"offset"`
	Limit      int               `json:"limit"`
	Count      int               `json:"count"`
	TotalCount int               `json:"totalCount"`
	Data       []json.RawMessage `json:"data"`
}

// listAll fetches every page of an official list endpoint.
func (client *Client) listAll(ctx context.Context, path string) ([]json.RawMessage, humane.Error) {
	items := []json.RawMessage{}

	for offset := 0; ; {
		query := url.Values{"offset": {strconv.Itoa(offset)}, "limit": {strconv.Itoa(client.pageSize)}}

		var raw json.RawMessage
		if err := client.transport.Do(ctx, http.MethodGet, path, query, nil, &raw); err != nil {
			return nil, err
		}

		current, bare := decodePage(raw)
		items = append(items, current.Data...)
		offset += len(current.Data)

		if bare || len(current.Data) == 0 || offset >= current.TotalCount {
			return items, nil
		}
	}
}

// decodePage reads a list response. Some endpoints answer with a bare array
// instead of the envelope; those are complete in one response.
func decodePage(raw json.RawMessage) (page, bool) {
	var current page
	if json.Unmarshal(raw, &current) == nil && current.Data != nil {
		return current, false
	}

	var bare []json.RawMessage
	if json.Unmarshal(raw, &bare) == nil {
		return page{Data: bare}, true
	}

	return page{}, true
}

// legacyEnvelope wraps every answer of the internal API.
type legacyEnvelope struct {
	Meta struct {
		RC  string `json:"rc"`
		Msg string `json:"msg"`
	} `json:"meta"`
	Data []json.RawMessage `json:"data"`
}

// legacy calls the internal API and unwraps its envelope.
func (client *Client) legacy(ctx context.Context, method, path string, body any) ([]json.RawMessage, humane.Error) {
	var envelope legacyEnvelope
	if err := client.transport.Do(ctx, method, path, nil, body, &envelope); err != nil {
		return nil, explainLegacy(err)
	}

	if envelope.Meta.RC == "error" {
		return nil, legacyProblem(envelope.Meta.Msg, nil)
	}

	return envelope.Data, nil
}

// legacyInto calls the internal API and decodes its data array into out.
func (client *Client) legacyInto(ctx context.Context, method, path string, body, out any) humane.Error {
	data, err := client.legacy(ctx, method, path, body)
	if err != nil {
		return err
	}

	return decodeItems(data, out)
}

// decodeItems decodes a list of raw items into a slice.
func decodeItems(items []json.RawMessage, out any) humane.Error {
	joined, marshalErr := json.Marshal(items)
	if marshalErr == nil {
		marshalErr = json.Unmarshal(joined, out)
	}

	if marshalErr != nil {
		return humane.Wrap(marshalErr, "The controller's answer has an unexpected shape.",
			"Update unifi-cli; the controller may be newer than this version understands.",
			"Run the command with `--log-level debug` and report the logged request as a bug.")
	}

	return nil
}
