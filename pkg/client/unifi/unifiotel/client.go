// Package unifiotel wraps a UniFi Network client with OpenTelemetry spans.
//
// The decorator implements the same interface as the client it wraps, so the
// wiring chooses between an instrumented and a bare client without the
// callers noticing. Every call produces one span named "unifi.<Method>".
//
//	client.go   the decorator and its span helpers
//	options.go  the functional options
package unifiotel

import (
	"context"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// TracerName is the instrumentation scope of the spans this package creates.
const TracerName = "github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifiotel"

// The attribute keys set on the spans.
const (
	// AttributeSite is the name of the targeted site.
	AttributeSite = attribute.Key("unifi.site")

	// AttributeDeviceID is the targeted device's integration API identifier.
	AttributeDeviceID = attribute.Key("unifi.device.id")

	// AttributeDeviceMAC is the targeted device's MAC address.
	AttributeDeviceMAC = attribute.Key("unifi.device.mac")

	// AttributeDeviceName is the targeted device's display name.
	AttributeDeviceName = attribute.Key("unifi.device.name")

	// AttributeClientID is the targeted client's integration API identifier.
	AttributeClientID = attribute.Key("unifi.client.id")

	// AttributeClientMAC is the targeted client's MAC address.
	AttributeClientMAC = attribute.Key("unifi.client.mac")

	// AttributeAction is the device or client action performed.
	AttributeAction = attribute.Key("unifi.action")

	// AttributePortIdx is the targeted port number.
	AttributePortIdx = attribute.Key("unifi.port.idx")

	// AttributeResourceKind is the configuration kind of a resource call.
	AttributeResourceKind = attribute.Key("unifi.resource.kind")

	// AttributeResourceID is the identifier of the targeted object.
	AttributeResourceID = attribute.Key("unifi.resource.id")

	// AttributeEventCategory is the event stream a listing selects.
	AttributeEventCategory = attribute.Key("unifi.event.category")

	// AttributeResultCount is the number of items a list call returned.
	AttributeResultCount = attribute.Key("unifi.result.count")
)

// spanPrefix starts every span name.
const spanPrefix = "unifi."

// Client decorates a unifi.Client with one span per call.
type Client struct {
	next   unifi.Client
	tracer trace.Tracer
}

var _ unifi.Client = (*Client)(nil)

// New wraps next so that every call is traced.
func New(next unifi.Client, options ...Option) *Client {
	resolved := resolve(options)

	return &Client{
		next:   next,
		tracer: resolved.tracerProvider.Tracer(TracerName),
	}
}

// start opens the client span of one call.
func (client *Client) start(ctx context.Context, method string, attributes ...attribute.KeyValue) (context.Context, trace.Span) {
	return client.tracer.Start(ctx, spanPrefix+method,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attributes...),
	)
}

// finish records the outcome of a call and ends its span.
func finish(span trace.Span, err humane.Error) {
	defer span.End()

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())

		return
	}

	span.SetStatus(codes.Ok, "")
}

// finishList is finish for calls that return a list.
func finishList(span trace.Span, count int, err humane.Error) {
	if err == nil {
		span.SetAttributes(AttributeResultCount.Int(count))
	}

	finish(span, err)
}

// deviceAttributes describes the site and device a call targets.
func deviceAttributes(site api.Site, device api.Device) []attribute.KeyValue {
	return []attribute.KeyValue{
		AttributeSite.String(site.Name),
		AttributeDeviceID.String(device.ID),
		AttributeDeviceMAC.String(device.MAC),
		AttributeDeviceName.String(device.Name),
	}
}

// resourceAttributes describes the site and kind a resource call targets.
func resourceAttributes(site api.Site, descriptor resource.Descriptor) []attribute.KeyValue {
	return []attribute.KeyValue{
		AttributeSite.String(site.Name),
		AttributeResourceKind.String(string(descriptor.Kind)),
	}
}

// Info implements unifi.Client.
func (client *Client) Info(ctx context.Context) (api.Info, humane.Error) {
	ctx, span := client.start(ctx, "Info")
	info, err := client.next.Info(ctx)
	finish(span, err)

	return info, err
}

// Sites implements unifi.Client.
func (client *Client) Sites(ctx context.Context) ([]api.Site, humane.Error) {
	ctx, span := client.start(ctx, "Sites")
	sites, err := client.next.Sites(ctx)
	finishList(span, len(sites), err)

	return sites, err
}

// Devices implements unifi.Client.
func (client *Client) Devices(ctx context.Context, site api.Site) ([]api.Device, humane.Error) {
	ctx, span := client.start(ctx, "Devices", AttributeSite.String(site.Name))
	devices, err := client.next.Devices(ctx, site)
	finishList(span, len(devices), err)

	return devices, err
}

// DeviceAction implements unifi.Client.
func (client *Client) DeviceAction(ctx context.Context, site api.Site, device api.Device, action api.DeviceAction) humane.Error {
	attributes := append(deviceAttributes(site, device), AttributeAction.String(string(action)))
	ctx, span := client.start(ctx, "DeviceAction", attributes...)
	err := client.next.DeviceAction(ctx, site, device, action)
	finish(span, err)

	return err
}

// SetPort implements unifi.Client.
func (client *Client) SetPort(ctx context.Context, site api.Site, device api.Device, portIdx int, patch api.PortPatch) humane.Error {
	attributes := append(deviceAttributes(site, device), AttributePortIdx.Int(portIdx))
	ctx, span := client.start(ctx, "SetPort", attributes...)
	err := client.next.SetPort(ctx, site, device, portIdx, patch)
	finish(span, err)

	return err
}

// CyclePort implements unifi.Client.
func (client *Client) CyclePort(ctx context.Context, site api.Site, device api.Device, portIdx int) humane.Error {
	attributes := append(deviceAttributes(site, device), AttributePortIdx.Int(portIdx))
	ctx, span := client.start(ctx, "CyclePort", attributes...)
	err := client.next.CyclePort(ctx, site, device, portIdx)
	finish(span, err)

	return err
}

// Clients implements unifi.Client.
func (client *Client) Clients(ctx context.Context, site api.Site) ([]api.Client, humane.Error) {
	ctx, span := client.start(ctx, "Clients", AttributeSite.String(site.Name))
	clients, err := client.next.Clients(ctx, site)
	finishList(span, len(clients), err)

	return clients, err
}

// ClientAction implements unifi.Client.
func (client *Client) ClientAction(ctx context.Context, site api.Site, target api.Client, action api.ClientAction) humane.Error {
	ctx, span := client.start(ctx, "ClientAction",
		AttributeSite.String(site.Name),
		AttributeClientID.String(target.ID),
		AttributeClientMAC.String(target.MAC),
		AttributeAction.String(string(action)),
	)
	err := client.next.ClientAction(ctx, site, target, action)
	finish(span, err)

	return err
}

// Events implements unifi.Client.
func (client *Client) Events(ctx context.Context, site api.Site, query api.EventQuery) ([]api.Event, humane.Error) {
	ctx, span := client.start(ctx, "Events",
		AttributeSite.String(site.Name),
		AttributeEventCategory.String(string(query.Category)),
	)
	events, err := client.next.Events(ctx, site, query)
	finishList(span, len(events), err)

	return events, err
}

// Stats implements unifi.Client.
func (client *Client) Stats(ctx context.Context, site api.Site) (api.SiteStats, humane.Error) {
	ctx, span := client.start(ctx, "Stats", AttributeSite.String(site.Name))
	stats, err := client.next.Stats(ctx, site)
	finish(span, err)

	return stats, err
}

// Admins implements unifi.Client.
func (client *Client) Admins(ctx context.Context, site api.Site) ([]api.Admin, humane.Error) {
	ctx, span := client.start(ctx, "Admins", AttributeSite.String(site.Name))
	admins, err := client.next.Admins(ctx, site)
	finishList(span, len(admins), err)

	return admins, err
}

// ListResources implements unifi.Client.
func (client *Client) ListResources(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	ctx, span := client.start(ctx, "ListResources", resourceAttributes(site, descriptor)...)
	manifests, err := client.next.ListResources(ctx, site, descriptor)
	finishList(span, len(manifests), err)

	return manifests, err
}

// ListResourceSummaries implements unifi.Client.
func (client *Client) ListResourceSummaries(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	ctx, span := client.start(ctx, "ListResourceSummaries", resourceAttributes(site, descriptor)...)
	manifests, err := client.next.ListResourceSummaries(ctx, site, descriptor)
	finishList(span, len(manifests), err)

	return manifests, err
}

// GetResource implements unifi.Client.
func (client *Client) GetResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, id string) (api.Manifest, humane.Error) {
	attributes := append(resourceAttributes(site, descriptor), AttributeResourceID.String(id))
	ctx, span := client.start(ctx, "GetResource", attributes...)
	manifest, err := client.next.GetResource(ctx, site, descriptor, id)
	finish(span, err)

	return manifest, err
}

// CreateResource implements unifi.Client.
func (client *Client) CreateResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error) {
	ctx, span := client.start(ctx, "CreateResource", resourceAttributes(site, descriptor)...)
	created, err := client.next.CreateResource(ctx, site, descriptor, manifest)
	if err == nil {
		span.SetAttributes(AttributeResourceID.String(created.Metadata.ID))
	}
	finish(span, err)

	return created, err
}

// UpdateResource implements unifi.Client.
func (client *Client) UpdateResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error) {
	attributes := append(resourceAttributes(site, descriptor), AttributeResourceID.String(manifest.Metadata.ID))
	ctx, span := client.start(ctx, "UpdateResource", attributes...)
	updated, err := client.next.UpdateResource(ctx, site, descriptor, manifest)
	finish(span, err)

	return updated, err
}

// DeleteResource implements unifi.Client.
func (client *Client) DeleteResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, id string) humane.Error {
	attributes := append(resourceAttributes(site, descriptor), AttributeResourceID.String(id))
	ctx, span := client.start(ctx, "DeleteResource", attributes...)
	err := client.next.DeleteResource(ctx, site, descriptor, id)
	finish(span, err)

	return err
}
