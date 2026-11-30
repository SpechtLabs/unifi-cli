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
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/output"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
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
			names = append(names, describe(context.Name, contextSummary(context)))
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// contextSummary describes a context by what it points at: its controller
// and, when it has one, its default site.
func contextSummary(entry config.Context) string {
	if entry.Site == "" {
		return entry.Controller
	}

	return entry.Controller + " · " + entry.Site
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
		names := controllerCandidates(cmd, application, "sites", func(ctx context.Context, resolved config.Resolved) ([]string, bool) {
			client, connected := connect(ctx, application, resolved)
			if !connected {
				return nil, false
			}

			sites, sitesErr := client.Sites(ctx)
			if sitesErr != nil {
				return nil, false
			}

			names := make([]string, 0, len(sites))
			for _, site := range sites {
				names = append(names, site.Name)
			}

			return names, true
		})

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// Clients completes client names.
func Clients(application *app.App) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		names := siteCandidates(cmd, application, "clients", func(ctx context.Context, session app.Session) ([]string, bool) {
			clients, clientsErr := session.Client.Clients(ctx, session.Site)
			if clientsErr != nil {
				return nil, false
			}

			names := make([]string, 0, len(clients))
			for _, client := range clients {
				names = append(names, describe(client.Name, client.IP))
			}

			return names, true
		})

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// Devices completes device names.
func Devices(application *app.App) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		names := siteCandidates(cmd, application, "devices", func(ctx context.Context, session app.Session) ([]string, bool) {
			devices, devicesErr := session.Client.Devices(ctx, session.Site)
			if devicesErr != nil {
				return nil, false
			}

			names := make([]string, 0, len(devices))
			for _, device := range devices {
				names = append(names, describe(device.Name, device.Model))
			}

			return names, true
		})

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

		kind := "ports\x00" + strings.ToLower(args[0])

		names := siteCandidates(cmd, application, kind, func(ctx context.Context, session app.Session) ([]string, bool) {
			all, devicesErr := session.Client.Devices(ctx, session.Site)
			if devicesErr != nil {
				return nil, false
			}

			return portNames(all, args[0]), true
		})

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// PortSummary is the description of a port candidate: its number, whether a
// link is up and at what speed, as in "port 26 · up · 10 GbE". Two ports
// that are both called "Port 5" on different switches, or a name such as
// "NAS", say little on their own.
func PortSummary(port api.Port) string {
	parts := []string{fmt.Sprintf("port %d", port.Idx)}

	switch {
	case !port.Enabled:
		parts = append(parts, "disabled")
	case !port.Up:
		parts = append(parts, "down")
	default:
		parts = append(parts, "up")

		if port.SpeedMbps > 0 {
			parts = append(parts, format.Speed(port.SpeedMbps))
		}
	}

	return strings.Join(parts, " · ")
}

// portNames lists the port names of the devices that a name or MAC selects.
func portNames(devices []api.Device, selector string) []string {
	names := []string{}

	for _, device := range devices {
		if !strings.EqualFold(device.Name, selector) && !strings.EqualFold(device.MAC, selector) {
			continue
		}

		for _, port := range device.Ports {
			names = append(names, describe(port.Name, PortSummary(port)))
		}
	}

	return names
}

// Resources completes the names of the objects of a configuration kind. It
// asks the controller for summaries, which is all a name needs. A candidate
// is described by the first thing the kind's table shows next to the name:
// the alias of a known client, the VLAN of a network.
func Resources(application *app.App, descriptor resource.Descriptor) Func {
	return ResourcesDescribed(application, descriptor, nil)
}

// ResourcesDescribed is Resources for a kind whose names have descriptions
// of their own, such as the keys of the settings: a name found in
// descriptions is described by its entry.
func ResourcesDescribed(application *app.App, descriptor resource.Descriptor, descriptions map[string]string) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		kind := "resources\x00" + string(descriptor.Kind)

		names := siteCandidates(cmd, application, kind, func(ctx context.Context, session app.Session) ([]string, bool) {
			manifests, listErr := session.Client.ListResourceSummaries(ctx, session.Site, descriptor)
			if listErr != nil {
				return nil, false
			}

			names := make([]string, 0, len(manifests))
			for _, manifest := range manifests {
				names = append(names, describe(manifest.Metadata.Name, summary(descriptor, manifest)))
			}

			return names, true
		})

		// The descriptions are not cached with the names: they come with
		// the binary and may change with it.
		for index, candidate := range names {
			name, _, _ := strings.Cut(candidate, "\t")
			if description, known := descriptions[name]; known {
				names[index] = describe(name, description)
			}
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// summary describes an object for completion: the value of the first column
// of the kind's table that is not the name itself and holds a short text or
// number. It is "" when the object has none.
func summary(descriptor resource.Descriptor, object api.Manifest) string {
	hostname, _ := object.Status["hostname"].(string)
	if hostname == object.Metadata.Name {
		hostname = ""
	}

	first := true

	for _, column := range descriptor.Columns {
		if column.Wide || column.Path == descriptor.NameField {
			continue
		}

		if text := columnSummary(column, object); text != "" {
			return text
		}

		// The first column is what the object is called, as the alias of a
		// known client. Without one, the name the device announced says
		// more than any later column: a bare MAC address says nothing.
		if first && hostname != "" {
			return hostname
		}

		first = false
	}

	return hostname
}

// columnSummary is the value of one table column as a description: a short
// text, or a number with the column's header. It is "" for anything else.
func columnSummary(column resource.Column, object api.Manifest) string {
	value, found := manifest.Lookup(object.Spec, column.Path)
	if !found {
		return ""
	}

	switch typed := value.(type) {
	case string:
		if typed != object.Metadata.Name {
			return typed
		}
	case float64, int, int64:
		return column.Header + " " + fmt.Sprint(typed)
	}

	return ""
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
	_ = root.RegisterFlagCompletionFunc(support.FlagColorScheme, Fixed(support.ColorSchemes()...))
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
