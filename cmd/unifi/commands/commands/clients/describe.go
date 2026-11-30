package clients

import (
	"strings"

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

			session, sessionErr := scope.Session()
			if sessionErr != nil {
				return sessionErr
			}

			clients, clientsErr := session.Client.Clients(scope.Context(), session.Site)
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
					UplinkPortName: uplinkPortName(scope, session, client),
				})
			})
		},
	}
}

// uplinkPortName looks up the name of the switch port a wired client is
// plugged into. The name only decorates the detail view, so a controller
// that cannot list its devices right now costs the name, not the command.
func uplinkPortName(scope *support.Scope, session app.Session, client api.Client) string {
	if client.Type != api.ClientWired || client.UplinkPortIdx <= 0 {
		return ""
	}

	devices, devicesErr := session.Client.Devices(scope.Context(), session.Site)
	if devicesErr != nil {
		scope.App.Logger().Warn("devices could not be listed to name a client's port", "error", devicesErr.Error())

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
