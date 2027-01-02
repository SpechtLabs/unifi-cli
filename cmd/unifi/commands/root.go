// Package commands composes the unifi command tree. root.go is the only
// place that constructs subjects and singletons; each lives in its own
// package under commands/.
package commands

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/acls"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/apply"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/buckle"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/clients"
	completioncmd "github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/completion"
	configcmd "github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/config"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/consoles"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/contentfilters"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/ctx"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/dashboard"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/ddns"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/devices"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/diff"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/dns"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/docs"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/events"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/export"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/firewall"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/internet"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/knownclients"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/login"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/logout"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/networks"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/portforwards"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/portprofiles"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/ports"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/prompt"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/radius"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/resources"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/routes"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/settings"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/shell"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/sites"
	themecmd "github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/theme"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/topology"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/traffic"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/users"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/version"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/vouchers"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/vpn"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/wifi"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewRoot returns the `unifi` root command with every subcommand attached.
func NewRoot(options ...Option) *cobra.Command {
	deps := resolveDeps(options)
	application := deps.application

	root := support.Structural(&cobra.Command{
		Use:   "unifi",
		Short: "Control your UniFi network from the terminal",
		Long: "unifi controls a UniFi network from the terminal.\n\n" +
			"Commands follow the grammar `unifi <subject> <verb>`, for example\n" +
			"`unifi clients get` or `unifi ports set \"Core Switch\" NAS --poe off`.\n" +
			"Contexts (`unifi ctx`) select the account, controller and site, the way\n" +
			"kubectl contexts select a cluster.",
		SilenceErrors: true,
		SilenceUsage:  true,
		Version:       application.Build().Version,
	})

	root.AddGroup(support.Groups()...)
	root.SetHelpCommandGroupID(support.GroupCLI)
	root.SetVersionTemplate("unifi {{.Version}}\n")

	support.AddGlobalFlags(root)
	completion.RegisterGlobal(root, application)

	root.AddCommand(
		clients.NewCommand(clients.WithApp(application)),
		contentfilters.NewCommand(contentfilters.WithApp(application)),
		devices.NewCommand(devices.WithApp(application)),
		ports.NewCommand(ports.WithApp(application)),
		events.NewCommand(events.WithApp(application)),
		users.NewCommand(users.WithApp(application)),
		dashboard.NewCommand(dashboard.WithApp(application)),
		topology.NewCommand(topology.WithApp(application)),
		acls.NewCommand(acls.WithApp(application)),
		apply.NewCommand(apply.WithApp(application)),
		buckle.NewCommand(buckle.WithApp(application)),
		ddns.NewCommand(ddns.WithApp(application)),
		diff.NewCommand(diff.WithApp(application)),
		dns.NewCommand(dns.WithApp(application)),
		export.NewCommand(export.WithApp(application)),
		firewall.NewCommand(firewall.WithApp(application)),
		internet.NewCommand(internet.WithApp(application)),
		knownclients.NewCommand(knownclients.WithApp(application)),
		networks.NewCommand(networks.WithApp(application)),
		portforwards.NewCommand(portforwards.WithApp(application)),
		portprofiles.NewCommand(portprofiles.WithApp(application)),
		radius.NewCommand(radius.WithApp(application)),
		resources.NewCommand(resources.WithApp(application)),
		routes.NewCommand(routes.WithApp(application)),
		settings.NewCommand(settings.WithApp(application)),
		traffic.NewCommand(traffic.WithApp(application)),
		vouchers.NewCommand(vouchers.WithApp(application)),
		vpn.NewCommand(vpn.WithApp(application)),
		wifi.NewCommand(wifi.WithApp(application)),
		login.NewCommand(login.WithApp(application)),
		logout.NewCommand(logout.WithApp(application)),
		ctx.NewCommand(ctx.WithApp(application)),
		sites.NewCommand(sites.WithApp(application)),
		consoles.NewCommand(consoles.WithApp(application)),
		prompt.NewCommand(prompt.WithApp(application)),
		docs.NewCommand(docs.WithApp(application)),
		configcmd.NewCommand(configcmd.WithApp(application)),
		themecmd.NewCommand(themecmd.WithApp(application)),
		completioncmd.NewCommand(completioncmd.WithApp(application)),
		shell.NewCommand(shell.WithApp(application)),
		version.NewCommand(version.WithApp(application)),
	)

	// Last, so that they see every command.
	support.MarkMutatingVerbs(root)
	support.CompleteNoFiles(root)

	return root
}
