// Package sitemanager is the real client for the UniFi Site Manager API
// (https://developer.ui.com/site-manager-api).
//
// The client authenticates with an API key in the X-API-KEY header. Every
// call is bounded by a timeout, logged to the injected application log
// without secrets, and fails with a humane error whose cause is a
// sitemanager.StatusError when the API answered with an error status.
package sitemanager

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
)

const (
	// hostsPath lists the consoles of the account.
	hostsPath = "/v1/hosts"

	// ispMetricsPath returns ISP metrics in 5-minute samples. The endpoint
	// is part of the API's early-access ("ea") surface.
	ispMetricsPath = "/ea/isp-metrics/5m"

	// ispMetricsDuration is the history window requested from the API.
	ispMetricsDuration = "24h"

	// connectorPrefix is where the applications of consoles are proxied.
	connectorPrefix = "/v1/connector/consoles/"

	// connectorSuffix selects the UniFi Network application of a console.
	connectorSuffix = "/proxy/network"

	// maxPages bounds pagination so a misbehaving server cannot loop forever.
	maxPages = 1000
)

var _ sitemanager.Client = (*Client)(nil)

// Client talks to the Site Manager API with one API key.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
	logger     *slog.Logger
	userAgent  string
	pageSize   int
	clock      func() time.Time
}

// New returns a client that authenticates with apiKey. An empty key is
// reported by the first call rather than here.
func New(apiKey string, optionFunctions ...Option) *Client {
	resolved := resolveOptions(optionFunctions)

	return &Client{
		apiKey:     strings.TrimSpace(apiKey),
		baseURL:    resolved.baseURL,
		httpClient: resolved.httpClient,
		logger:     resolved.logger,
		userAgent:  resolved.userAgent,
		pageSize:   resolved.pageSize,
		clock:      resolved.clock,
	}
}

// Consoles lists the consoles of the account, following pagination.
func (client *Client) Consoles(ctx context.Context) ([]api.Console, humane.Error) {
	consoles := []api.Console{}
	nextToken := ""

	for range maxPages {
		response := hostsResponse{}

		if requestErr := client.getJSON(ctx, hostsPath, client.hostsQuery(nextToken), &response); requestErr != nil {
			return nil, humane.Wrap(requestErr, "The consoles of the UI account could not be listed.",
				"Run `unifi login` again if the API key was revoked or has expired.",
			)
		}

		for _, entry := range response.Data {
			consoles = append(consoles, entry.console())
		}

		if response.NextToken == "" || response.NextToken == nextToken {
			return consoles, nil
		}

		nextToken = response.NextToken
	}

	return nil, humane.New("The Site Manager API returned more pages of consoles than unifi-cli is willing to follow.",
		"Retry the command; the API may be answering with a broken pagination token.",
		"Report the problem at https://github.com/spechtlabs/unifi-cli/issues if it persists.",
	)
}

// ISPMetrics returns the internet connectivity history of every console.
func (client *Client) ISPMetrics(ctx context.Context) ([]sitemanager.ISPMetrics, humane.Error) {
	response := ispMetricsResponse{}
	query := url.Values{"duration": []string{ispMetricsDuration}}

	if requestErr := client.getJSON(ctx, ispMetricsPath, query, &response); requestErr != nil {
		return nil, humane.Wrap(requestErr, "The ISP metrics of the UI account could not be read.",
			"ISP metrics are an early-access feature of the Site Manager API; check that the consoles run a current UniFi OS version.",
		)
	}

	metrics := make([]sitemanager.ISPMetrics, 0, len(response.Data))
	for _, entry := range response.Data {
		metrics = append(metrics, entry.metrics())
	}

	return metrics, nil
}

// ConnectorURL returns the base URL of a console's UniFi Network application
// behind the cloud connector.
func (client *Client) ConnectorURL(consoleID string) string {
	return client.baseURL + connectorPrefix + url.PathEscape(consoleID) + connectorSuffix
}

// hostsQuery builds the query of one page of the hosts listing.
func (client *Client) hostsQuery(nextToken string) url.Values {
	query := url.Values{"pageSize": []string{itoa(client.pageSize)}}
	if nextToken != "" {
		query.Set("nextToken", nextToken)
	}

	return query
}
