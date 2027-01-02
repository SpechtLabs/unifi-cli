---
title: CLI reference
---

Every command of `unifi`, generated from the binary's own help with `unifi docs generate`. Each page covers one top-level command with all of its subcommands.

unifi controls a UniFi network from the terminal.

Commands follow the grammar `unifi <subject> <verb>`, for example
`unifi clients get` or `unifi ports set "Core Switch" NAS --poe off`.
Contexts (`unifi ctx`) select the account, controller and site, the way
kubectl contexts select a cluster.

## Network

- [`unifi clients`](clients.md): List, inspect and manage connected clients
- [`unifi consoles`](consoles.md): List and inspect the consoles of your UI account
- [`unifi devices`](devices.md): List, inspect, configure and operate gateways, switches and access points
- [`unifi ports`](ports.md): See and change switch ports by name: PoE, profiles, names
- [`unifi sites`](sites.md): List the controller's sites and choose the default one

## Monitoring

- [`unifi dashboard`](dashboard.md): Show the live dashboard of the site
- [`unifi events`](events.md): Read and follow the system log and the audit log
- [`unifi topology`](topology.md): Draw the network topology of the site

## Settings

- [`unifi acls`](acls.md): Manage switch ACL rules
- [`unifi content-filters`](content-filters.md): Manage content filters
- [`unifi ddns`](ddns.md): Manage dynamic DNS entries
- [`unifi dns`](dns.md): Manage local DNS records and DNS policies
- [`unifi firewall`](firewall.md): Manage the zone-based firewall
- [`unifi internet`](internet.md): Manage internet (WAN) connections
- [`unifi known-clients`](known-clients.md): Manage client records: aliases, fixed IPs and notes
- [`unifi networks`](networks.md): Manage networks and VLANs
- [`unifi port-forwards`](port-forwards.md): Manage port forwarding rules
- [`unifi port-profiles`](port-profiles.md): Manage switch port profiles
- [`unifi radius`](radius.md): Manage RADIUS profiles
- [`unifi routes`](routes.md): Manage static routes
- [`unifi settings`](settings.md): Manage controller and site settings
- [`unifi traffic`](traffic.md): Manage traffic rules, traffic routes, QoS rules and matching lists
- [`unifi users`](users.md): List and inspect the controller's administrators
- [`unifi vouchers`](vouchers.md): Manage hotspot vouchers
- [`unifi vpn`](vpn.md): Manage VPN servers, clients and site-to-site tunnels
- [`unifi wifi`](wifi.md): Manage WiFi networks (SSIDs)

## Configuration as code

- [`unifi apply`](apply.md): Make the site match a set of manifests
- [`unifi buckle`](buckle.md): Serve UniFi sites to a Buckle server as a plugin
- [`unifi diff`](diff.md): Show what apply would change
- [`unifi export`](export.md): Dump the site's configuration as manifests
- [`unifi resources`](resources.md): List the configuration kinds unifi can manage

## Contexts and CLI

- [`unifi completion`](completion.md): Print the shell completion script
- [`unifi config`](config.md): View and edit the configuration of unifi-cli
- [`unifi ctx`](ctx.md): List, switch and edit contexts
- [`unifi login`](login.md): Sign in to a UniFi console and create a context for it
- [`unifi logout`](logout.md): Sign out: remove a context and its stored API key
- [`unifi prompt`](prompt.md): Show the current context in your shell prompt
- [`unifi shell`](shell.md): Open an interactive configuration shell
- [`unifi theme`](theme.md): List, preview and select themes
- [`unifi version`](version.md): Show the version of unifi-cli

## Global flags

These flags are accepted by every command.

| Flag | Description |
| --- | --- |
| `--color-scheme <string>` | color scheme: auto, dark or light |
| `--context <string>` | context to use instead of the current one |
| `--no-cache` | ask the controller for everything instead of using cached answers |
| `-o`, `--output <string>` | output format: text, wide, json, yaml (table is another name for text) |
| `-s`, `--site <string>` | site to act on instead of the context's default site |
| `--theme <string>` | theme to render with instead of the configured one |
