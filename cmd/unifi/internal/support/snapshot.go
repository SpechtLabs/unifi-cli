package support

import (
	"strings"

	"github.com/spechtlabs/unifi-cli/internal/app"
)

// snapshotKey identifies the snapshot of one view of one site: the
// controller and account, the site, and the view's name.
func snapshotKey(session app.Session, name string) string {
	return strings.Join([]string{app.ControllerKey(session.Resolved), session.Site.ID, name}, "\n")
}

// LoadSnapshot fills target with the data a live view stored under name the
// last time it ran for the session's controller and site, and reports
// whether there was any. A view uses it to paint at once and then replaces
// the picture with fresh data.
//
// target is a pointer to the same type that was stored. A snapshot that is
// missing, older than a day, of another shape, or cleared by a sign-in,
// sign-out or context change is simply not there.
func (scope *Scope) LoadSnapshot(session app.Session, name string, target any) bool {
	return scope.App.Cache().Get(scope.Context(), app.CacheSnapshot, snapshotKey(session, name), target)
}

// StoreSnapshot remembers the data a live view shows, for LoadSnapshot.
// value must encode as JSON and must not carry secrets: a value with a field
// named like one (a passphrase, a key, a token) is refused. A snapshot that
// cannot be stored is logged and otherwise ignored, because the view works
// without it.
func (scope *Scope) StoreSnapshot(session app.Session, name string, value any) {
	setErr := scope.App.Cache().Set(scope.Context(), app.CacheSnapshot, snapshotKey(session, name), value, app.SnapshotTTL)
	if setErr != nil {
		scope.App.Logger().Debug("the snapshot was not stored", "view", name, "error", setErr.Error())
	}
}
