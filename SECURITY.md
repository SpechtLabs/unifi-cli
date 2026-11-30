# Security policy

unifi-cli holds API keys for network controllers, so vulnerability reports get priority over everything else.

## Supported versions

Only the latest release receives security fixes.
Upgrade to the latest version before reporting, in case the problem is already fixed.

## Report a vulnerability

Report vulnerabilities privately through [GitHub security advisories](https://github.com/SpechtLabs/unifi-cli/security/advisories/new).
Do not open a public issue for them.

Include:

- the version (`unifi version`) and how you installed it,
- what an attacker can do and what they need for it,
- steps or a proof of concept that reproduce the problem.

Remove real API keys and addresses from everything you send.

Reports are acknowledged as soon as possible.
Once a fix is released, the advisory is published and credits you, unless you ask to stay anonymous.

## Scope

In scope:

- credential handling: keys leaking into the configuration file, arguments, output, or logs,
- TLS verification of controller connections, certificate pinning, and anything that sends an API key to another origin than the one it was issued for,
- anything that makes `unifi` run or write something the user did not ask for, for example through a crafted manifest, theme, or controller response,
- the release pipeline and its artifacts.

Out of scope:

- vulnerabilities in UniFi Network itself or in Ubiquiti's cloud services, which belong with [Ubiquiti's security team](https://www.ui.com/trust-center),
- `unifi-mock`, the demo controller: it ships fixed demo credentials by design, listens on loopback unless told otherwise, and must not be exposed to an untrusted network.

## Verify a release

Every release carries a `checksums.txt` and a keyless [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) signature for it, `checksums.txt.sigstore.json`.
Verify the signature, then the archive against its checksum:

```bash
cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity https://github.com/SpechtLabs/unifi-cli/.github/workflows/release.yaml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
sha256sum --check --ignore-missing checksums.txt
```
