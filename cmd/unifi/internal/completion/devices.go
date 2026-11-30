package completion

import (
	"context"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// DevicesWhere completes the names of the devices a verb can act on, such
// as the upgradable ones for `upgrade`. label names the selection and keys
// its cache entry; keep picks the devices.
func DevicesWhere(application *app.App, label string, keep func(device api.Device) bool) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		names := siteCandidates(cmd, application, "devices\x00"+label, func(ctx context.Context, session app.Session) ([]string, bool) {
			devices, devicesErr := session.Client.Devices(ctx, session.Site)
			if devicesErr != nil {
				return nil, false
			}

			names := make([]string, 0, len(devices))

			for _, device := range devices {
				if keep(device) {
					names = append(names, describe(device.Name, device.Model))
				}
			}

			return names, true
		})

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// ClientsWhere completes the names of the clients a verb can act on, such
// as the blocked ones for `unblock`.
func ClientsWhere(application *app.App, label string, keep func(client api.Client) bool) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		names := siteCandidates(cmd, application, "clients\x00"+label, func(ctx context.Context, session app.Session) ([]string, bool) {
			clients, clientsErr := session.Client.Clients(ctx, session.Site)
			if clientsErr != nil {
				return nil, false
			}

			names := make([]string, 0, len(clients))

			for _, client := range clients {
				if keep(client) {
					names = append(names, describe(client.Name, client.IP))
				}
			}

			return names, true
		})

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// Each applies a completion to every positional argument of a verb that
// takes several names, leaving out the names already given.
func Each(complete Func) Func {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		candidates, directive := complete(cmd, nil, toComplete)

		remaining := make([]string, 0, len(candidates))

		for _, candidate := range candidates {
			name, _, _ := strings.Cut(candidate, "\t")
			if !slices.ContainsFunc(args, func(given string) bool { return strings.EqualFold(given, name) }) {
				remaining = append(remaining, candidate)
			}
		}

		return remaining, directive
	}
}

// SwitchPorts completes `<device> <port>` like DevicePorts, but offers only
// devices that have ports: a port verb cannot act on an access point.
func SwitchPorts(application *app.App) Func {
	switches := DevicesWhere(application, "with-ports", func(device api.Device) bool { return len(device.Ports) > 0 })
	devicePorts := DevicePorts(application)

	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return switches(cmd, args, toComplete)
		}

		return devicePorts(cmd, args, toComplete)
	}
}
