package app

import "github.com/spechtlabs/unifi-cli/pkg/client/unifi"

// Client builds a controller client for an explicit connection. `unifi login`
// uses it to validate an API key before any context exists for it; every
// other command connects through a context with Connect or Session.
func (app *App) Client(connection Connection) unifi.Client {
	return app.options.newClient(connection)
}
