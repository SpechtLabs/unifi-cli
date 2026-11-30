// Package dashboard is the data side of the dashboard: everything the
// widgets draw, gathered into one Snapshot, free of rendering.
//
//	interface.go  the Snapshot and the Loader interface
//	progress.go   per-part loading states, merging partial snapshots, backoff
//	cache.go      the SnapshotCache interface for stale-while-revalidate
//	history.go    the rolling history of live samples across refreshes
//	loader/       the real loader, fetching every part concurrently
//	mocks/        a hand-written mock for tests
//
// A Snapshot is assembled from several controller calls. A call that fails
// does not fail the snapshot: its part stays empty and the failure is noted
// in Snapshot.Errors, so one broken source degrades one widget instead of the
// whole screen.
package dashboard

import (
	"context"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
)

// Part names one independently fetched part of a snapshot.
type Part string

// The parts of a snapshot.
const (
	// PartInfo is the controller's application information.
	PartInfo Part = "info"

	// PartStats is the site's health, WANs and time series.
	PartStats Part = "stats"

	// PartDevices is the site's devices.
	PartDevices Part = "devices"

	// PartClients is the site's connected clients.
	PartClients Part = "clients"

	// PartEvents is the site's recent events.
	PartEvents Part = "events"

	// PartISP is the Site Manager's ISP metrics.
	PartISP Part = "isp"
)

// Parts lists the parts fetched from the controller itself, in display
// order. PartISP is not among them: it comes from the Site Manager.
func Parts() []Part {
	return []Part{PartInfo, PartStats, PartDevices, PartClients, PartEvents}
}

// Sample is one live measurement, taken at a refresh.
type Sample struct {
	// Time is when the sample was taken.
	Time time.Time `json:"time" yaml:"time"`

	// DownloadBps is the site's download rate in bits per second.
	DownloadBps float64 `json:"downloadBps" yaml:"downloadBps"`

	// UploadBps is the site's upload rate in bits per second.
	UploadBps float64 `json:"uploadBps" yaml:"uploadBps"`

	// LatencyMs is the active WAN's latency in milliseconds.
	LatencyMs float64 `json:"latencyMs" yaml:"latencyMs"`

	// Clients is the number of connected clients.
	Clients int `json:"clients" yaml:"clients"`
}

// Snapshot is everything the dashboard shows at one instant.
type Snapshot struct {
	// Context is the name of the context the snapshot was taken through.
	Context string `json:"context" yaml:"context"`

	// Site is the site the snapshot describes.
	Site api.Site `json:"site" yaml:"site"`

	// Controller is the controller's application information.
	Controller api.Info `json:"controller" yaml:"controller"`

	// Stats holds the health, the WANs and the time series.
	Stats api.SiteStats `json:"stats" yaml:"stats"`

	// Devices lists the site's devices.
	Devices []api.Device `json:"devices" yaml:"devices"`

	// Clients lists the connected clients.
	Clients []api.Client `json:"clients" yaml:"clients"`

	// Events lists the recent events, newest first.
	Events []api.Event `json:"events" yaml:"events"`

	// Cloud reports whether the snapshot was taken with a cloud account,
	// the only kind the Site Manager serves ISP metrics for.
	Cloud bool `json:"cloud" yaml:"cloud"`

	// ISP is the Site Manager's connectivity history of the console. Nil
	// for local accounts and when it could not be fetched.
	ISP *sitemanager.ISPMetrics `json:"isp,omitempty" yaml:"isp,omitempty"`

	// FetchedAt is when the snapshot was taken.
	FetchedAt time.Time `json:"fetchedAt" yaml:"fetchedAt"`

	// Errors holds the failure of every part that could not be fetched.
	Errors map[Part]string `json:"errors,omitempty" yaml:"errors,omitempty"`

	// Failures holds the full error of every part that could not be
	// fetched, with its advice and cause chain. Errors carries the same
	// failures as text, which is what is written out.
	Failures map[Part]humane.Error `json:"-" yaml:"-"`

	// Pending marks the parts that are still being fetched. It is set on
	// the partial snapshots a Loader delivers while it streams, and on a
	// Skeleton; a finished snapshot has none.
	Pending map[Part]bool `json:"-" yaml:"-"`

	// Throttled reports that the controller rate limited at least one of
	// the fetches, so the caller should refresh less often for a while.
	Throttled bool `json:"-" yaml:"-"`

	// derived holds the lookups computed from the data on first use. See
	// Indexed.
	derived *derived

	// Live holds the samples recorded across refreshes, oldest first. The
	// interactive dashboard fills it from its History; a one-shot snapshot
	// has none.
	Live []Sample `json:"-" yaml:"-"`
}

// Failed returns the failure of a part, or "" when the part was fetched.
func (snapshot Snapshot) Failed(part Part) string {
	return snapshot.Errors[part]
}

// Failure returns the error of a part with its advice, or nil when the
// part was fetched. A snapshot that was read back from a cache only knows
// the error's text; it is returned with the advice that fits any failed
// part.
func (snapshot Snapshot) Failure(part Part) humane.Error {
	if failure := snapshot.Failures[part]; failure != nil {
		return failure
	}

	if reason := snapshot.Errors[part]; reason != "" {
		return humane.New(reason,
			"Refresh to fetch this part again.",
			"Check the connection to the controller with `unifi ctx describe` if it keeps failing.")
	}

	return nil
}

// Empty reports whether the snapshot holds no data at all, as before the
// first fetch.
func (snapshot Snapshot) Empty() bool {
	return snapshot.FetchedAt.IsZero()
}

// ActiveWAN returns the WAN traffic currently uses: the active one, else
// the first that is up, else the first. The second result is false when the
// site reports no WAN.
func (snapshot Snapshot) ActiveWAN() (api.WAN, bool) {
	wans := snapshot.Stats.WANs
	if len(wans) == 0 {
		return api.WAN{}, false
	}

	for _, wan := range wans {
		if wan.Active {
			return wan, true
		}
	}

	for _, wan := range wans {
		if wan.Up {
			return wan, true
		}
	}

	return wans[0], true
}

// Sample condenses the snapshot into one live measurement.
func (snapshot Snapshot) Sample() Sample {
	sample := Sample{Time: snapshot.FetchedAt, Clients: len(snapshot.Clients)}

	for _, wan := range snapshot.Stats.WANs {
		sample.DownloadBps += float64(wan.RxRateBps)
		sample.UploadBps += float64(wan.TxRateBps)
	}

	if wan, found := snapshot.ActiveWAN(); found {
		sample.LatencyMs = wan.LatencyMs
	}

	return sample
}

// Extract is a snapshot narrowed to some of its parts: the envelope that
// identifies it, and only the parts that were asked for. It is what
// `unifi dashboard --widget … --output json` emits.
type Extract struct {
	// Context is the name of the context the snapshot was taken through.
	Context string `json:"context" yaml:"context"`

	// Site is the site the snapshot describes.
	Site api.Site `json:"site" yaml:"site"`

	// FetchedAt is when the snapshot was taken.
	FetchedAt time.Time `json:"fetchedAt" yaml:"fetchedAt"`

	// Controller is the controller's application information.
	Controller *api.Info `json:"controller,omitempty" yaml:"controller,omitempty"`

	// Stats holds the health, the WANs and the time series.
	Stats *api.SiteStats `json:"stats,omitempty" yaml:"stats,omitempty"`

	// Devices lists the site's devices.
	Devices *[]api.Device `json:"devices,omitempty" yaml:"devices,omitempty"`

	// Clients lists the connected clients.
	Clients *[]api.Client `json:"clients,omitempty" yaml:"clients,omitempty"`

	// Events lists the recent events, newest first.
	Events *[]api.Event `json:"events,omitempty" yaml:"events,omitempty"`

	// ISP is the Site Manager's connectivity history of the console.
	ISP *sitemanager.ISPMetrics `json:"isp,omitempty" yaml:"isp,omitempty"`

	// Errors holds the failure of every selected part that could not be
	// fetched.
	Errors map[Part]string `json:"errors,omitempty" yaml:"errors,omitempty"`
}

// Extract narrows the snapshot to the given parts.
func (snapshot Snapshot) Extract(parts []Part) Extract {
	extract := Extract{Context: snapshot.Context, Site: snapshot.Site, FetchedAt: snapshot.FetchedAt}

	for _, part := range parts {
		switch part {
		case PartInfo:
			extract.Controller = &snapshot.Controller
		case PartStats:
			extract.Stats = &snapshot.Stats
		case PartDevices:
			extract.Devices = &snapshot.Devices
		case PartClients:
			extract.Clients = &snapshot.Clients
		case PartEvents:
			extract.Events = &snapshot.Events
		case PartISP:
			extract.ISP = snapshot.ISP
		}

		if reason := snapshot.Failed(part); reason != "" {
			if extract.Errors == nil {
				extract.Errors = map[Part]string{}
			}

			extract.Errors[part] = reason
		}
	}

	return extract
}

// Loader fetches snapshots.
type Loader interface {
	// Load fetches a snapshot of a site. It fails only when no part could
	// be fetched; partial failures are reported in Snapshot.Errors.
	Load(ctx context.Context, site api.Site) (Snapshot, humane.Error)

	// Stream fetches a snapshot like Load and, each time a part arrives
	// or fails, calls deliver with the snapshot so far, whose Pending
	// names the parts still in flight. deliver is called from the fetching
	// goroutines, one call at a time, and must not block for long. The
	// final snapshot is returned, not delivered.
	Stream(ctx context.Context, site api.Site, deliver func(Snapshot)) (Snapshot, humane.Error)
}
