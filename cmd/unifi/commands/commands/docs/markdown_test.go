package docs

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestInline(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		text string
		want string
	}{
		{name: "plain text", text: "List connected clients", want: "List connected clients"},
		{name: "placeholder is escaped", text: "Switch to <context>", want: `Switch to \<context\>`},
		{name: "code spans are kept", text: "Run `unifi ctx use <name>` first", want: "Run `unifi ctx use <name>` first"},
		{name: "bare URL becomes a link", text: "See https://unifi.ui.com.", want: "See <https://unifi.ui.com>."},
		{name: "URL with underscores is not escaped", text: "at https://example.com/a_b_c now", want: "at <https://example.com/a_b_c> now"},
		{name: "emphasis markers are escaped", text: "a *bold* snake_case [x]", want: `a \*bold\* snake\_case \[x\]`},
		{name: "unpaired backtick", text: "it`s <odd>", want: `it's \<odd\>`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := inline(tc.text); got != tc.want {
				t.Errorf("inline(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

func TestProse(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		text string
		want string
	}{
		{name: "empty", text: "", want: "\n"},
		{
			name: "paragraphs",
			text: "First line\nsecond line.\n\n\nSecond paragraph.   ",
			want: "First line\nsecond line.\n\nSecond paragraph.\n",
		},
		{
			name: "indented lines become a code block",
			text: "Install it:\n\n  # this session\n  source <(unifi completion zsh)\n\n  # every session\n  unifi completion zsh > _unifi\n\nDone.",
			want: "Install it:\n\n```text\n# this session\nsource <(unifi completion zsh)\n\n# every session\nunifi completion zsh > _unifi\n```\n\nDone.\n",
		},
		{
			name: "a list directly after its lead-in gets a blank line",
			text: "Modes:\n- cloud <key>\n* local\n1. sso\nAfterwards.",
			want: "Modes:\n\n- cloud \\<key\\>\n- local\n- sso\n\nAfterwards.\n",
		},
		{
			name: "a leading hash is not a heading",
			text: "# not a heading",
			want: "\\# not a heading\n",
		},
		{
			name: "tabs indent code",
			text: "Go:\n\n\tfmt.Println()",
			want: "Go:\n\n```text\nfmt.Println()\n```\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			doc := &document{}
			doc.prose(tc.text)

			if got := doc.String(); got != tc.want {
				t.Errorf("prose(%q) =\n%q\nwant\n%q", tc.text, got, tc.want)
			}
		})
	}
}

func TestDedent(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		block string
		want  string
	}{
		{name: "shared indentation is removed", block: "  a\n    b\n  c", want: "a\n  b\nc"},
		{name: "blank lines do not count", block: "  a\n\n  b", want: "a\n\nb"},
		{name: "nothing to remove", block: "a\n  b", want: "a\n  b"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := dedent(tc.block); got != tc.want {
				t.Errorf("dedent(%q) = %q, want %q", tc.block, got, tc.want)
			}
		})
	}
}

// tree builds a small command tree with every feature the generator handles.
func tree() *cobra.Command {
	run := func(*cobra.Command, []string) error { return nil }

	root := &cobra.Command{Use: "unifi", Long: "unifi controls a UniFi network."}
	root.AddGroup(&cobra.Group{ID: "network", Title: "Network:"}, &cobra.Group{ID: "cli", Title: "Contexts and CLI:"})
	root.PersistentFlags().StringP("output", "o", "", "output format: text, json")
	root.PersistentFlags().String("secret", "", "hidden")
	_ = root.PersistentFlags().MarkHidden("secret")

	widgets := &cobra.Command{Use: "widgets", Aliases: []string{"widget"}, Short: "Manage widgets", GroupID: "network", RunE: run}
	widgets.PersistentFlags().String("shelf", "", "shelf the widgets are on")

	get := &cobra.Command{
		Use: "get [widget]", Aliases: []string{"list", "ls"}, Short: "List widgets, or show one",
		Long:    "List the widgets.\n\nFilter with terms such as `size<3|color=red`:\n- size\n- color",
		Example: "  unifi widgets get\n  unifi widgets get sprocket --output json",
		RunE:    run,
	}
	get.Flags().StringP("filter", "f", "", "filter expression, such as `expr` a|b")
	get.Flags().Int("limit", 20, "show at most this many")
	get.Flags().Bool("all", false, "include retired widgets")

	hidden := &cobra.Command{Use: "debug", Short: "Hidden", Hidden: true, RunE: run}
	widgets.AddCommand(get, &cobra.Command{Use: "delete <widget>", Short: "Delete a widget", RunE: run}, hidden)

	login := &cobra.Command{Use: "login", Short: "Sign in at https://unifi.ui.com", GroupID: "cli", RunE: run}
	login.Flags().String("name", "", "context name")

	root.AddCommand(widgets, login,
		&cobra.Command{Use: "zeta", Short: "Ungrouped", RunE: run},
		&cobra.Command{Use: "help", Short: "Help about any command", RunE: run},
		&cobra.Command{Use: "internal", Short: "Hidden", Hidden: true, RunE: run},
	)

	return root
}

func TestPages(t *testing.T) {
	t.Parallel()

	rendered := pages(tree())

	files := make([]string, 0, len(rendered))
	byFile := map[string]string{}

	for _, rendering := range rendered {
		files = append(files, rendering.file)
		byFile[rendering.file] = rendering.content
	}

	if got, want := strings.Join(files, " "), "README.md login.md widgets.md zeta.md"; got != want {
		t.Fatalf("pages = %q, want %q", got, want)
	}

	wantIndex := `---
title: CLI reference
---

Every command of ` + "`unifi`, generated from the binary's own help with `unifi docs generate`" + `. Each page covers one top-level command with all of its subcommands.

unifi controls a UniFi network.

## Network

- [` + "`unifi widgets`" + `](widgets.md): Manage widgets

## Contexts and CLI

- [` + "`unifi login`" + `](login.md): Sign in at <https://unifi.ui.com>

## Other

- [` + "`unifi zeta`" + `](zeta.md): Ungrouped

## Global flags

These flags are accepted by every command.

| Flag | Description |
| --- | --- |
| ` + "`-o`, `--output <string>`" + ` | output format: text, json |
`

	if got := byFile["README.md"]; got != wantIndex {
		t.Errorf("README.md =\n%s\nwant\n%s", got, wantIndex)
	}

	wantWidgets := `---
title: unifi widgets
---

Manage widgets.

**Aliases:** ` + "`widget`" + `

**Flags**

| Flag | Description |
| --- | --- |
| ` + "`--shelf <string>`" + ` | shelf the widgets are on |

## Commands

- [` + "`unifi widgets delete`" + `](#unifi-widgets-delete): Delete a widget
- [` + "`unifi widgets get`" + `](#unifi-widgets-get): List widgets, or show one

## unifi widgets delete

Delete a widget.

**Usage**

` + "```text\nunifi widgets delete <widget> [flags]\n```" + `

**Inherited flags**

| Flag | Description |
| --- | --- |
| ` + "`--shelf <string>`" + ` | shelf the widgets are on |

## unifi widgets get

List widgets, or show one.

**Usage**

` + "```text\nunifi widgets get [widget] [flags]\n```" + `

**Aliases:** ` + "`list`, `ls`" + `

List the widgets.

Filter with terms such as ` + "`size<3|color=red`" + `:

- size
- color

**Examples**

` + "```sh\nunifi widgets get\nunifi widgets get sprocket --output json\n```" + `

**Flags**

| Flag | Description |
| --- | --- |
| ` + "`--all`" + ` | include retired widgets |
| ` + "`-f`, `--filter <expr>`" + ` | filter expression, such as expr a\|b |
| ` + "`--limit <int>`" + ` | show at most this many (default ` + "`20`" + `) |

**Inherited flags**

| Flag | Description |
| --- | --- |
| ` + "`--shelf <string>`" + ` | shelf the widgets are on |

## Global flags

These flags are accepted by every command.

| Flag | Description |
| --- | --- |
| ` + "`-o`, `--output <string>`" + ` | output format: text, json |
`

	if got := byFile["widgets.md"]; got != wantWidgets {
		t.Errorf("widgets.md =\n%s\nwant\n%s", got, wantWidgets)
	}

	for file, content := range byFile {
		assertLintClean(t, file, content)
	}
}

// assertLintClean checks the structural rules of .markdownlint-cli2.yaml that
// a generator can break: front matter first, no body first-level heading, no
// trailing spaces, no double blank lines, one trailing newline, tagged
// fences.
func assertLintClean(t *testing.T, file, content string) {
	t.Helper()

	if !strings.HasPrefix(content, "---\ntitle: ") {
		t.Errorf("%s does not start with front matter carrying a title", file)
	}

	if !strings.HasSuffix(content, "\n") || strings.HasSuffix(content, "\n\n") {
		t.Errorf("%s does not end with exactly one newline", file)
	}

	if strings.Contains(content, "\n\n\n") {
		t.Errorf("%s contains consecutive blank lines", file)
	}

	fenced := false

	for number, line := range strings.Split(content, "\n") {
		if line != strings.TrimRight(line, " \t") {
			t.Errorf("%s:%d has trailing whitespace", file, number+1)
		}

		if strings.HasPrefix(line, "```") {
			fenced = !fenced
			if fenced && strings.TrimLeft(line, "`") == "" {
				t.Errorf("%s:%d opens a code block without a language", file, number+1)
			}

			continue
		}

		if !fenced && strings.HasPrefix(line, "# ") {
			t.Errorf("%s:%d is a first-level heading; the title belongs in the front matter", file, number+1)
		}
	}

	if fenced {
		t.Errorf("%s leaves a code block open", file)
	}
}
