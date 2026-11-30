// Package mocks holds the hand-written mock of sitemanager.Client.
package mocks

import (
	"context"
	"sync"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
)

// DefaultConnectorBase is the base of the URLs the mock's ConnectorURL
// returns by default.
const DefaultConnectorBase = "https://api.ui.com/v1/connector/consoles/"

// The names recorded in Call.Method.
const (
	MethodConsoles     = "Consoles"
	MethodISPMetrics   = "ISPMetrics"
	MethodConnectorURL = "ConnectorURL"
)

var _ sitemanager.Client = (*Client)(nil)

// Call is one recorded invocation of the mock.
type Call struct {
	// Method is the name of the invoked method.
	Method string

	// ConsoleID is the argument of ConnectorURL, empty for other methods.
	ConsoleID string
}

// Client is a sitemanager.Client for tests. The zero value works: every
// method answers with deterministic defaults unless its Func field is set.
// It is safe for concurrent use.
type Client struct {
	// ConsolesFunc overrides Consoles.
	ConsolesFunc func(ctx context.Context) ([]api.Console, humane.Error)

	// ISPMetricsFunc overrides ISPMetrics.
	ISPMetricsFunc func(ctx context.Context) ([]sitemanager.ISPMetrics, humane.Error)

	// ConnectorURLFunc overrides ConnectorURL.
	ConnectorURLFunc func(consoleID string) string

	mutex sync.Mutex
	calls []Call
}

// NewClient returns a mock with default behavior.
func NewClient() *Client {
	return &Client{}
}

// Consoles records the call and answers with ConsolesFunc or DefaultConsoles.
func (client *Client) Consoles(ctx context.Context) ([]api.Console, humane.Error) {
	client.record(Call{Method: MethodConsoles})

	if client.ConsolesFunc != nil {
		return client.ConsolesFunc(ctx)
	}

	return DefaultConsoles(), nil
}

// ISPMetrics records the call and answers with ISPMetricsFunc or
// DefaultISPMetrics.
func (client *Client) ISPMetrics(ctx context.Context) ([]sitemanager.ISPMetrics, humane.Error) {
	client.record(Call{Method: MethodISPMetrics})

	if client.ISPMetricsFunc != nil {
		return client.ISPMetricsFunc(ctx)
	}

	return DefaultISPMetrics(), nil
}

// ConnectorURL records the call and answers with ConnectorURLFunc or a URL
// under DefaultConnectorBase.
func (client *Client) ConnectorURL(consoleID string) string {
	client.record(Call{Method: MethodConnectorURL, ConsoleID: consoleID})

	if client.ConnectorURLFunc != nil {
		return client.ConnectorURLFunc(consoleID)
	}

	return DefaultConnectorBase + consoleID + "/proxy/network"
}

// Calls returns a copy of the recorded calls in order.
func (client *Client) Calls() []Call {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	return append([]Call(nil), client.calls...)
}

// record appends a call.
func (client *Client) record(call Call) {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	client.calls = append(client.calls, call)
}

// DefaultConsoles returns the two consoles the mock lists by default.
func DefaultConsoles() []api.Console {
	lastSeen := time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC)

	return []api.Console{
		{
			ID:        "demo-console-home",
			Name:      "Dream Machine Pro Max",
			Model:     "UDM Pro Max",
			Version:   "4.3.6",
			IPAddress: "203.0.113.10",
			Online:    true,
			Owner:     true,
			LastSeen:  lastSeen,
		},
		{
			ID:        "demo-console-lake",
			Name:      "Lake House Gateway",
			Model:     "Cloud Gateway Ultra",
			Version:   "4.3.6",
			IPAddress: "198.51.100.24",
			Online:    true,
			Owner:     false,
			LastSeen:  lastSeen,
		},
	}
}

// DefaultISPMetrics returns a short deterministic history for the first
// default console.
func DefaultISPMetrics() []sitemanager.ISPMetrics {
	start := time.Date(2026, time.January, 15, 7, 0, 0, 0, time.UTC)
	metrics := sitemanager.ISPMetrics{ConsoleID: "demo-console-home", SiteID: "demo-site-default"}

	for sample := range 12 {
		sampledAt := start.Add(time.Duration(sample) * 5 * time.Minute)
		metrics.Latency = append(metrics.Latency, api.Point{Time: sampledAt, Value: float64(8 + sample%3)})
		metrics.Download = append(metrics.Download, api.Point{Time: sampledAt, Value: float64(900_000_000 + sample*1_000_000)})
		metrics.Upload = append(metrics.Upload, api.Point{Time: sampledAt, Value: float64(450_000_000 + sample*500_000)})
		metrics.PacketLoss = append(metrics.PacketLoss, api.Point{Time: sampledAt, Value: 0})
		metrics.Uptime = append(metrics.Uptime, api.Point{Time: sampledAt, Value: 100})
	}

	return []sitemanager.ISPMetrics{metrics}
}
