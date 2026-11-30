// Package sitemanagerotel wraps any sitemanager.Client with OpenTelemetry
// spans, so callers choose between an instrumented and a bare client.
package sitemanagerotel

import (
	"context"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
)

// tracerName is the instrumentation scope of the spans.
const tracerName = "github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"

var _ sitemanager.Client = (*Client)(nil)

// options holds the dependencies of a Client.
type options struct {
	tracerProvider trace.TracerProvider
}

// Option configures a Client.
type Option func(*options)

// WithTracerProvider supplies the provider the spans are recorded with. The
// default records nothing.
func WithTracerProvider(tracerProvider trace.TracerProvider) Option {
	return func(options *options) { options.tracerProvider = tracerProvider }
}

// Client is a sitemanager.Client that records one span per call.
type Client struct {
	next   sitemanager.Client
	tracer trace.Tracer
}

// New wraps next with spans.
func New(next sitemanager.Client, optionFunctions ...Option) *Client {
	resolved := options{}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	if resolved.tracerProvider == nil {
		resolved.tracerProvider = noop.NewTracerProvider()
	}

	return &Client{next: next, tracer: resolved.tracerProvider.Tracer(tracerName)}
}

// Consoles lists the consoles of the account inside a span.
func (client *Client) Consoles(ctx context.Context) ([]api.Console, humane.Error) {
	ctx, span := client.tracer.Start(ctx, "sitemanager.Consoles", trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()

	consoles, callErr := client.next.Consoles(ctx)
	if callErr != nil {
		recordError(span, callErr)

		return nil, callErr
	}

	span.SetAttributes(attribute.Int("unifi.consoles.count", len(consoles)))

	return consoles, nil
}

// ISPMetrics returns the internet connectivity history inside a span.
func (client *Client) ISPMetrics(ctx context.Context) ([]sitemanager.ISPMetrics, humane.Error) {
	ctx, span := client.tracer.Start(ctx, "sitemanager.ISPMetrics", trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()

	metrics, callErr := client.next.ISPMetrics(ctx)
	if callErr != nil {
		recordError(span, callErr)

		return nil, callErr
	}

	span.SetAttributes(attribute.Int("unifi.isp_metrics.count", len(metrics)))

	return metrics, nil
}

// ConnectorURL delegates without a span, because it performs no I/O.
func (client *Client) ConnectorURL(consoleID string) string {
	return client.next.ConnectorURL(consoleID)
}

// recordError marks a span as failed.
func recordError(span trace.Span, callErr humane.Error) {
	span.RecordError(callErr)
	span.SetStatus(codes.Error, callErr.Error())
}
