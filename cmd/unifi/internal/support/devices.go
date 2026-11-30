package support

import (
	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/query"
)

// Devices connects the selected context and lists the devices of its site.
// The devices and ports subjects both start here.
func (scope *Scope) Devices() (app.Session, []api.Device, humane.Error) {
	// A command that says what it is doing keeps its own line.
	if !scope.working() {
		defer scope.Working("Listing devices").Stop()
	}

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return app.Session{}, nil, sessionErr
	}

	devices, devicesErr := session.Client.Devices(scope.Context(), session.Site)
	if devicesErr != nil {
		return app.Session{}, nil, devicesErr
	}

	return session, devices, nil
}

// Device connects the selected context and resolves a reference (name, MAC,
// IP or ID) to one device of its site.
func (scope *Scope) Device(reference string) (app.Session, api.Device, humane.Error) {
	session, devices, devicesErr := scope.Devices()
	if devicesErr != nil {
		return app.Session{}, api.Device{}, devicesErr
	}

	device, findErr := query.FindDevice(devices, reference)
	if findErr != nil {
		return app.Session{}, api.Device{}, findErr
	}

	return session, device, nil
}
