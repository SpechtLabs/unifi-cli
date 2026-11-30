package dashboard

import "context"

// SnapshotCache keeps the last snapshot of one context and site, so the
// dashboard can paint it at once on the next start and replace it as fresh
// data arrives (stale-while-revalidate). Implementations decide where it is
// kept; a snapshot holds no secrets.
type SnapshotCache interface {
	// Load returns the stored snapshot. The second result is false when
	// there is none or it cannot be read; a cache never fails its caller.
	Load(ctx context.Context) (Snapshot, bool)

	// Store keeps a snapshot for the next start. Failures are the
	// implementation's to log.
	Store(ctx context.Context, snapshot Snapshot)
}
