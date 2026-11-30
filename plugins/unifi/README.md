# unifi plugin

A plugin for Claude Code and Codex that teaches coding agents to operate a UniFi network with [`unifi`](https://github.com/SpechtLabs/unifi-cli), the command-line client for UniFi Network.

## What's in it

Three skills, each loaded when a task calls for it:

| Skill | Use |
| --- | --- |
| [`unifi`](skills/unifi/SKILL.md) | The operating manual: the `unifi <subject> <verb>` grammar, `--output json`, discovering contexts and sites, filters, port management by name, which commands need confirmation, exit codes, common errors, and recipes such as "which clients have weak signal" or "turn PoE off on a port". |
| [`unifi-config-as-code`](skills/unifi-config-as-code/SKILL.md) | The manifest workflow: `unifi export`, `unifi diff`, `unifi apply`, pruning, secrets, several sites, drift detection. |
| [`unifi-troubleshooting`](skills/unifi-troubleshooting/SKILL.md) | Diagnosing CLI failures (TLS, 401 and 403, rate limits, older controllers) and network problems (offline devices, weak WiFi, PoE, slow links, what changed). |

The skills share one stance on safety.
Agents read first, preview changes with `--dry-run` or `unifi diff`, show the plan to the person they work for, and pass `--yes` only after that person agreed.
They don't restart devices, cut PoE, block clients or delete objects on their own initiative.

## Requirements

- The `unifi` binary on `PATH`. See the [installation guide](https://unifi-cli.specht-labs.de/getting-started/installation).
- At least one context that is signed in. `unifi login` is interactive, so run it yourself before you hand the terminal to an agent, or provide a configuration file through `UNIFI_CONFIG` and a key through `UNIFI_API_KEY`.
- `jq`, which the recipes use to filter JSON.

If the agent should only look and never change anything, sign it in with an API key created by a view-only administrator.
The controller then refuses every change, whatever the agent attempts.

## Install in Claude Code

```text
/plugin marketplace add SpechtLabs/unifi-cli
/plugin install unifi@unifi-cli
```

From a local checkout, add the marketplace by path instead:

```text
/plugin marketplace add ./path/to/unifi-cli
/plugin install unifi@unifi-cli
```

## Install in Codex

From a checkout of the repository:

```text
codex plugin marketplace add .agents/plugins
codex plugin install unifi
```

## Try it

With the [demo controller](https://unifi-cli.specht-labs.de/guides/demo) running and a `demo` context signed in, ask the agent:

- "Which clients on my UniFi network have weak WiFi signal?"
- "What's offline, and what does it take down with it?"
- "Power-cycle the camera on the driveway." It should find the port, tell you what it powers, and ask before it acts.
- "Export my network configuration and tell me what differs from the files in `site/`."

More on using unifi-cli from agents, including the output and exit-code contract, is in the [agents guide](https://unifi-cli.specht-labs.de/guides/agents).
