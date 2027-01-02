# unifi-cli

[![Build](https://github.com/SpechtLabs/unifi-cli/actions/workflows/release.yaml/badge.svg?branch=main)](https://github.com/SpechtLabs/unifi-cli/actions/workflows/release.yaml)
[![Documentation](https://github.com/SpechtLabs/unifi-cli/actions/workflows/docs-website.yaml/badge.svg)](https://github.com/SpechtLabs/unifi-cli/actions/workflows/docs-website.yaml)
[![Release](https://img.shields.io/github/v/release/SpechtLabs/unifi-cli)](https://github.com/SpechtLabs/unifi-cli/releases)
[![Go Report Card](https://goreportcard.com/badge/github.com/spechtlabs/unifi-cli)](https://goreportcard.com/report/github.com/spechtlabs/unifi-cli)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](./LICENSE)

> Your whole UniFi network from the terminal.

`unifi` is a command-line client and terminal UI for the UniFi Network application. It lists clients and devices, changes switch ports by the names you gave them, edits networks, WiFi and firewall policies, draws a live dashboard and the site's topology, and keeps the configuration in YAML files you can diff and apply. It talks to a console on your network with a local API key, or to every console of your UI account through the Site Manager cloud connector.

**[Documentation and getting started →](https://unifi-cli.specht-labs.de)**

## What it looks like

Every command reads `unifi <subject> <verb>`:

```console
$ unifi clients get --network Servers
NAME              IP             CONNECTION  NETWORK  UPLINK            EXPERIENCE       DOWN        UP
Home Assistant    192.168.40.20  wired       Servers  Core Switch #1          100%    96 kbps  140 kbps
NAS               192.168.40.10  wired       Servers  Core Switch #26         100%  38.4 Mbps  4.2 Mbps
Proxmox Node 1    192.168.40.11  wired       Servers  Core Switch #2          100%   5.2 Mbps  3.9 Mbps
Proxmox Node 2    192.168.40.12  wired       Servers  Core Switch #3          100%   820 kbps  610 kbps
Raspberry Pi Lab  192.168.40.30  wired       Servers  Office Switch #6        100%    18 kbps   11 kbps

5 clients
```

Switches are drawn the way they sit in the rack, and ports answer to their names:

```console
$ unifi ports get "Garage Switch"
╭─ Garage Switch ─────────────────── 4/8 up · PoE 4.4 W ─╮
│ 1  2  3  4  5  6  7  8                                 │
│ □  ▂ϟ □  □  ▂  ▂  ×  ▄↑                                │
│                                                        │
│ ▄ 1 GbE  ▂ 100 FE  □ down  × disabled  ϟ PoE  ↑ uplink │
╰────────────────────────────────────────────────────────╯

#  NAME           STATUS     SPEED  POE         PROFILE  NETWORK  CONNECTED TO       DOWN        UP
1  AP Garden      Down           -  auto        Trunk    Default  -                     -         -
2  Camera Garage  Up        100 FE  auto 4.4 W  IoT      IoT      Camera Garage   33 kbps  2.3 Mbps
...
$ unifi ports poe "Garage Switch" "Camera Garage" cycle --yes
✓ Power-cycled port 2 "Camera Garage" of Garage Switch.
  → The powered device needs a minute to boot.
```

And `unifi dashboard` puts the site on one screen (two of its 17 widgets shown):

```console
$ unifi dashboard --once --widget health --widget internet
 UniFi Network  demo · Default                  updated 16:16:54  v10.0.160  1 pending  1 update  ✗ 1 offline
╭─ Health ─────────────────────────────── 1 degraded ─╮ ╭─ Internet ────────────────────────────── ● online ─╮
│ ● Internet  Nordlicht Fiber                         │ │ ISP           Nordlicht Fiber                      │
│ ● WAN       1 gateway · 46 clients                  │ │ Public IP     203.0.113.42                         │
│ ● LAN       3 switches · 22 clients                 │ │ Latency       4 ms · 0% loss                       │
│ ▲ WiFi      3 of 4 APs · 24 clients                 │ │ Speed test    ↓ 943 Mbps  ↑ 471 Mbps               │
│ ● VPN       1 client                                │ │ Throughput    ↓ 170 Mbps  ↑ 28.2 Mbps              │
│                                                     │ │ Availability  █████████████████████████████ 99.98% │
╰─────────────────────────────────────────────────────╯ ╰─────────────────────────── WAN · 1 failover ready ─╯
```

All of this output comes from the demo controller in this repository, so you can reproduce it without hardware.

## Install

```shell
# Homebrew (macOS/Linux)
brew install --cask spechtlabs/tap/unifi-cli

# or with Go
go install github.com/spechtlabs/unifi-cli/cmd/unifi@latest
```

Or grab a binary for Linux, macOS or Windows from the [releases page](https://github.com/SpechtLabs/unifi-cli/releases). Each release carries a `checksums.txt` with a keyless cosign signature; [SECURITY.md](./SECURITY.md#verify-a-release) shows how to verify it.

## Quick start

Create an API key, then sign in. For a console on your network the key comes from **Settings → Control Plane → Integrations** in the UniFi Network application; for your UI account it comes from **Settings → API Keys** at [unifi.ui.com](https://unifi.ui.com).

```shell
unifi login --local --address https://192.168.1.1   # a console on your LAN
unifi login                                         # or your UI account, via the cloud

unifi clients get                       # who is on the network
unifi devices get --offline             # what is down
unifi ports get "Core Switch"           # a switch and its ports
unifi dashboard                         # the live view; ? shows the keys
```

The key goes into your OS keychain, or into a credentials file only you can read on machines without one; it never goes into the configuration file. Consoles ship with a certificate your machine doesn't trust, so the local sign-in shows its fingerprint and offers to pin it; the [login guide](https://unifi-cli.specht-labs.de/guides/login) has the details.

## What you can do

| Task | Commands |
| --- | --- |
| Find clients, by filter or shortcut | `unifi clients get --wireless --filter 'signalDbm < 0 - 70'` |
| Block, unblock, reconnect a client | `unifi clients block <client>` |
| Restart, locate, update, adopt devices | `unifi devices restart <device>`, `unifi devices upgrade --all` |
| Manage ports by name, with ranges | `unifi ports set "Core Switch" 8 --name "Camera Porch" --profile IoT`, `unifi ports poe "Core Switch" 9-12 off` |
| Edit networks, WiFi, firewall, VPN, DNS and 17 more kinds | `unifi networks set IoT --vlan 21 --dry-run`, `unifi wifi edit Guest` |
| Change site settings | `unifi settings updates set --hour 4`, `unifi settings cybersecure get` |
| Keep configuration in git | `unifi export --dir site/`, `unifi diff -f site/ -R`, `unifi apply -f site/ -R` |
| Roll out networks, WiFi and port profiles with [Buckle](docs/guides/buckle.md) | `unifi buckle serve` |
| Watch the site | `unifi dashboard`, `unifi topology --clients` |
| Read the system and audit log | `unifi events get --since 2h --severity warning`, `unifi events get --audit` |
| Switch controllers and sites | `unifi ctx use office`, `unifi --context office --site Warehouse clients get` |
| Work like on a switch console | `unifi shell`, then `conf t`, `interface "Core Switch" NAS`, `poe off` |
| Script it | `--output json` on every command; `unifi diff` exits 2 on drift |

Destructive commands ask first, and refuse to run unattended without `--yes`. Secrets such as WiFi passphrases read `<redacted>` in output unless you pass `--show-secrets`.

## Try it without hardware

The repository ships `unifi-mock`, a stateful fake of a UniFi console with a home-lab data set: a gateway, switches, access points, 48 clients and two sites.

```shell
docker compose up -d --build --wait unifi-mock
UNIFI_API_KEY=demo-api-key unifi login --local \
  --address https://localhost:8443 --insecure-skip-tls-verify --name demo
unifi dashboard
```

The [demo guide](https://unifi-cli.specht-labs.de/guides/demo) describes what's in it.

## For AI agents

`plugins/unifi` is a plugin for Claude Code and Codex that teaches agents the grammar, the JSON contract and the safe order of operations: read first, preview with `--dry-run` or `unifi diff`, and use `--yes` only after a person has seen the plan.

```text
/plugin marketplace add SpechtLabs/unifi-cli
/plugin install unifi@unifi-cli
```

See [plugins/unifi](./plugins/unifi/README.md).

## Scope and maturity

unifi-cli is young, and the version number says so. What that means in practice:

- It manages the UniFi Network application. Protect and Access aren't supported.
- It prefers the official Network API and uses the controller's internal API for what the official one doesn't cover yet: port configuration, events, statistics and 14 of the 22 configuration kinds. Those parts can break when Ubiquiti updates the Network application. `unifi resources get` shows which kind uses which API.
- It was developed against the mock controller and checked read-only against UniFi Network 11.0 on a UCG Ultra. Write paths are verified against the mock only; the sign-in flows, including `--sso`, were confirmed against the real UI account service. Preview changes, and try them on something you can afford to get wrong.
- `unifi login --sso` (e-mail, password and one-time code instead of an API key) is experimental and relies on undocumented endpoints. It signs in once, creates a Site Manager API key named `unifi-cli (<hostname>)` that is valid for one year unless `--key-expiration` says otherwise, and uses only that key afterwards.

unifi-cli is an independent project and isn't affiliated with or endorsed by Ubiquiti Inc.

## Documentation

- [Quick start](https://unifi-cli.specht-labs.de/getting-started/quick)
- [Guides](https://unifi-cli.specht-labs.de/guides/clients) for clients, devices, ports, settings, configuration as code, the dashboard and the shell
- [CLI reference](https://unifi-cli.specht-labs.de/reference/cli/), generated from the binary
- [API coverage](https://unifi-cli.specht-labs.de/understanding/api-coverage) and [security](https://unifi-cli.specht-labs.de/understanding/security)

The `examples/` directory has [manifests](./examples/manifests), a [commented configuration](./examples/config.yaml) with a custom dashboard, a [theme](./examples/themes/homelab.yaml) and [prompt snippets](./examples/prompt).

## Contributing

[CONTRIBUTING.md](./CONTRIBUTING.md) covers the setup (everything is pinned with [mise](https://mise.jdx.dev/); `mise run check` runs what CI runs), the architecture, and how to add a kind, a widget or a component. Report security problems privately, as [SECURITY.md](./SECURITY.md) describes.

## License

Apache 2.0. See [LICENSE](./LICENSE).
