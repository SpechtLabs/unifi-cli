// Package completion holds the shell completion functions shared by the
// unifi commands. Every flag and argument that names something (a context, a
// site, a client, a device, a port, a theme) completes through one of them.
//
// Completions that need the controller use a short timeout and fail silently:
// a slow or unreachable controller must never make the shell hang or print
// errors into the command line.
package completion

import (
	"context"
	"strings"
	"time"

	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/output"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// timeout bounds a completion that asks the controller.
const timeout = 3 * time.Second

// Func is cobra's completion function signature.
type Func = func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective)

// None completes nothing and suppresses file completion.
func None(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return nil, cobra.ShellCompDirectiveNoFileComp
}

// Fixed completes from a fixed list of values.
func Fixed(values ...string) Func {
	return func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return values, cobra.ShellCompDirectiveNoFileComp
	}
}

// FirstArg applies a completion to the first positional argument only.
func FirstArg(complete Func) Func {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		return complete(cmd, args, toComplete)
	}
}

// Contexts completes context names from the configuration.
func Contexts(application *app.App) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		file, loadErr := application.Config(cmd.Context())
		if loadErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		names := make([]string, 0, len(file.Contexts))
		for _, context := range file.Contexts {
			names = append(names, describe(context.Name, context.Controller))
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// Themes completes theme names.
func Themes(application *app.App) Func {
	return func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		entries := application.ThemeCatalog().Entries()
		names := make([]string, 0, len(entries))

		for _, entry := range entries {
			names = append(names, describe(entry.Name, entry.Description))
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// Formats completes the output formats.
func Formats() Func {
	return Fixed(output.Formats()...)
}

// Sites completes the site names of the selected context's controller.
func Sites(application *app.App) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
		defer cancel()

		_, client, connectErr := application.Connect(ctx, selection(cmd))
		if connectErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		sites, sitesErr := client.Sites(ctx)
		if sitesErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		names := make([]string, 0, len(sites))
		for _, site := range sites {
			names = append(names, site.Name)
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// Clients completes client names.
func Clients(application *app.App) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
		defer cancel()

		session, sessionErr := application.Session(ctx, selection(cmd))
		if sessionErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		clients, clientsErr := session.Client.Clients(ctx, session.Site)
		if clientsErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		names := make([]string, 0, len(clients))
		for _, client := range clients {
			names = append(names, describe(client.Name, client.IP))
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// Devices completes device names.
func Devices(application *app.App) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
		defer cancel()

		session, sessionErr := application.Session(ctx, selection(cmd))
		if sessionErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		devices, devicesErr := session.Client.Devices(ctx, session.Site)
		if devicesErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		names := make([]string, 0, len(devices))
		for _, device := range devices {
			names = append(names, describe(device.Name, device.Model))
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// DevicePorts completes `<device> <port>`: device names for the first
// argument, the port names of that device for the second.
func DevicePorts(application *app.App) Func {
	devices := Devices(application)

	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return devices(cmd, args, toComplete)
		}

		if len(args) > 1 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
		defer cancel()

		session, sessionErr := application.Session(ctx, selection(cmd))
		if sessionErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		all, devicesErr := session.Client.Devices(ctx, session.Site)
		if devicesErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		return portNames(all, args[0]), cobra.ShellCompDirectiveNoFileComp
	}
}

// portNames lists the port names of the devices that a name or MAC selects.
func portNames(devices []api.Device, selector string) []string {
	names := []string{}

	for _, device := range devices {
		if !strings.EqualFold(device.Name, selector) && !strings.EqualFold(device.MAC, selector) {
			continue
		}

		for _, port := range device.Ports {
			names = append(names, port.Name)
		}
	}

	return names
}

// Resources completes the names of the objects of a configuration kind.
func Resources(application *app.App, descriptor resource.Descriptor) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
		defer cancel()

		session, sessionErr := application.Session(ctx, selection(cmd))
		if sessionErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		manifests, listErr := session.Client.ListResources(ctx, session.Site, descriptor)
		if listErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		names := make([]string, 0, len(manifests))
		for _, manifest := range manifests {
			names = append(names, manifest.Metadata.Name)
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// Kinds completes the names of the configuration kinds.
func Kinds(application *app.App) Func {
	return func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		descriptors := application.Registry().All()
		names := make([]string, 0, len(descriptors))

		for _, descriptor := range descriptors {
			names = append(names, describe(string(descriptor.Kind), descriptor.Description))
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// RegisterGlobal attaches completions to the global flags of the root.
func RegisterGlobal(root *cobra.Command, application *app.App) {
	_ = root.RegisterFlagCompletionFunc(support.FlagContext, Contexts(application))
	_ = root.RegisterFlagCompletionFunc(support.FlagSite, Sites(application))
	_ = root.RegisterFlagCompletionFunc(support.FlagOutput, Formats())
	_ = root.RegisterFlagCompletionFunc(support.FlagTheme, Themes(application))
	_ = root.RegisterFlagCompletionFunc(support.FlagColorScheme, Fixed("auto", "dark", "light"))
}

// selection reads --context and --site from a command being completed.
func selection(cmd *cobra.Command) app.Selection {
	contextName, _ := cmd.Flags().GetString(support.FlagContext)
	siteName, _ := cmd.Flags().GetString(support.FlagSite)

	return app.Selection{Context: contextName, Site: siteName}
}

// describe joins a completion value with its description, which shells show
// next to the candidate.
func describe(value, description string) string {
	if description == "" {
		return value
	}

	return value + "\t" + description
}
