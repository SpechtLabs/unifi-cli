<!--
The pull request title becomes the commit on main and feeds release-please, so
it must follow Conventional Commits, for example:
  feat(clients): add the reconnect verb
  fix(apply): keep the port order stable in diffs
-->

## What and why

<!-- What does this change, and what problem does it solve? Link the issue if there is one. -->

## How to verify

<!-- The commands a reviewer can run, and what they should see. -->

## Checklist

- [ ] `mise run check` passes
- [ ] `mise run e2e` passes, if the change touches commands or the client
- [ ] New or changed output has golden files, and I reviewed their diff
- [ ] Documentation under `docs/` is updated, and `mise run docs:reference` was run if commands or flags changed
