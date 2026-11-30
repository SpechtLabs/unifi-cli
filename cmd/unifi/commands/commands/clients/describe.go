package clients

import (
	"strings"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	clientsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/clients"
)

// newDescribeCommand returns `unifi clients describe`.
func newDescribeCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:               "describe <client>",
		Short:             "Show everything known about one client",
		Example:           "  unifi clients describe nas\n  unifi clients describe aa:bb:cc:dd:ee:ff --output json",
		Args:              support.ExactArgs("client"),
		ValidArgsFunction: completion.FirstArg(completion.Clients(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			scope, scopeErr := support.Begin(cmd, opts.application)
			if scopeErr != nil {
				return scopeErr
			}

			defer scope.Working("Looking up the client").Stop()

			session, sessionErr := scope.Session()
			if sessionErr != nil {
				return sessionErr
			}

			clients, devices, clientsErr := clientsAndDevices(scope, session)
			if clientsErr != nil {
				return clientsErr
			}

			client, findErr := query.FindClient(clients, args[0])
			if findErr != nil {
				return findErr
			}

			return scope.Emit(client, func() string {
				return clientsview.Describe(scope.Theme, client, scope.Width, clientsview.Options{
					Now:            opts.application.Now(),
					UplinkPortName: uplinkPortName(devices, client),
				})
			})
		},
	}
}

// clientsAndDevices lists the clients and the devices of the site at the
// same time: neither needs the other, so waiting for one before asking for
// the other only makes the command slower. The clients are what the command
// is about; the devices only name a wired client's switch port, so a
// controller that cannot list them right now costs the name, not the
// command.
func clientsAndDevices(scope *support.Scope, session app.Session) ([]api.Client, []api.Device, humane.Error) {
	var (
		waitGroup  sync.WaitGroup
		mutex      sync.Mutex
		clients    []api.Client
		devices    []api.Device
		clientsErr humane.Error
	)

	waitGroup.Go(func() {
		listed, listErr := session.Client.Clients(scope.Context(), session.Site)

		mutex.Lock()
		defer mutex.Unlock()

		clients, clientsErr = listed, listErr
	})

	waitGroup.Go(func() {
		listed, listErr := session.Client.Devices(scope.Context(), session.Site)
		if listErr != nil {
			scope.App.Logger().Warn("devices could not be listed to name a client's port", "error", listErr.Error())

			return
		}

		mutex.Lock()
		defer mutex.Unlock()

		devices = listed
	})

	waitGroup.Wait()

	return clients, devices, clientsErr
}

// uplinkPortName looks up the name of the switch port a wired client is
// plugged into among the devices of the site.
func uplinkPortName(devices []api.Device, client api.Client) string {
	if client.Type != api.ClientWired || client.UplinkPortIdx <= 0 {
		return ""
	}

	for _, device := range devices {
		// The MAC address identifies the switch; controllers that do not
		// report it leave only the name.
		isUplink := strings.EqualFold(device.MAC, client.UplinkDeviceMAC)
		if client.UplinkDeviceMAC == "" {
			isUplink = device.Name == client.UplinkDeviceName
		}

		if !isUplink {
			continue
		}

		for _, port := range device.Ports {
			if port.Idx == client.UplinkPortIdx {
				return port.Name
			}
		}
	}

	return ""
}
