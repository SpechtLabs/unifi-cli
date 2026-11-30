---
name: unifi-config-as-code
description: Use when managing UniFi Network configuration as files with the `unifi` CLI - exporting or backing up a site's configuration to YAML manifests, checking a site for drift against a git repository, reviewing and applying manifest changes with `unifi diff` and `unifi apply`, pruning objects, copying configuration between sites, or setting up a GitOps or CI workflow for a UniFi controller.
---

# unifi: configuration as code

`unifi export` writes a site's configuration as manifests, `unifi diff` compares manifests with the controller, and `unifi apply` makes the controller match.
Load the `unifi` skill for the basics (contexts, `--output json`, confirmation rules); this skill covers the manifest workflow.

## The loop

```bash
unifi export --dir site/                          # 1. write the current state
# 2. edit files under site/
unifi diff -f site/ --recursive                   # 3. preview; exit 0 = in sync, 2 = differences, 1 = failed
# 4. show the diff to the user and wait for approval
unifi --context <ctx> apply -f site/ --recursive  # 5. apply
unifi diff -f site/ --recursive                   # 6. verify: must exit 0
```

**`unifi apply` creates and updates without asking for confirmation.**
Only deletions (`--prune`) prompt. The diff in step 3 is therefore the only review there is: never skip it, and never run `apply` on files the user has not seen the diff of.

`unifi apply --dry-run` prints the same plan as `unifi diff` and always exits 0 on success; use `diff` when you need the exit code.

`-f` here is `--filename`. (On `unifi events get`, `-f` is `--follow`; `--filter` has no short form anywhere.)

## Manifests

```yaml
apiVersion: network.unifi.specht-labs.de/v1alpha1
kind: Network
metadata:
  name: IoT              # objects are matched by kind + name within the site
  site: Default          # optional; default is the site of the context or of --site
spec:                    # the controller's own fields
  vlanId: 20
  isolationEnabled: true
```

- **Matching is by `kind` and `metadata.name`.** A new name creates an object. Renaming in a file creates a second object; it does not rename.
- **Manifests may be partial.** Fields a manifest does not mention keep their value on the controller. To change one field, a manifest with only that field under `spec` is enough.
- **`spec` uses the controller's field names.** Never invent fields: start from `unifi <subject> get <name> -o yaml` or from an export of an existing object. A top-level `spec` field that no object of the kind on the site has is **refused** by `diff` and `apply` with a "Did you mean" suggestion. Fix the name; do not pass `--force` to get past it unless the user confirms the field is real.
- **`kind` is the name `unifi resources get` lists** (`Network`, `WifiBroadcast`); case does not matter. A plural or a command name as `kind` is refused with the kind that was meant.
- A WiFi network with a personal security mode needs a passphrase; `apply` enforces it.
- Kinds and their plurals: `unifi resources get -o json` (`kind`, `plural`, `command`, `api`). Kinds with `"api": "internal"` use undocumented snake_case fields that can change between UniFi Network versions.
- A YAML file may hold several documents separated by `---`. `-f` takes a file, a directory (add `--recursive` for subdirectories), or `-` for stdin, and can be repeated.

## Export

```bash
unifi export                                  # everything, YAML stream on stdout
unifi export networks wifi "firewall policies"  # only these: every command name ("port forwards", "vpn servers"), kind (WifiBroadcast) or plural (wifi-broadcasts) works
unifi export --dir site/                      # site/<site>/<command>/<name>.yaml, one object per file, mode 0600
unifi export --file site.yaml                 # one file
unifi export --all-sites --dir config/        # every site, with metadata.site set
unifi export -o json                          # JSON array
```

Notices (the "Exported N objects" line) go to stderr, so `unifi export > file.yaml` is clean. The header has no timestamp: exporting an unchanged site twice gives identical output.

What an export leaves out, on purpose:

- object IDs (`--keep-ids` keeps them) and, for a single site, the site name;
- objects the controller defines itself, such as built-in firewall policies (`--include-system` adds them; they still cannot be applied);
- vouchers, unless you name the kind: `unifi export vouchers`;
- **secrets**, which read `<redacted>`.

`--dir` never deletes files. For an exact mirror, export into an empty directory.
If the export fails because the controller cannot list a kind (older UniFi Network), add `--skip-unavailable` and tell the user which kinds were skipped.

## Secrets

`<redacted>` in a manifest means "keep the value the controller has".
A redacted export applies cleanly to the site it came from and is safe to commit.

It cannot create an object that needs a secret on a controller that lacks it. `apply` then fails with:

```text
The new WiFi network "Lab" leaves "securityConfiguration.passphrase" redacted, and the controller has no value to keep for it.
```

When that happens, ask the user how they want to supply the secret. Do not run `unifi export --show-secrets` to get around it unless the user asks for it: that prints passphrases and keys into your context and onto disk.

A changed secret shows in a diff as `<redacted> → <redacted> (changed)`.
In a list (the servers of a RADIUS profile, for example) a redacted value is kept for the item the controller already has, matched by what identifies the item, so reordering a list is safe.

## Prune

```bash
unifi diff -f site/ -R --prune          # lines starting with "- delete" are what prune would remove
unifi apply -f site/ -R --prune --yes   # only after the user has seen exactly those lines
```

- Prune deletes objects that exist on the site but in none of the manifests, **only for kinds that appear in the manifests**. A directory of DNS records cannot delete a firewall policy.
- Settings, vouchers and controller-defined objects are never pruned.
- Without `--yes` and without a terminal, `apply --prune` fails before changing anything when it has deletions.
- List every object that would be deleted to the user, by kind and name, before asking for approval. Never pass `--prune --yes` as a default.

## Several sites and copying between sites

- `metadata.site` selects the site per manifest; a manifest naming a site the controller does not have fails the whole run before anything changes.
- **Manifests are not portable across sites or controllers yet.** Objects reference each other by controller ID (`network.networkId`, `zoneId`, `networkIds`, `native_networkconf_id`, `network_id`), and a manifest that refers to an object the target site does not have is **refused at plan time**, before anything changes:

  ```text
  ✗ The firewall policy "..." refers to the firewall zone "9f659c37-..." in "destination.zoneId", which site "Lake House" does not have.
  ```

  Do not try to "fix" this by guessing IDs. Kinds without references (DNS records, static routes, port forwards, matching lists) copy cleanly: leave `metadata.site` out and pass `--site <target>`. For kinds with references, tell the user it needs manual ID mapping (`unifi networks get --site <target> -o json`, `unifi firewall zones get --site <target> -o json`).

## Reading the plan as data

```bash
unifi diff -f site/ -R -o json \
  | jq -r '.[] | .site.name as $s | .steps[] | select(.action != "unchanged") | [$s, .action, .kind, .name] | @tsv'
```

Each site entry has `steps`; a step has `action` (`create`, `update`, `delete`, `unchanged`), `kind`, `name`, and for updates `changes` with `path`, `old`, `new`.
With `-o json`, exit code 2 still means differences and stdout still holds the plan.

## Checks before you apply

1. `unifi ctx current` and the `Site` line of the diff name the controller and site the user expects. Pass `--context` (and `--site` when manifests carry no `metadata.site`) explicitly on `apply`.
2. The diff contains only what the task intends. Unexpected updates usually mean the files are stale: someone changed the controller since the export. Stop and ask; do not overwrite.
3. No step touches `Internet`, `VPNServer`, `SiteToSiteVPN`, the management network, or firewall policies between the user's own zone and the gateway without the user explicitly knowing. A wrong value there can cut off access to the controller, including yours.
4. For `--prune`, the delete list was shown and approved.

After applying, run the diff again. Exit code 0 and the single line `No differences: N objects in sync.` confirm the site matches. If it reports differences, the controller normalized or rejected a value; show the remaining diff to the user.

## Recipes

**Back up a site**

```bash
unifi export --dir "backup/$(date +%F)"
```

Say that secrets are redacted and that this is configuration, not a controller backup (no statistics, no adoption state).

**Detect drift against a repository**

```bash
unifi diff -f . --recursive; echo "exit=$?"     # 0 in sync, 2 drift
```

On drift, show the diff and ask which side is right: re-export to accept the controller's state, or apply to restore the repository's.

**Change one field on several objects**

Edit the exported files (or write partial manifests), then diff and apply. Example, turning on isolation for two networks:

```yaml
apiVersion: network.unifi.specht-labs.de/v1alpha1
kind: Network
metadata: {name: IoT}
spec: {isolationEnabled: true}
---
apiVersion: network.unifi.specht-labs.de/v1alpha1
kind: Network
metadata: {name: Guest}
spec: {isolationEnabled: true}
```

**Set up a drift check in CI**

The job needs `unifi` on `PATH`, a configuration file with the context (`UNIFI_CONFIG`), and the key as a secret in `UNIFI_API_KEY`. Recommend a key from a view-only administrator, since `diff` only reads. The command is `unifi diff -f <dir> --recursive`; the job fails on exit code 2.

## Mistakes to avoid

- Running `apply` without a prior `diff`, because "it only updates".
- Treating exit code 2 from `diff` as a failure.
- Inventing `spec` fields from memory of the UniFi web interface. Field names come from real objects only, and unknown ones are refused.
- Passing `--force` to silence an unknown-field error. It is for fields the controller knows but the site does not use yet, which is rare.
- Applying manifests exported from one site to another without replacing ID references.
- Using `--show-secrets` to make an error go away.
- Putting `--prune --yes` into a script or CI job the user did not explicitly ask to delete things.
