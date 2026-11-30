---
title: unifi export
---

Dump the site's configuration as manifests.

**Usage**

```text
unifi export [kind...] [flags]
```

Dump the configuration of the site as manifests, ready for version control
and for `unifi apply`. Without arguments every kind is exported; name kinds
to export only those (see `unifi resources get`).

By default the manifests go to standard output as a YAML stream led by a
comment that names the site, the controller version and the time;
`--output json` prints a JSON array instead. `--file` writes one file,
`--dir` a tree of `<site>/<kind>/<name>.yaml` with one object per file
and a stable order, so a re-export shows up as a clean diff. `--dir` never
deletes files; export into an empty directory for an exact mirror.

Manifests omit the controller's object IDs and, for a single site, the
site name, so they can be applied to another site or controller. Objects
that share a name and cannot be told apart otherwise keep their ID.
`--keep-ids` keeps all IDs, `--all-sites` exports every site and records
each object's site in metadata.site.

What is not your configuration is left out: objects the system defines
and does not let you change (`--include-system` keeps them) and hotspot
vouchers (name the kind to export them: `unifi export vouchers`).

Secrets such as WiFi passphrases, RADIUS secrets and VPN keys are written
as `<redacted>`, which `unifi apply` reads as "keep the value the
controller has"; such an export restores everything but the secrets.
`--show-secrets` writes the real values: they then sit in your terminal
or file in plain text. Files are written readable only by you; keep them
out of public repositories.

**Examples**

```sh
unifi export
unifi export networks wifi-broadcasts --output json
unifi export --file site.yaml
unifi export --dir config/ --all-sites
unifi export --skip-unavailable | unifi diff -f - --site "Lake House"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--all-sites` | export every site of the controller |
| `--dir <directory>` | write one file per object below this directory |
| `--file <file>` | write the manifests to this file instead of standard output |
| `--include-system` | also export objects the system defines and nobody can change |
| `--keep-ids` | keep the controller's object IDs in metadata.id |
| `--show-secrets` | write secrets in plain text instead of \<redacted\>; they end up in your terminal or file |
| `--skip-unavailable` | skip kinds the controller cannot list instead of failing |

## Global flags

These flags are accepted by every command.

| Flag | Description |
| --- | --- |
| `--color-scheme <string>` | color scheme: auto, dark or light |
| `--context <string>` | context to use instead of the current one |
| `-o`, `--output <string>` | output format: text, wide, json, yaml |
| `-s`, `--site <string>` | site to act on instead of the context's default site |
| `--theme <string>` | theme to render with instead of the configured one |
