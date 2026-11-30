---
title: unifi dashboard
---

Show the live dashboard of the site.

**Usage**

```text
unifi dashboard [flags]
```

**Aliases:** `dash`

Show the dashboard of the site: health, internet, traffic, clients, devices
and events, laid out from the widgets configured under
`preferences.dashboard` in the configuration.

In a terminal the dashboard is a full-screen view that refreshes itself;
press ? for its keys. In a pipe, or with --once, it draws a single frame.
Widget types: health, internet, isp, traffic, clients, top-clients, top-aps, air-view, devices, events, wans, poe, networks, wifi-experience, top-apps, ports, text.

**Examples**

```sh
unifi dashboard
unifi dashboard --refresh 2s
unifi dashboard --once
unifi dashboard --once --widget traffic --widget clients
unifi dashboard --list-widgets
unifi dashboard --output json
```

**Flags**

| Flag | Description |
| --- | --- |
| `--list-widgets` | list the widget types with their options |
| `--once` | draw a single frame and exit, even in a terminal |
| `--refresh <string>` | interval between refreshes, such as 5s (default: the configured one) |
| `-w`, `--watch` | open the full-screen view; fails when not in a terminal |
| `--widget <stringArray>` | show only this widget type, and with --output only its data; repeat for several |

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
