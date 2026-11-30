---
title: Log in
createTime: 2026/11/30 10:00:00
---

`unifi login` signs in to a UniFi console and creates a [context](contexts.md) for it.
There are three ways to sign in, and they differ in where the API key comes from and which path requests take.

| Mode | Key from | Reaches | Use it when |
| --- | --- | --- | --- |
| Cloud (default) | [unifi.ui.com](https://unifi.ui.com), Settings → API Keys | every console of your UI account, through the cloud connector | you're not on the console's network, or you manage several consoles |
| `--local` | the console, Settings → Control Plane → Integrations | that one console, directly | you're on its network and want no cloud in the path |
| `--sso` | created for you after e-mail, password and one-time code | same as cloud | you can't create a key by hand; experimental |

## Sign in through the cloud

1. Open [unifi.ui.com](https://unifi.ui.com) and sign in with your UI account.
1. Go to **Settings → API Keys** and create a key. Copy it right away, because the page shows it once.
1. Run the sign-in:

   ```bash
   unifi login
   ```

On a terminal, `unifi login` explains these steps, offers to open the API keys page in your browser (suppress that with `--no-browser`), and asks for the key with hidden input.
It then verifies the key against the Site Manager API, lists the consoles of the account, and lets you pick the console and its default site.

The key you get from unifi.ui.com is a Site Manager API key.
Requests to the Network application travel to `api.ui.com` and from there through the cloud connector to your console, so the console has to be online and connected to the UI cloud.

If the account has several consoles and you want all of them, create one context per console in one go:

```bash
unifi login --all-consoles
```

The contexts share one account entry and one stored key.

## Sign in to a console on your network

1. In the UniFi Network application, go to **Settings → Control Plane → Integrations** and create an API key.
1. Sign in with the console's address:

   ```bash
   unifi login --local --address https://192.168.1.1 --insecure-skip-tls-verify
   ```

The address is the console itself, such as `https://unifi.local` or `https://192.168.1.1`; unifi-cli adds the `/proxy/network` path that UniFi OS consoles serve the Network application under.
A self-hosted UniFi Network Server has no such prefix and listens on port 8443.
Give it an address with an explicit path and unifi-cli uses the address as it is: `--address https://controller.example.net:8443/`.

A local key belongs to the administrator who created it.
A key of a view-only administrator can read everything and change nothing, which is a sensible choice for monitoring and for agents that should only look.

### Self-signed certificates

Consoles ship with a self-signed certificate, so a plain sign-in fails with "The TLS certificate of ... is not trusted".
You have two options.

`--insecure-skip-tls-verify` turns verification off for this controller.
It's quick, and it means anyone who can intercept the connection can read your API key.

`--ca-file` keeps verification on and trusts exactly one certificate.
Export the console's certificate once, check its fingerprint against the one the web interface shows, and point the sign-in at the file:

```bash
openssl s_client -connect 192.168.1.1:443 -showcerts </dev/null 2>/dev/null \
  | openssl x509 -outform PEM > ~/.config/unifi-cli/udm.pem

unifi login --local --address https://192.168.1.1 --ca-file ~/.config/unifi-cli/udm.pem
```

The certificate has to cover the name or address you connect to.
If it names `unifi.local` only, sign in with `--address https://unifi.local`.

Both settings are stored on the controller entry in the configuration (`insecureSkipTlsVerify`, `caFile`) and can be changed later with `unifi config edit`.
They apply to local controllers only: `unifi login` rejects `--insecure-skip-tls-verify` without `--local`.

## Sign in with e-mail and password (experimental)

```bash
unifi login --sso --username me@example.com
```

This asks for your UI account's password and the current code of your authenticator app, signs in to the UI account service, creates a Site Manager API key for you, and continues as the cloud sign-in.
The password isn't stored anywhere; the created key is.

Treat this mode as a convenience that may break.
It relies on endpoints Ubiquiti doesn't document, and a change on their side can stop it from working without notice.
Creating the key by hand always works.

## Sign in without a terminal

Scripts, CI jobs and agents pass everything as flags.
The API key is read from `--api-key-stdin`, from the `UNIFI_API_KEY` environment variable, or from `--api-key`, in that order of preference.
Avoid `--api-key` where you can, because command-line arguments are visible to other users of the machine and end up in shell history.

```bash
# Key on standard input, console and site as flags
unifi login --api-key-stdin --console "Dream Machine" --site Default --name home < key.txt

# Local controller, key from the environment
UNIFI_API_KEY="$(pass show unifi/home)" unifi login --local \
  --address https://192.168.1.1 --ca-file udm.pem --name home
```

Without a terminal, `unifi login` never guesses.
When the account has more than one console and neither `--console` nor `--all-consoles` is given, it fails and lists the consoles it found.

Two flags control the result.
`--name` sets the context name; an existing context of that name is replaced, which is how you sign a context in again after rotating a key.
`--no-switch` keeps the current context as it is.

### CI without a stored key

A CI job doesn't need `unifi login` to store anything.
`UNIFI_API_KEY` overrides every stored key for every account, so a job can commit a configuration file with the contexts and inject the key as a secret:

```bash
export UNIFI_CONFIG=ci/unifi-config.yaml
export UNIFI_API_KEY="${UNIFI_API_KEY_FROM_CI_SECRET}"
unifi diff -f site/ --recursive
```

[`examples/config.yaml`](https://github.com/SpechtLabs/unifi-cli/blob/main/examples/config.yaml) is such a file for the demo controller.

In a container or on a runner where a job does call `unifi login`, set `UNIFI_CREDENTIAL_STORE=file` so the key goes to `credentials.yaml` next to the configuration file instead of a keychain that isn't there; see [where the key is stored](#where-the-key-is-stored).

## Where the key is stored

unifi-cli asks three stores in order and uses the first that has a key for the account:

1. The `UNIFI_API_KEY` environment variable. Read-only, and it answers for every account.
1. The operating system keychain: the macOS Keychain, the Secret Service on Linux (GNOME Keyring, KWallet), the Windows Credential Manager. Each account is one entry under the service name `unifi-cli`. A configuration file at another location (`UNIFI_CONFIG`) gets a service of its own, `unifi-cli:<path>`, so a demo or test setup can't overwrite the key of a same-named account in your real one.
1. A credentials file, `~/.config/unifi-cli/credentials.yaml`, for machines without a keychain such as headless servers. unifi-cli creates it readable by you alone and refuses to read it when its permissions are wider.

`unifi login` writes to the keychain and falls back to the file when no keychain is available.
The configuration file never holds a key.

To decide for yourself, set `UNIFI_CREDENTIAL_STORE`.
`file` never touches the keychain, which suits containers, headless servers and throwaway setups; `keyring` refuses to fall back to the file.

```bash
UNIFI_CREDENTIAL_STORE=file unifi login --local --address https://192.168.1.1 --ca-file udm.pem
```

The variable has to be set for later commands too, since it also decides where keys are looked up.

`unifi ctx describe` tells you which store answers for a context:

```console
$ unifi ctx describe demo --offline
demo  ● current  ○ not checked

Context
Name          demo
Default site  Default

Account
Name          demo
Type          local (API key of the controller, direct connection)
API key       stored in the keyring credential store

Controller
Name          demo
Address       https://localhost:8443
TLS           certificate is not verified
```

## Sign out

```bash
unifi logout            # the current context
unifi logout lab --yes  # a named one, without the confirmation
unifi logout --all
```

Signing out removes the context from the configuration.
Its account and controller go too when no other context uses them, together with the stored key.

The key itself stays valid on Ubiquiti's side.
If it should stop working, revoke it where you created it.

## When it fails

| Message | Likely cause |
| --- | --- |
| The API key could not be verified with the UniFi Site Manager. | The key was copied incompletely, or it's a local key; local keys need `--local`. |
| The controller rejected the API key. | The key was deleted or expired on the console. |
| The TLS certificate of ... is not trusted. | Self-signed certificate; see [above](#self-signed-certificates). |
| The account has 2 consoles, and no terminal is attached to ask which one to use. | Pass `--console <name>` or `--all-consoles`. |

The [troubleshooting guide](troubleshooting.md) covers connection problems in more depth.
