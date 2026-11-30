---
title: unifi theme
---

List, preview and select themes.

**Aliases:** `themes`

List, preview and select the theme unifi-cli renders with.

A theme defines the colors for dark and for light terminals, the border
style and the glyph set. Several themes are built in; your own live as
\<name\>.yaml in the themes directory and may extend a built-in one.
`--theme` and `--color-scheme` override the configured theme for one
command.

## Commands

- [`unifi theme get`](#unifi-theme-get): List the themes, or print the definition of one
- [`unifi theme new`](#unifi-theme-new): Scaffold a theme file of your own
- [`unifi theme path`](#unifi-theme-path): Print the directory your own themes live in
- [`unifi theme preview`](#unifi-theme-preview): Show a theme on real components
- [`unifi theme use`](#unifi-theme-use): Select the theme unifi-cli renders with

## unifi theme get

List the themes, or print the definition of one.

**Usage**

```text
unifi theme get [theme] [flags]
```

**Aliases:** `list`, `ls`

List the built-in themes and your own, marking the configured one.

With a name, print that theme's definition as YAML with the themes it
extends merged in: a complete theme file, ready to save and adapt.

**Examples**

```sh
unifi theme get
unifi theme get nord
unifi theme get nord > ~/.config/unifi-cli/themes/my-nord.yaml
unifi theme get --output json
```

## unifi theme new

Scaffold a theme file of your own.

**Usage**

```text
unifi theme new <name> [flags]
```

**Aliases:** `create`

Scaffold \<name\>.yaml in the themes directory.

The new theme extends an existing one, so it works right away: the file
lists every token with the inherited value as a comment, ready to be
uncommented and changed. It starts with a schema reference, so editors
with a YAML language server complete and validate it.

**Examples**

```sh
unifi theme new homelab
unifi theme new arctic --extends nord
unifi theme new homelab && unifi theme preview homelab
```

**Flags**

| Flag | Description |
| --- | --- |
| `--extends <string>` | theme the new one inherits from (default `unifi`) |

## unifi theme path

Print the directory your own themes live in.

**Usage**

```text
unifi theme path [flags]
```

Print the directory your own themes live in. Every \<name\>.yaml file in
it is a theme; one named like a built-in theme replaces it.

**Examples**

```sh
unifi theme path
ls "$(unifi theme path)"
```

## unifi theme preview

Show a theme on real components.

**Usage**

```text
unifi theme preview [theme] [flags]
```

**Aliases:** `show`

Show a theme on the components the commands and the dashboard are built
from: a header, a table, status marks, gauges, graphs and panels.

The dark and the light variant are both shown, each on its own
background, side by side when the terminal is wide enough. Without a
name the configured theme is shown. `--all` shows every theme as a
compact card in the color scheme of your terminal; pick another with
`--color-scheme`.

**Examples**

```sh
unifi theme preview
unifi theme preview nord
unifi theme preview --all
unifi theme preview --all --color-scheme light
```

**Flags**

| Flag | Description |
| --- | --- |
| `--all` | preview every theme compactly |

## unifi theme use

Select the theme unifi-cli renders with.

**Usage**

```text
unifi theme use <theme> [flags]
```

**Aliases:** `set`

Select the theme unifi-cli renders with and save it as a preference.

The theme is loaded for dark and for light terminals first, so a theme
file with a mistake is reported instead of selected.

**Examples**

```sh
unifi theme use nord
unifi theme use unifi
```

## Global flags

These flags are accepted by every command.

| Flag | Description |
| --- | --- |
| `--color-scheme <string>` | color scheme: auto, dark or light |
| `--context <string>` | context to use instead of the current one |
| `-o`, `--output <string>` | output format: text, wide, json, yaml |
| `-s`, `--site <string>` | site to act on instead of the context's default site |
| `--theme <string>` | theme to render with instead of the configured one |
