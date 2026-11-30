package sitemanagerotel_test

import (
	"context"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager/sitemanagerotel"
)

func TestSpans(t *testing.T) {
	t.Parallel()

	failure := humane.New("Boom.", "Try again.")

	cases := []struct {
		name     string
		mock     *mocks.Client
		call     func(client *sitemanagerotel.Client) humane.Error
		spanName string
		status   codes.Code
	}{
		{
			name: "consoles ok", mock: mocks.NewClient(), spanName: "sitemanager.Consoles", status: codes.Unset,
			call: func(client *sitemanagerotel.Client) humane.Error {
				_, err := client.Consoles(context.Background())

				return err
			},
		},
		{
			name:     "consoles failure",
			mock:     &mocks.Client{ConsolesFunc: func(context.Context) ([]api.Console, humane.Error) { return nil, failure }},
			spanName: "sitemanager.Consoles", status: codes.Error,
			call: func(client *sitemanagerotel.Client) humane.Error {
				_, err := client.Consoles(context.Background())

				return err
			},
		},
		{
			name: "metrics ok", mock: mocks.NewClient(), spanName: "sitemanager.ISPMetrics", status: codes.Unset,
			call: func(client *sitemanagerotel.Client) humane.Error {
				_, err := client.ISPMetrics(context.Background())

				return err
			},
		},
		{
			name:     "metrics failure",
			mock:     &mocks.Client{ISPMetricsFunc: func(context.Context) ([]sitemanager.ISPMetrics, humane.Error) { return nil, failure }},
			spanName: "sitemanager.ISPMetrics", status: codes.Error,
			call: func(client *sitemanagerotel.Client) humane.Error {
				_, err := client.ISPMetrics(context.Background())

				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			recorder := tracetest.NewSpanRecorder()
			provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
			client := sitemanagerotel.New(tc.mock, sitemanagerotel.WithTracerProvider(provider), nil)

			err := tc.call(client)
			if (err != nil) != (tc.status == codes.Error) {
				t.Fatalf("error = %v, want failure %v", err, tc.status == codes.Error)
			}

			spans := recorder.Ended()
			if len(spans) != 1 || spans[0].Name() != tc.spanName || spans[0].Status().Code != tc.status {
				t.Fatalf("spans = %+v", spans)
			}
		})
	}
}

func TestDefaultsToNoopAndDelegatesConnectorURL(t *testing.T) {
	t.Parallel()

	mock := mocks.NewClient()
	client := sitemanagerotel.New(mock)

	if _, err := client.Consoles(context.Background()); err != nil {
		t.Fatalf("Consoles() error = %v", err)
	}

	if got, want := client.ConnectorURL("abc"), mocks.DefaultConnectorBase+"abc/proxy/network"; got != want {
		t.Errorf("ConnectorURL() = %q, want %q", got, want)
	}

	calls := mock.Calls()
	if len(calls) != 2 || calls[0].Method != mocks.MethodConsoles || calls[1] != (mocks.Call{Method: mocks.MethodConnectorURL, ConsoleID: "abc"}) {
		t.Errorf("Calls() = %+v", calls)
	}
}
