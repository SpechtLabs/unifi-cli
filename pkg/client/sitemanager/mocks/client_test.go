package mocks_test

import (
	"context"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager/mocks"
)

func TestClient(t *testing.T) {
	t.Parallel()

	failure := humane.New("Boom.", "Try again.")

	cases := []struct {
		name         string
		client       *mocks.Client
		wantConsoles int
		wantMetrics  int
		wantURL      string
		wantErr      bool
	}{
		{name: "defaults", client: mocks.NewClient(), wantConsoles: 2, wantMetrics: 1, wantURL: "https://api.ui.com/v1/connector/consoles/id/proxy/network"},
		{
			name: "overrides",
			client: &mocks.Client{
				ConsolesFunc:     func(context.Context) ([]api.Console, humane.Error) { return []api.Console{{ID: "one"}}, nil },
				ISPMetricsFunc:   func(context.Context) ([]sitemanager.ISPMetrics, humane.Error) { return nil, nil },
				ConnectorURLFunc: func(consoleID string) string { return "custom/" + consoleID },
			},
			wantConsoles: 1, wantURL: "custom/id",
		},
		{
			name: "failures",
			client: &mocks.Client{
				ConsolesFunc:   func(context.Context) ([]api.Console, humane.Error) { return nil, failure },
				ISPMetricsFunc: func(context.Context) ([]sitemanager.ISPMetrics, humane.Error) { return nil, failure },
			},
			wantErr: true, wantURL: "https://api.ui.com/v1/connector/consoles/id/proxy/network",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			consoles, consolesErr := tc.client.Consoles(context.Background())
			metrics, metricsErr := tc.client.ISPMetrics(context.Background())
			connectorURL := tc.client.ConnectorURL("id")

			if (consolesErr != nil) != tc.wantErr || (metricsErr != nil) != tc.wantErr {
				t.Fatalf("errors = %v, %v; want failure %v", consolesErr, metricsErr, tc.wantErr)
			}

			if len(consoles) != tc.wantConsoles || len(metrics) != tc.wantMetrics || connectorURL != tc.wantURL {
				t.Errorf("got %d consoles, %d metrics, url %q", len(consoles), len(metrics), connectorURL)
			}

			calls := tc.client.Calls()
			if len(calls) != 3 || calls[0].Method != mocks.MethodConsoles || calls[1].Method != mocks.MethodISPMetrics ||
				calls[2] != (mocks.Call{Method: mocks.MethodConnectorURL, ConsoleID: "id"}) {
				t.Errorf("Calls() = %+v", calls)
			}
		})
	}
}
