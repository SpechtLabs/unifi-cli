// Package unifi defines the client for a UniFi Network controller.
//
// The interface lives here, next to the types it speaks. Implementations are
// sibling packages, so callers pick the one they need:
//
//	interface.go  the Client interface
//	unifi/        the real client (HTTP, official API first, internal API as fallback)
//	unifiotel/    a decorator that wraps any Client with OpenTelemetry spans
//	mocks/        a hand-written mock for tests
//
// A Client talks to exactly one controller. Every call names the site it
// targets, so one client serves all sites of a multi-site controller.
package unifi

import (
	"context"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// Client is everything unifi-cli does against a UniFi Network controller.
//
// Implementations use the official Network Integration API wherever it
// covers an operation and fall back to the controller's internal API for the
// rest (port configuration, events, statistics, internal resource kinds).
type Client interface {
	// Info returns the controller's application information. It is the
	// cheapest authenticated call and doubles as a connectivity check.
	Info(ctx context.Context) (api.Info, humane.Error)

	// Sites lists the sites the credentials can access.
	Sites(ctx context.Context) ([]api.Site, humane.Error)

	// Devices lists a site's devices including their ports and radios.
	Devices(ctx context.Context, site api.Site) ([]api.Device, humane.Error)

	// DeviceAction performs an action such as a restart on a device.
	DeviceAction(ctx context.Context, site api.Site, device api.Device, action api.DeviceAction) humane.Error

	// SetPort changes the configuration of one port of a device.
	SetPort(ctx context.Context, site api.Site, device api.Device, portIdx int, patch api.PortPatch) humane.Error

	// CyclePort power-cycles the PoE output of one port of a device.
	CyclePort(ctx context.Context, site api.Site, device api.Device, portIdx int) humane.Error

	// Clients lists a site's connected clients.
	Clients(ctx context.Context, site api.Site) ([]api.Client, humane.Error)

	// ClientAction performs an action such as a block on a client.
	ClientAction(ctx context.Context, site api.Site, client api.Client, action api.ClientAction) humane.Error

	// Events lists entries of a site's system log, newest first.
	Events(ctx context.Context, site api.Site, query api.EventQuery) ([]api.Event, humane.Error)

	// Stats returns the data behind a site's dashboard.
	Stats(ctx context.Context, site api.Site) (api.SiteStats, humane.Error)

	// Admins lists the controller's administrators.
	Admins(ctx context.Context, site api.Site) ([]api.Admin, humane.Error)

	// ListResources lists the objects of a configuration kind as manifests.
	ListResources(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error)

	// CreateResource creates an object from a manifest and returns it as
	// stored by the controller.
	CreateResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error)

	// UpdateResource replaces the object identified by manifest.Metadata.ID
	// and returns it as stored by the controller.
	UpdateResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error)

	// DeleteResource deletes the object with the given identifier.
	DeleteResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, id string) humane.Error
}
