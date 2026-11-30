package unifiotel_test

import (
	"context"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifiotel"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// methodCase drives one interface method through the decorator.
type methodCase struct {
	method         string
	call           func(ctx context.Context, client unifi.Client) humane.Error
	wantAttributes map[attribute.Key]attribute.Value
	wantCount      int
	hasCount       bool
}

func methodCases(t *testing.T) []methodCase {
	t.Helper()

	site := mocks.DefaultSite()
	device := api.Device{ID: "dev-1", MAC: mocks.SwitchMAC, Name: "Core Switch"}
	target := api.Client{ID: "cli-1", MAC: "02:42:ac:10:00:0a"}
	network, found := resource.Builtin().Lookup(string(resource.KindNetwork))
	if !found {
		t.Fatalf("the Network kind is missing from the registry")
	}

	siteOnly := map[attribute.Key]attribute.Value{unifiotel.AttributeSite: attribute.StringValue("Default")}
	deviceAttributes := func(extra attribute.Key, value attribute.Value) map[attribute.Key]attribute.Value {
		return map[attribute.Key]attribute.Value{
			unifiotel.AttributeSite:       attribute.StringValue("Default"),
			unifiotel.AttributeDeviceID:   attribute.StringValue("dev-1"),
			unifiotel.AttributeDeviceMAC:  attribute.StringValue(mocks.SwitchMAC),
			unifiotel.AttributeDeviceName: attribute.StringValue("Core Switch"),
			extra:                         value,
		}
	}
	kindAttributes := func(id string) map[attribute.Key]attribute.Value {
		attributes := map[attribute.Key]attribute.Value{
			unifiotel.AttributeSite:         attribute.StringValue("Default"),
			unifiotel.AttributeResourceKind: attribute.StringValue("Network"),
		}
		if id != "" {
			attributes[unifiotel.AttributeResourceID] = attribute.StringValue(id)
		}

		return attributes
	}

	const existingID = "0e7a0000-0000-4000-8000-000000000010"

	return []methodCase{
		{method: "Info", call: func(ctx context.Context, client unifi.Client) humane.Error {
			_, err := client.Info(ctx)
			return err
		}},
		{method: "Sites", hasCount: true, wantCount: 1, call: func(ctx context.Context, client unifi.Client) humane.Error {
			_, err := client.Sites(ctx)
			return err
		}},
		{method: "Devices", hasCount: true, wantCount: 3, wantAttributes: siteOnly, call: func(ctx context.Context, client unifi.Client) humane.Error {
			_, err := client.Devices(ctx, site)
			return err
		}},
		{
			method:         "DeviceAction",
			wantAttributes: deviceAttributes(unifiotel.AttributeAction, attribute.StringValue("restart")),
			call: func(ctx context.Context, client unifi.Client) humane.Error {
				return client.DeviceAction(ctx, site, device, api.DeviceActionRestart)
			},
		},
		{
			method:         "SetPort",
			wantAttributes: deviceAttributes(unifiotel.AttributePortIdx, attribute.IntValue(4)),
			call: func(ctx context.Context, client unifi.Client) humane.Error {
				return client.SetPort(ctx, site, device, 4, api.PortPatch{})
			},
		},
		{
			method:         "CyclePort",
			wantAttributes: deviceAttributes(unifiotel.AttributePortIdx, attribute.IntValue(2)),
			call: func(ctx context.Context, client unifi.Client) humane.Error {
				return client.CyclePort(ctx, site, device, 2)
			},
		},
		{method: "Clients", hasCount: true, wantCount: 5, wantAttributes: siteOnly, call: func(ctx context.Context, client unifi.Client) humane.Error {
			_, err := client.Clients(ctx, site)
			return err
		}},
		{
			method: "ClientAction",
			wantAttributes: map[attribute.Key]attribute.Value{
				unifiotel.AttributeSite:      attribute.StringValue("Default"),
				unifiotel.AttributeClientID:  attribute.StringValue("cli-1"),
				unifiotel.AttributeClientMAC: attribute.StringValue("02:42:ac:10:00:0a"),
				unifiotel.AttributeAction:    attribute.StringValue("block"),
			},
			call: func(ctx context.Context, client unifi.Client) humane.Error {
				return client.ClientAction(ctx, site, target, api.ClientActionBlock)
			},
		},
		{
			method: "Events", hasCount: true, wantCount: 1,
			wantAttributes: map[attribute.Key]attribute.Value{
				unifiotel.AttributeSite:          attribute.StringValue("Default"),
				unifiotel.AttributeEventCategory: attribute.StringValue("security"),
			},
			call: func(ctx context.Context, client unifi.Client) humane.Error {
				_, err := client.Events(ctx, site, api.EventQuery{Category: api.CategorySecurity})
				return err
			},
		},
		{method: "Stats", wantAttributes: siteOnly, call: func(ctx context.Context, client unifi.Client) humane.Error {
			_, err := client.Stats(ctx, site)
			return err
		}},
		{method: "Admins", hasCount: true, wantCount: 2, wantAttributes: siteOnly, call: func(ctx context.Context, client unifi.Client) humane.Error {
			_, err := client.Admins(ctx, site)
			return err
		}},
		{method: "ListResources", hasCount: true, wantCount: 3, wantAttributes: kindAttributes(""), call: func(ctx context.Context, client unifi.Client) humane.Error {
			_, err := client.ListResources(ctx, site, network)
			return err
		}},
		{method: "ListResourceSummaries", hasCount: true, wantCount: 3, wantAttributes: kindAttributes(""), call: func(ctx context.Context, client unifi.Client) humane.Error {
			_, err := client.ListResourceSummaries(ctx, site, network)
			return err
		}},
		{method: "GetResource", wantAttributes: kindAttributes(existingID), call: func(ctx context.Context, client unifi.Client) humane.Error {
			_, err := client.GetResource(ctx, site, network, existingID)
			return err
		}},
		{method: "CreateResource", wantAttributes: kindAttributes("mock-1"), call: func(ctx context.Context, client unifi.Client) humane.Error {
			_, err := client.CreateResource(ctx, site, network, api.Manifest{Metadata: api.Metadata{Name: "Servers"}})
			return err
		}},
		{method: "UpdateResource", wantAttributes: kindAttributes(existingID), call: func(ctx context.Context, client unifi.Client) humane.Error {
			_, err := client.UpdateResource(ctx, site, network, api.Manifest{Metadata: api.Metadata{Name: "Trusted", ID: existingID}})
			return err
		}},
		{method: "DeleteResource", wantAttributes: kindAttributes(existingID), call: func(ctx context.Context, client unifi.Client) humane.Error {
			return client.DeleteResource(ctx, site, network, existingID)
		}},
	}
}

func newRecordedClient(next unifi.Client) (*unifiotel.Client, *tracetest.SpanRecorder) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))

	return unifiotel.New(next, unifiotel.WithTracerProvider(provider)), recorder
}

func attributeMap(span sdktrace.ReadOnlySpan) map[attribute.Key]attribute.Value {
	attributes := map[attribute.Key]attribute.Value{}
	for _, keyValue := range span.Attributes() {
		attributes[keyValue.Key] = keyValue.Value
	}

	return attributes
}

func singleSpan(t *testing.T, recorder *tracetest.SpanRecorder) sdktrace.ReadOnlySpan {
	t.Helper()

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("recorded %d spans, want 1", len(spans))
	}

	return spans[0]
}

func TestSpansOnSuccess(t *testing.T) {
	for _, tc := range methodCases(t) {
		t.Run(tc.method, func(t *testing.T) {
			mock := mocks.NewClient()
			client, recorder := newRecordedClient(mock)

			if err := tc.call(context.Background(), client); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			span := singleSpan(t, recorder)
			if span.Name() != "unifi."+tc.method {
				t.Errorf("span name = %q, want %q", span.Name(), "unifi."+tc.method)
			}
			if span.SpanKind() != trace.SpanKindClient {
				t.Errorf("span kind = %v, want client", span.SpanKind())
			}
			if span.Status().Code != codes.Ok {
				t.Errorf("status = %v, want Ok", span.Status().Code)
			}
			if span.InstrumentationScope().Name != unifiotel.TracerName {
				t.Errorf("scope = %q, want %q", span.InstrumentationScope().Name, unifiotel.TracerName)
			}

			attributes := attributeMap(span)
			for key, want := range tc.wantAttributes {
				if got, found := attributes[key]; !found || got != want {
					t.Errorf("attribute %q = %v (found %v), want %v", key, got.String(), found, want.String())
				}
			}

			count, found := attributes[unifiotel.AttributeResultCount]
			if found != tc.hasCount {
				t.Fatalf("result count present = %v, want %v", found, tc.hasCount)
			}
			if tc.hasCount && count.AsInt64() != int64(tc.wantCount) {
				t.Errorf("result count = %d, want %d", count.AsInt64(), tc.wantCount)
			}

			if mock.CallCount(tc.method) != 1 {
				t.Errorf("the wrapped client saw %d calls to %s, want 1", mock.CallCount(tc.method), tc.method)
			}
		})
	}
}

func TestSpansOnError(t *testing.T) {
	failure := humane.New("The controller is unreachable.", "Check the address with `unifi ctx get`.")

	for _, tc := range methodCases(t) {
		t.Run(tc.method, func(t *testing.T) {
			mock := mocks.NewClient()
			mock.Err = failure
			client, recorder := newRecordedClient(mock)

			err := tc.call(context.Background(), client)
			if err != failure {
				t.Fatalf("got %v, want the wrapped client's error unchanged", err)
			}

			span := singleSpan(t, recorder)
			if span.Name() != "unifi."+tc.method {
				t.Errorf("span name = %q, want %q", span.Name(), "unifi."+tc.method)
			}
			if span.Status().Code != codes.Error {
				t.Errorf("status = %v, want Error", span.Status().Code)
			}
			if span.Status().Description != failure.Error() {
				t.Errorf("status description = %q, want %q", span.Status().Description, failure.Error())
			}
			if len(span.Events()) != 1 || span.Events()[0].Name != "exception" {
				t.Errorf("the error was not recorded as an exception event: %+v", span.Events())
			}
			if _, found := attributeMap(span)[unifiotel.AttributeResultCount]; found {
				t.Errorf("a failed call must not report a result count")
			}
		})
	}
}

func TestContextCarriesSpan(t *testing.T) {
	mock := mocks.NewClient()
	seen := trace.SpanContext{}
	mock.InfoFunc = func(ctx context.Context) (api.Info, humane.Error) {
		seen = trace.SpanContextFromContext(ctx)

		return api.Info{}, nil
	}
	client, recorder := newRecordedClient(mock)

	if _, err := client.Info(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	span := singleSpan(t, recorder)
	if !seen.IsValid() || seen.SpanID() != span.SpanContext().SpanID() {
		t.Errorf("the wrapped client did not receive the span's context")
	}
}

func TestDefaultProviderIsNoop(t *testing.T) {
	cases := []struct {
		name    string
		options []unifiotel.Option
	}{
		{name: "no options"},
		{name: "nil provider", options: []unifiotel.Option{unifiotel.WithTracerProvider(nil)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := unifiotel.New(mocks.NewClient(), tc.options...)

			sites, err := client.Sites(context.Background())
			if err != nil || len(sites) != 1 {
				t.Fatalf("Sites() = %v, %v", sites, err)
			}
		})
	}
}
