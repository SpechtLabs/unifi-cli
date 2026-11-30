// Package mocks holds the hand-written mock of the UniFi Network client.
//
// A zero-value Client answers every call with empty results. NewClient
// returns one pre-loaded with a small coherent data set, so command and view
// tests have data without setup. Every method can be replaced through its
// XFunc field, and every call is recorded.
//
//	client.go   the mock, its overrides and its recorded calls
//	fixture.go  the default data set behind NewClient
package mocks

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// The method names recorded in Call.Method.
const (
	MethodInfo           = "Info"
	MethodSites          = "Sites"
	MethodDevices        = "Devices"
	MethodDeviceAction   = "DeviceAction"
	MethodSetPort        = "SetPort"
	MethodCyclePort      = "CyclePort"
	MethodClients        = "Clients"
	MethodClientAction   = "ClientAction"
	MethodEvents         = "Events"
	MethodStats          = "Stats"
	MethodAdmins         = "Admins"
	MethodListResources  = "ListResources"
	MethodListSummaries  = "ListResourceSummaries"
	MethodGetResource    = "GetResource"
	MethodCreateResource = "CreateResource"
	MethodUpdateResource = "UpdateResource"
	MethodDeleteResource = "DeleteResource"
)

// defaultEventLimit is the number of events returned when a query sets no
// limit, mirroring the real client.
const defaultEventLimit = 100

// Call is one recorded invocation of the mock. Only the fields that the
// method takes are set.
type Call struct {
	// Method is the name of the invoked method, one of the Method constants.
	Method string

	// Site is the site argument.
	Site api.Site

	// Device is the device argument.
	Device api.Device

	// Client is the client argument.
	Client api.Client

	// PortIdx is the port number argument.
	PortIdx int

	// DeviceAction is the device action argument.
	DeviceAction api.DeviceAction

	// ClientAction is the client action argument.
	ClientAction api.ClientAction

	// PortPatch is the port patch argument.
	PortPatch api.PortPatch

	// EventQuery is the event query argument.
	EventQuery api.EventQuery

	// Kind is the kind of the descriptor argument.
	Kind api.Kind

	// Manifest is the manifest argument.
	Manifest api.Manifest

	// ID is the identifier argument of GetResource and DeleteResource.
	ID string
}

// Client is a mock of unifi.Client. Set an XFunc field to take over a method;
// otherwise the method answers from the result fields. Calls are recorded
// either way.
type Client struct {
	// InfoFunc overrides Info.
	InfoFunc func(ctx context.Context) (api.Info, humane.Error)

	// SitesFunc overrides Sites.
	SitesFunc func(ctx context.Context) ([]api.Site, humane.Error)

	// DevicesFunc overrides Devices.
	DevicesFunc func(ctx context.Context, site api.Site) ([]api.Device, humane.Error)

	// DeviceActionFunc overrides DeviceAction.
	DeviceActionFunc func(ctx context.Context, site api.Site, device api.Device, action api.DeviceAction) humane.Error

	// SetPortFunc overrides SetPort.
	SetPortFunc func(ctx context.Context, site api.Site, device api.Device, portIdx int, patch api.PortPatch) humane.Error

	// CyclePortFunc overrides CyclePort.
	CyclePortFunc func(ctx context.Context, site api.Site, device api.Device, portIdx int) humane.Error

	// ClientsFunc overrides Clients.
	ClientsFunc func(ctx context.Context, site api.Site) ([]api.Client, humane.Error)

	// ClientActionFunc overrides ClientAction.
	ClientActionFunc func(ctx context.Context, site api.Site, client api.Client, action api.ClientAction) humane.Error

	// EventsFunc overrides Events.
	EventsFunc func(ctx context.Context, site api.Site, query api.EventQuery) ([]api.Event, humane.Error)

	// StatsFunc overrides Stats.
	StatsFunc func(ctx context.Context, site api.Site) (api.SiteStats, humane.Error)

	// AdminsFunc overrides Admins.
	AdminsFunc func(ctx context.Context, site api.Site) ([]api.Admin, humane.Error)

	// ListResourcesFunc overrides ListResources.
	ListResourcesFunc func(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error)

	// ListResourceSummariesFunc overrides ListResourceSummaries.
	ListResourceSummariesFunc func(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error)

	// GetResourceFunc overrides GetResource.
	GetResourceFunc func(ctx context.Context, site api.Site, descriptor resource.Descriptor, id string) (api.Manifest, humane.Error)

	// CreateResourceFunc overrides CreateResource.
	CreateResourceFunc func(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error)

	// UpdateResourceFunc overrides UpdateResource.
	UpdateResourceFunc func(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error)

	// DeleteResourceFunc overrides DeleteResource.
	DeleteResourceFunc func(ctx context.Context, site api.Site, descriptor resource.Descriptor, id string) humane.Error

	// InfoResult is what Info returns.
	InfoResult api.Info

	// SitesResult is what Sites returns.
	SitesResult []api.Site

	// DevicesResult is what Devices returns. SetPort patches it.
	DevicesResult []api.Device

	// ClientsResult is what Clients returns. Block and unblock actions
	// update it.
	ClientsResult []api.Client

	// EventsResult is what Events filters and returns.
	EventsResult []api.Event

	// StatsResult is what Stats returns.
	StatsResult api.SiteStats

	// AdminsResult is what Admins returns.
	AdminsResult []api.Admin

	// Resources holds the manifests per kind that the resource methods read
	// and write.
	Resources map[api.Kind][]api.Manifest

	// Err, when set, is returned by every method that is not overridden.
	Err humane.Error

	mutex  sync.Mutex
	calls  []Call
	nextID int
}

var _ unifi.Client = (*Client)(nil)

// Calls returns a copy of the recorded calls in invocation order.
func (client *Client) Calls() []Call {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	return slices.Clone(client.calls)
}

// CallCount returns how often the named method was invoked.
func (client *Client) CallCount(method string) int {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	count := 0
	for _, call := range client.calls {
		if call.Method == method {
			count++
		}
	}

	return count
}

// ResetCalls forgets the recorded calls.
func (client *Client) ResetCalls() {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	client.calls = nil
}

// record appends a call to the log.
func (client *Client) record(call Call) {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	client.calls = append(client.calls, call)
}

// Info implements unifi.Client.
func (client *Client) Info(ctx context.Context) (api.Info, humane.Error) {
	client.record(Call{Method: MethodInfo})
	if client.InfoFunc != nil {
		return client.InfoFunc(ctx)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return api.Info{}, client.Err
	}

	return client.InfoResult, nil
}

// Sites implements unifi.Client.
func (client *Client) Sites(ctx context.Context) ([]api.Site, humane.Error) {
	client.record(Call{Method: MethodSites})
	if client.SitesFunc != nil {
		return client.SitesFunc(ctx)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return nil, client.Err
	}

	return slices.Clone(client.SitesResult), nil
}

// Devices implements unifi.Client.
func (client *Client) Devices(ctx context.Context, site api.Site) ([]api.Device, humane.Error) {
	client.record(Call{Method: MethodDevices, Site: site})
	if client.DevicesFunc != nil {
		return client.DevicesFunc(ctx, site)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return nil, client.Err
	}

	return cloneDevices(client.DevicesResult), nil
}

// DeviceAction implements unifi.Client. The default only records the call.
func (client *Client) DeviceAction(ctx context.Context, site api.Site, device api.Device, action api.DeviceAction) humane.Error {
	client.record(Call{Method: MethodDeviceAction, Site: site, Device: device, DeviceAction: action})
	if client.DeviceActionFunc != nil {
		return client.DeviceActionFunc(ctx, site, device, action)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	return client.Err
}

// SetPort implements unifi.Client. The default applies the patch to the
// matching port in DevicesResult, when there is one.
func (client *Client) SetPort(ctx context.Context, site api.Site, device api.Device, portIdx int, patch api.PortPatch) humane.Error {
	client.record(Call{Method: MethodSetPort, Site: site, Device: device, PortIdx: portIdx, PortPatch: patch})
	if client.SetPortFunc != nil {
		return client.SetPortFunc(ctx, site, device, portIdx, patch)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return client.Err
	}

	port := findPort(client.DevicesResult, device, portIdx)
	if port != nil {
		applyPortPatch(port, patch)
	}

	return nil
}

// CyclePort implements unifi.Client. The default only records the call.
func (client *Client) CyclePort(ctx context.Context, site api.Site, device api.Device, portIdx int) humane.Error {
	client.record(Call{Method: MethodCyclePort, Site: site, Device: device, PortIdx: portIdx})
	if client.CyclePortFunc != nil {
		return client.CyclePortFunc(ctx, site, device, portIdx)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	return client.Err
}

// Clients implements unifi.Client.
func (client *Client) Clients(ctx context.Context, site api.Site) ([]api.Client, humane.Error) {
	client.record(Call{Method: MethodClients, Site: site})
	if client.ClientsFunc != nil {
		return client.ClientsFunc(ctx, site)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return nil, client.Err
	}

	return slices.Clone(client.ClientsResult), nil
}

// ClientAction implements unifi.Client. The default records the call and
// reflects block and unblock in ClientsResult.
func (client *Client) ClientAction(ctx context.Context, site api.Site, target api.Client, action api.ClientAction) humane.Error {
	client.record(Call{Method: MethodClientAction, Site: site, Client: target, ClientAction: action})
	if client.ClientActionFunc != nil {
		return client.ClientActionFunc(ctx, site, target, action)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return client.Err
	}

	applyClientAction(client.ClientsResult, target, action)

	return nil
}

// Events implements unifi.Client. The default applies the query's category,
// since and limit to EventsResult and returns the newest events first.
func (client *Client) Events(ctx context.Context, site api.Site, query api.EventQuery) ([]api.Event, humane.Error) {
	client.record(Call{Method: MethodEvents, Site: site, EventQuery: query})
	if client.EventsFunc != nil {
		return client.EventsFunc(ctx, site, query)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return nil, client.Err
	}

	return filterEvents(client.EventsResult, query), nil
}

// Stats implements unifi.Client.
func (client *Client) Stats(ctx context.Context, site api.Site) (api.SiteStats, humane.Error) {
	client.record(Call{Method: MethodStats, Site: site})
	if client.StatsFunc != nil {
		return client.StatsFunc(ctx, site)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return api.SiteStats{}, client.Err
	}

	return cloneStats(client.StatsResult), nil
}

// Admins implements unifi.Client.
func (client *Client) Admins(ctx context.Context, site api.Site) ([]api.Admin, humane.Error) {
	client.record(Call{Method: MethodAdmins, Site: site})
	if client.AdminsFunc != nil {
		return client.AdminsFunc(ctx, site)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return nil, client.Err
	}

	return slices.Clone(client.AdminsResult), nil
}

// ListResources implements unifi.Client. The default returns copies of the
// manifests stored under the descriptor's kind.
func (client *Client) ListResources(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	client.record(Call{Method: MethodListResources, Site: site, Kind: descriptor.Kind})
	if client.ListResourcesFunc != nil {
		return client.ListResourcesFunc(ctx, site, descriptor)
	}

	return client.storedResources(descriptor)
}

// ListResourceSummaries implements unifi.Client. The default returns the
// same copies as ListResources: the mock stores whole manifests and does
// not model the shorter summaries of the official API.
func (client *Client) ListResourceSummaries(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	client.record(Call{Method: MethodListSummaries, Site: site, Kind: descriptor.Kind})
	if client.ListResourceSummariesFunc != nil {
		return client.ListResourceSummariesFunc(ctx, site, descriptor)
	}

	return client.storedResources(descriptor)
}

// GetResource implements unifi.Client. The default returns a copy of the
// stored manifest that has the given identifier.
func (client *Client) GetResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, id string) (api.Manifest, humane.Error) {
	client.record(Call{Method: MethodGetResource, Site: site, Kind: descriptor.Kind, ID: id})
	if client.GetResourceFunc != nil {
		return client.GetResourceFunc(ctx, site, descriptor, id)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return api.Manifest{}, client.Err
	}

	index := indexOfManifest(client.Resources[descriptor.Kind], id)
	if index < 0 {
		return api.Manifest{}, notFound(descriptor, id)
	}

	return cloneManifest(client.Resources[descriptor.Kind][index]), nil
}

// storedResources returns copies of the manifests stored under a kind.
func (client *Client) storedResources(descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return nil, client.Err
	}

	stored := client.Resources[descriptor.Kind]
	manifests := make([]api.Manifest, 0, len(stored))
	for _, manifest := range stored {
		manifests = append(manifests, cloneManifest(manifest))
	}

	return manifests, nil
}

// CreateResource implements unifi.Client. The default stores the manifest
// under the descriptor's kind and assigns an identifier when it has none.
func (client *Client) CreateResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error) {
	client.record(Call{Method: MethodCreateResource, Site: site, Kind: descriptor.Kind, Manifest: manifest})
	if client.CreateResourceFunc != nil {
		return client.CreateResourceFunc(ctx, site, descriptor, manifest)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return api.Manifest{}, client.Err
	}

	stored := cloneManifest(manifest)
	stored.APIVersion = api.APIVersion
	stored.Kind = descriptor.Kind
	if stored.Metadata.ID == "" {
		client.nextID++
		stored.Metadata.ID = fmt.Sprintf("mock-%d", client.nextID)
	}
	if stored.Metadata.Site == "" {
		stored.Metadata.Site = site.Name
	}

	if client.Resources == nil {
		client.Resources = map[api.Kind][]api.Manifest{}
	}
	client.Resources[descriptor.Kind] = append(client.Resources[descriptor.Kind], stored)

	return cloneManifest(stored), nil
}

// UpdateResource implements unifi.Client. The default replaces the stored
// manifest that has the same identifier.
func (client *Client) UpdateResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error) {
	client.record(Call{Method: MethodUpdateResource, Site: site, Kind: descriptor.Kind, Manifest: manifest})
	if client.UpdateResourceFunc != nil {
		return client.UpdateResourceFunc(ctx, site, descriptor, manifest)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return api.Manifest{}, client.Err
	}

	index := indexOfManifest(client.Resources[descriptor.Kind], manifest.Metadata.ID)
	if index < 0 {
		return api.Manifest{}, notFound(descriptor, manifest.Metadata.ID)
	}

	stored := cloneManifest(manifest)
	stored.APIVersion = api.APIVersion
	stored.Kind = descriptor.Kind
	if stored.Metadata.Site == "" {
		stored.Metadata.Site = site.Name
	}
	client.Resources[descriptor.Kind][index] = stored

	return cloneManifest(stored), nil
}

// DeleteResource implements unifi.Client. The default removes the stored
// manifest that has the given identifier.
func (client *Client) DeleteResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, id string) humane.Error {
	client.record(Call{Method: MethodDeleteResource, Site: site, Kind: descriptor.Kind, ID: id})
	if client.DeleteResourceFunc != nil {
		return client.DeleteResourceFunc(ctx, site, descriptor, id)
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.Err != nil {
		return client.Err
	}

	index := indexOfManifest(client.Resources[descriptor.Kind], id)
	if index < 0 {
		return notFound(descriptor, id)
	}

	client.Resources[descriptor.Kind] = slices.Delete(client.Resources[descriptor.Kind], index, index+1)

	return nil
}

// notFound is the error the resource methods return for an unknown identifier.
func notFound(descriptor resource.Descriptor, id string) humane.Error {
	return humane.New(
		fmt.Sprintf("The mock holds no %s with the ID %q.", descriptor.Kind, id),
		"List the objects of the kind first and use an ID from that listing.",
		"Seed the mock's Resources field with the object the test expects.",
	)
}

// indexOfManifest finds the manifest with the given identifier.
func indexOfManifest(manifests []api.Manifest, id string) int {
	return slices.IndexFunc(manifests, func(manifest api.Manifest) bool {
		return manifest.Metadata.ID == id
	})
}

// findPort locates a port of the device matching by ID or MAC.
func findPort(devices []api.Device, device api.Device, portIdx int) *api.Port {
	for deviceIndex := range devices {
		candidate := &devices[deviceIndex]
		if !sameDevice(*candidate, device) {
			continue
		}

		for portIndex := range candidate.Ports {
			if candidate.Ports[portIndex].Idx == portIdx {
				return &candidate.Ports[portIndex]
			}
		}
	}

	return nil
}

// sameDevice reports whether two devices share an ID or a MAC address.
func sameDevice(left api.Device, right api.Device) bool {
	if left.ID != "" && left.ID == right.ID {
		return true
	}

	return left.MAC != "" && left.MAC == right.MAC
}

// applyPortPatch copies the set fields of a patch onto a port.
func applyPortPatch(port *api.Port, patch api.PortPatch) {
	if patch.Name != nil {
		port.Name = *patch.Name
	}
	if patch.PoEMode != nil {
		port.PoEMode = *patch.PoEMode
	}
	if patch.Enabled != nil {
		port.Enabled = *patch.Enabled
	}
	if patch.Profile != nil {
		port.Profile = *patch.Profile
	}
	if patch.NativeNetwork != nil {
		port.NativeNetwork = *patch.NativeNetwork
	}
}

// applyClientAction reflects block and unblock on the stored clients.
func applyClientAction(clients []api.Client, target api.Client, action api.ClientAction) {
	if action != api.ClientActionBlock && action != api.ClientActionUnblock {
		return
	}

	for index := range clients {
		if !sameClient(clients[index], target) {
			continue
		}

		clients[index].Blocked = action == api.ClientActionBlock
		clients[index].Online = action == api.ClientActionUnblock
	}
}

// sameClient reports whether two clients share an ID or a MAC address.
func sameClient(left api.Client, right api.Client) bool {
	if left.ID != "" && left.ID == right.ID {
		return true
	}

	return left.MAC != "" && left.MAC == right.MAC
}

// filterEvents applies a query and returns the newest events first.
func filterEvents(events []api.Event, query api.EventQuery) []api.Event {
	limit := query.Limit
	if limit <= 0 {
		limit = defaultEventLimit
	}

	filtered := make([]api.Event, 0, len(events))
	for _, event := range events {
		if query.Category != api.CategoryAll && event.Category != query.Category {
			continue
		}
		if !query.Since.IsZero() && event.Time.Before(query.Since) {
			continue
		}

		filtered = append(filtered, event)
	}

	slices.SortStableFunc(filtered, func(left api.Event, right api.Event) int {
		return right.Time.Compare(left.Time)
	})

	if len(filtered) > limit {
		filtered = filtered[:limit]
	}

	return filtered
}

// cloneDevices copies devices including their ports, radios and uplinks.
func cloneDevices(devices []api.Device) []api.Device {
	cloned := slices.Clone(devices)
	for index := range cloned {
		cloned[index].Ports = slices.Clone(cloned[index].Ports)
		cloned[index].Radios = slices.Clone(cloned[index].Radios)
		if cloned[index].Uplink != nil {
			uplink := *cloned[index].Uplink
			cloned[index].Uplink = &uplink
		}
	}

	return cloned
}

// cloneStats copies site statistics including their series.
func cloneStats(stats api.SiteStats) api.SiteStats {
	return api.SiteStats{
		Health:          slices.Clone(stats.Health),
		WANs:            slices.Clone(stats.WANs),
		Download:        slices.Clone(stats.Download),
		Upload:          slices.Clone(stats.Upload),
		Latency:         slices.Clone(stats.Latency),
		ClientCount:     slices.Clone(stats.ClientCount),
		TopApplications: slices.Clone(stats.TopApplications),
	}
}

// cloneManifest copies a manifest including its spec tree and annotations.
func cloneManifest(manifest api.Manifest) api.Manifest {
	cloned := manifest
	if manifest.Spec != nil {
		cloned.Spec = cloneMap(manifest.Spec)
	}
	if manifest.Metadata.Annotations != nil {
		cloned.Metadata.Annotations = maps.Clone(manifest.Metadata.Annotations)
	}

	return cloned
}

// specification is the spec tree of a manifest.
type specification = map[string]any

// cloneMap copies a JSON-style object tree.
func cloneMap(source specification) specification {
	cloned := make(specification, len(source))

	for key, value := range source {
		switch typed := value.(type) {
		case map[string]any:
			cloned[key] = cloneMap(typed)
		case []any:
			cloned[key] = cloneList(typed)
		default:
			cloned[key] = value
		}
	}

	return cloned
}

// cloneList copies a JSON-style list.
func cloneList(source []any) []any {
	cloned := make([]any, len(source))

	for index, value := range source {
		switch typed := value.(type) {
		case map[string]any:
			cloned[index] = cloneMap(typed)
		case []any:
			cloned[index] = cloneList(typed)
		default:
			cloned[index] = value
		}
	}

	return cloned
}
