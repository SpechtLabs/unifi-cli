package dashboard

import (
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// PartState tells how far the fetch of one part of a snapshot is.
type PartState string

// The states of a part.
const (
	// PartLoading means the part is still being fetched.
	PartLoading PartState = "loading"

	// PartLoaded means the part is there.
	PartLoaded PartState = "loaded"

	// PartFailed means the part could not be fetched.
	PartFailed PartState = "failed"
)

// MaxBackoff is the longest a throttled refresh loop waits between two
// refreshes.
const MaxBackoff = 5 * time.Minute

// AllParts lists every part a snapshot can hold: the controller's and the
// Site Manager's ISP metrics.
func AllParts() []Part {
	return append(Parts(), PartISP)
}

// Skeleton returns the snapshot shown before any data arrived: the
// envelope, and every controller part pending.
func Skeleton(contextName string, site api.Site) Snapshot {
	skeleton := Snapshot{
		Context: contextName,
		Site:    site,
		Devices: []api.Device{},
		Clients: []api.Client{},
		Events:  []api.Event{},
		Pending: map[Part]bool{},
	}

	for _, part := range Parts() {
		skeleton.Pending[part] = true
	}

	return skeleton.Indexed()
}

// State returns how far the fetch of a part is. A part that failed counts
// as failed even while a newer fetch of it is pending.
func (snapshot Snapshot) State(part Part) PartState {
	switch {
	case snapshot.Pending[part]:
		return PartLoading
	case snapshot.Errors[part] != "":
		return PartFailed
	}

	return PartLoaded
}

// Loading reports whether a part is still being fetched.
func (snapshot Snapshot) Loading(part Part) bool {
	return snapshot.Pending[part]
}

// Complete reports whether no part is pending.
func (snapshot Snapshot) Complete() bool {
	for _, pending := range snapshot.Pending {
		if pending {
			return false
		}
	}

	return true
}

// Merge lays a newer, possibly partial snapshot over this one: the parts
// the update has settled replace this snapshot's, the parts it still waits
// for keep what this snapshot shows, so a refresh never blanks a widget.
// The envelope and the throttling mark come from the update, the live
// samples stay.
func (snapshot Snapshot) Merge(update Snapshot) Snapshot {
	merged := update
	merged.Live = snapshot.Live
	merged.Pending = map[Part]bool{}
	merged.Errors = map[Part]string{}
	merged.Failures = map[Part]humane.Error{}

	for _, part := range AllParts() {
		mergePart(&merged, snapshot, update, part)
	}

	if update.FetchedAt.IsZero() {
		merged.FetchedAt = snapshot.FetchedAt
	}

	if len(merged.Errors) == 0 {
		merged.Errors = nil
	}

	if len(merged.Failures) == 0 {
		merged.Failures = nil
	}

	return merged.Indexed()
}

// mergePart settles one part of a merge: its data, whether it is still
// pending, and its failure. The part comes from the update unless the
// update still waits for it.
func mergePart(merged *Snapshot, shown, update Snapshot, part Part) {
	source := update
	if update.Pending[part] {
		source = shown
	}

	copyPart(merged, source, part)

	// The ISP metrics are only known to be on their way once a loader says
	// so: a skeleton cannot tell a cloud account from a local one.
	neverSeen := part == PartISP && update.Pending[part] && shown.ISP == nil && shown.Errors[part] == ""

	if source.Pending[part] || neverSeen {
		merged.Pending[part] = true
	}

	reason := source.Errors[part]
	if reason == "" || source.Pending[part] {
		return
	}

	merged.Errors[part] = reason

	if failure := source.Failures[part]; failure != nil {
		merged.Failures[part] = failure
	}
}

// copyPart copies the data of one part from one snapshot to another.
func copyPart(target *Snapshot, source Snapshot, part Part) {
	switch part {
	case PartInfo:
		target.Controller = source.Controller
	case PartStats:
		target.Stats = source.Stats
	case PartDevices:
		target.Devices = source.Devices
	case PartClients:
		target.Clients = source.Clients
	case PartEvents:
		target.Events = source.Events
	case PartISP:
		target.ISP = source.ISP
	}
}

// Backoff computes how long a refresh loop waits after the controller rate
// limited it: twice the refresh interval at first, doubling with every
// further throttled refresh, up to MaxBackoff. The zero value is ready.
type Backoff struct {
	delay time.Duration
}

// Throttled notes a rate-limited refresh and returns how long to wait
// before the next one.
func (backoff *Backoff) Throttled(refresh time.Duration) time.Duration {
	if backoff.delay == 0 {
		backoff.delay = refresh
	}

	backoff.delay = min(2*backoff.delay, MaxBackoff)

	return backoff.delay
}

// Reset notes a refresh that was not rate limited.
func (backoff *Backoff) Reset() {
	backoff.delay = 0
}
