---
pageLayout: home
externalLinkIcon: false

config:
  - type: doc-hero
    hero:
      name: unifi-cli
      text: Your whole UniFi network from the terminal
      tagline: Clients, devices, switch ports and settings behind one command grammar, with a live dashboard, configuration as code, and JSON output for scripts and agents.
      image: /logo.png
      actions:
        - text: Get started →
          link: /getting-started/quick
          theme: brand
          icon: mdi:rocket-launch
        - text: Read the guides →
          link: /guides/clients
          theme: alt
          icon: mdi:book-open-page-variant

  - type: custom

  - type: features
    title: What it does
    description: Each of these is a command you can run today.
    features:
      - title: One grammar
        icon: mdi:console-line
        details: Every command reads unifi <subject> <verb>. Learn get, describe, create, set, edit and delete once; they work the same for networks, WiFi, firewall policies, DNS records, VPN servers and 17 more kinds.
      - title: Ports by name
        icon: mdi:ethernet
        details: unifi ports poe "Core Switch" "Camera Driveway" off. Ports answer to the names you gave them, to numbers, and to ranges such as 9-12.
      - title: Contexts for every controller
        icon: mdi:layers
        details: A context pairs an account with a controller and a default site, the way kubectl does it. unifi --context office --site Warehouse clients get.
      - title: Live dashboard and topology
        icon: mdi:monitor-dashboard
        details: unifi dashboard draws health, traffic, clients and events from 17 configurable widgets. unifi topology draws the site from the internet down to each access point.
      - title: Configuration as code
        icon: mdi:file-check
        details: unifi export writes the site as YAML manifests, unifi diff shows drift with an exit code for CI, and unifi apply reconciles the controller.
      - title: Keys in the keychain
        icon: mdi:key-variant
        details: API keys live in the operating system keychain, or in a file only you can read where there is none, and never in the configuration file. Secrets in output read <redacted> unless you ask for them.
      - title: A switch-style shell
        icon: mdi:console
        details: unifi shell is an interactive console in the style of a network operating system. conf t, interface "Core Switch" NAS, poe off.
      - title: Built for agents too
        icon: mdi:robot-happy
        details: Every command prints undecorated JSON or YAML with --output, and a Claude Code and Codex plugin teaches agents the grammar and the safe order of operations.

  - type: VPListCompare
    title: "Web interface vs. unifi-cli"
    description: "The same network, two ways to run it"
    left:
      title: "The web interface"
      description: "Made for clicking through one controller"
      items:
        - title: "One browser tab per console"
          description: "Switching networks means switching tabs"
        - title: "Changes by hand"
          description: "Every setting is a form, and nothing in your repository records what changed"
        - title: "Hard to script"
          description: "Renaming twelve ports means twelve dialogs"
        - title: "No review step"
          description: "A change is live the moment you press apply"

    right:
      title: "unifi-cli"
      description: "Made for the terminal, scripts and agents"
      items:
        - title: "unifi --context office clients get"
          description: "Any controller and site, one flag away"
        - title: "unifi export --dir config/"
          description: "The site as YAML files, ready for git"
        - title: "unifi ports poe \"Core Switch\" 9-12 off"
          description: "Ranges and names instead of dialogs"
        - title: "unifi diff -f config/ -R"
          description: "See what would change before unifi apply changes it"

  - type: VPReleases
    repo: SpechtLabs/unifi-cli

  - type: VPContributors
    repo: SpechtLabs/unifi-cli
---

::: cast src=/casts/home.cast title="Clients, a switch faceplate and the live dashboard" rows=46
:::

Recorded against the demo controller that ships with the project: a client list, the ports of a switch, and the live dashboard with its three tabs.

`unifi` is a command-line client and terminal UI for the UniFi Network application.
It talks to a console on your network with a local API key, or to every console of your UI account through the Site Manager cloud connector.

::: terminal The ports of a switch, drawn the way they sit in the rack

```console
$ unifi ports get "Core Switch" --poe
╭─ Core Switch ─────────────────────────────────────── 18/26 up · PoE 68.9 W ─╮
│  1   3   5   7   9  11    13  15  17  19  21  23      25                    │
│  ▄   ▄   ▂   ▄   ▂ϟ  ▂ϟ    ▄   □   ▆ϟ  ▆   ▂   ×       █↑                   │
│  ▄   ▂   ▄   □   ▂ϟ  ▂ϟ    □   □   ▆ϟ  □   □   □       █                    │
│  2   4   6   8  10  12    14  16  18  20  22  24      26                    │
│                                                                             │
│ █ 10 GbE  ▆ 2.5 GbE  ▄ 1 GbE  ▂ 100 FE  □ down  × disabled  ϟ PoE  ↑ uplink │
╰─────────────────────────────────────────────────────────────────────────────╯

 #  NAME               STATUS    SPEED  POE          PROFILE  NETWORK  CONNECTED TO
 9  Camera Front Door  Up       100 FE  auto 4.1 W   IoT      IoT      Camera Front Door
10  Camera Driveway    Up       100 FE  auto 5.3 W   IoT      IoT      Camera Driveway
11  Camera Backyard    Up       100 FE  auto 3.9 W   IoT      IoT      Camera Backyard
12  Intercom           Up       100 FE  auto 2.8 W   IoT      IoT      Intercom
17  AP Living Room     Up      2.5 GbE  auto 14.2 W  Trunk    Default  AP Living Room
18  Office Switch      Up      2.5 GbE  auto 38.5 W  Trunk    Default  Office Switch
$ unifi ports poe "Core Switch" "Camera Driveway" cycle --yes
✓ Power-cycled port 10 "Camera Driveway" of Core Switch.
  → The powered device needs a minute to boot.
```

:::

The output above comes from the [demo controller](guides/demo.md) that ships with the project, so you can reproduce it without any hardware.
The traffic columns of the table are cut here to fit the page.

## Install

```bash
brew install --cask spechtlabs/tap/unifi-cli
```

Other platforms and methods are in the [installation guide](getting-started/installation.md).
Then sign in and look around:

```bash
unifi login
unifi clients get
unifi dashboard
```

The [quick start](getting-started/quick.md) walks through a first session in a few minutes.

## Scope

unifi-cli manages the UniFi Network application.
UniFi Protect and UniFi Access are not supported in this release.
The [API coverage](understanding/api-coverage.md) page lists which commands use the official Network API and which depend on the controller's internal API.
