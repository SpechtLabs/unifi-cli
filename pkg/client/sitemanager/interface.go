// Package sitemanager defines the client for the UniFi Site Manager API
// (api.ui.com), the cloud service behind unifi.ui.com.
//
//	interface.go     the Client interface
//	sitemanager/     the real client
//	sitemanagerotel/ a decorator that wraps any Client with OpenTelemetry spans
//	mocks/           a hand-written mock for tests
package sitemanager

import (
	"context"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// ISPMetrics is the connectivity history of one console's internet uplink.
type ISPMetrics struct {
	// ConsoleID is the console the metrics belong to.
	ConsoleID string `json:"consoleId" yaml:"consoleId"`

	// SiteID is the site the metrics belong to.
	SiteID string `json:"siteId" yaml:"siteId"`

	// Latency is the average latency over time in milliseconds.
	Latency []api.Point `json:"latency" yaml:"latency"`

	// Download is the download throughput over time in bits per second.
	Download []api.Point `json:"download" yaml:"download"`

	// Upload is the upload throughput over time in bits per second.
	Upload []api.Point `json:"upload" yaml:"upload"`

	// PacketLoss is the packet loss over time in percent.
	PacketLoss []api.Point `json:"packetLoss" yaml:"packetLoss"`

	// Uptime is the availability over time in percent.
	Uptime []api.Point `json:"uptime" yaml:"uptime"`
}

// Client is everything unifi-cli does against the Site Manager API.
type Client interface {
	// Consoles lists the consoles of the account.
	Consoles(ctx context.Context) ([]api.Console, humane.Error)

	// ISPMetrics returns the internet connectivity history of every console,
	// in 5-minute samples over the last 24 hours.
	ISPMetrics(ctx context.Context) ([]ISPMetrics, humane.Error)

	// ConnectorURL returns the base URL under which a console's UniFi
	// Network application is reachable through the cloud connector.
	ConnectorURL(consoleID string) string
}
