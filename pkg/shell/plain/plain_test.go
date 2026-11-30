package plain_test

import (
	"strings"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/shell"
	"github.com/spechtlabs/unifi-cli/pkg/shell/plain"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

func TestRender(t *testing.T) {
	cases := []struct {
		name  string
		block shell.Block
		want  string
	}{
		{name: "text with a title", block: shell.Text{Title: "Title", Body: "line 1\nline 2"}, want: "Title\nline 1\nline 2"},
		{name: "empty text", block: shell.Text{}, want: ""},
		{
			name: "table",
			block: shell.Table{
				Columns: []shell.Column{{Header: "Name"}, {Header: "Count", Right: true}},
				Rows:    [][]shell.Cell{{{Text: "alpha"}, {Text: "1"}}, {{Text: "b"}, {Text: "200"}}},
				Footer:  "2 rows",
			},
			want: "NAME   COUNT\nalpha      1\nb        200\n2 rows",
		},
		{name: "empty table", block: shell.Table{Columns: []shell.Column{{Header: "Name"}}, Empty: "Nothing."}, want: "Nothing."},
		{
			name:  "pairs",
			block: shell.Pairs{Title: "Port", Items: []shell.Pair{{Label: "Status", Value: "up"}, {Label: "PoE", Value: "off"}}},
			want:  "Port\n  Status  up\n  PoE     off",
		},
		{name: "success notice", block: shell.Notice{Kind: shell.NoticeSuccess, Message: "Done.", Hints: []string{"Next."}}, want: "Done.\n  - Next."},
		{name: "error notice", block: shell.Notice{Kind: shell.NoticeError, Message: "Broken."}, want: "% Broken."},
		{name: "faceplate", block: shell.Faceplate{Title: "Core", Subtitle: "USW"}, want: "Core  USW"},
		{
			name:  "tree",
			block: shell.Tree{Roots: []shell.TreeNode{{Label: "root", Suffix: "x", Children: []shell.TreeNode{{Label: "leaf"}}}}},
			want:  "root  x\n  leaf",
		},
		{name: "empty tree", block: shell.Tree{Empty: "No devices."}, want: "No devices."},
		{
			name: "diff",
			block: shell.Diff{Title: "network", Changes: []shell.Change{
				{Path: "a", Old: nil, New: int64(1)},
				{Path: "b", Old: "x", New: nil},
				{Path: "c", Old: true, New: false},
				{Path: "passphrase", Old: "<redacted>", New: "<redacted>", Secret: true},
			}},
			want: "network\n  + a: 1\n  - b: \"x\"\n  ~ c: true -> false\n  ~ passphrase: <redacted> -> <redacted> (changed)",
		},
		{name: "empty diff", block: shell.Diff{Empty: "No changes."}, want: "No changes."},
		{
			name:  "help",
			block: shell.HelpList{Entries: []shell.HelpEntry{{Text: "show", Description: "Show things"}, {Text: "  name"}}},
			want:  "  show    Show things\n    name",
		},
		{
			name:  "marker",
			block: shell.Marker{Indent: 3, Position: 2, Message: "% Invalid.", Hints: []string{"Try ?."}},
			want:  "     ^\n% Invalid.\n  - Try ?.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (plain.Renderer{}).Render([]shell.Block{tc.block}, 0); got != tc.want {
				t.Errorf("rendered\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}

func TestRenderJoinsBlocks(t *testing.T) {
	got := plain.Renderer{}.Render([]shell.Block{shell.Text{Body: "a"}, shell.Text{}, shell.Text{Body: "b"}}, 0)
	if got != "a\nb" {
		t.Errorf("rendered %q", got)
	}
}

// Columns are padded by terminal cells: wide characters take two.
func TestRenderMeasuresCells(t *testing.T) {
	table := shell.Table{
		Columns: []shell.Column{{Header: "Name"}, {Header: "IP"}},
		Rows: [][]shell.Cell{
			{{Text: "会議室"}, {Text: "10.0.0.1"}},
			{{Text: "Bürofläche 📱"}, {Text: "10.0.0.2"}},
			{{Text: "nas"}, {Text: "10.0.0.3"}},
		},
	}

	starts := map[int]bool{}

	for _, line := range strings.Split(plain.Renderer{}.Render([]shell.Block{table}, 0), "\n")[1:] {
		before, _, _ := strings.Cut(line, "10.0.0.")
		starts[format.Width(before)] = true
	}

	if len(starts) != 1 {
		t.Errorf("the second column starts at cells %v", starts)
	}

	pairs := shell.Pairs{Items: []shell.Pair{{Label: "会議", Value: "x"}, {Label: "name", Value: "y"}}}
	lines := strings.Split(plain.Renderer{}.Render([]shell.Block{pairs}, 0), "\n")

	if format.Width(lines[0]) != format.Width(lines[1]) {
		t.Errorf("pairs are misaligned:\n%s\n%s", lines[0], lines[1])
	}
}

// Enumerations are shown in words, like the themed renderer and the CLI
// show them; identifiers are replaced by the names they refer to.
func TestRenderObjectsUsesLabels(t *testing.T) {
	descriptor := resource.Descriptor{
		Kind: "Network", Plural: "networks", Singular: "network",
		Columns: []resource.Column{
			{Header: "Management", Path: "management"},
			{Header: "Security", Path: "security.type"},
			{Header: "Zone", Path: "zoneId", Reference: "FirewallZone"},
			{Header: "Hidden", Path: "internal", Wide: true},
		},
		Labels: map[string]string{"GATEWAY": "Gateway", "WPA3_PERSONAL": "WPA3 Personal"},
	}

	objects := shell.Objects{
		Descriptor: descriptor,
		Manifests: []api.Manifest{
			{Metadata: api.Metadata{Name: "IoT"}, Spec: map[string]any{
				"management": "GATEWAY", "security": map[string]any{"type": "WPA3_PERSONAL"}, "zoneId": "z-1", "internal": "x",
			}},
			{Metadata: api.Metadata{Name: "Lab"}, Spec: map[string]any{"management": "UNLISTED"}},
		},
		References: map[api.Kind]map[string]string{"FirewallZone": {"z-1": "Internal"}},
	}

	want := "NAME  MANAGEMENT  SECURITY       ZONE\n" +
		"IoT   Gateway     WPA3 Personal  Internal\n" +
		"Lab   UNLISTED    -              -"

	if got := (plain.Renderer{}).Render([]shell.Block{objects}, 0); got != want {
		t.Errorf("rendered\n%s\nwant\n%s", got, want)
	}

	empty := shell.Objects{Descriptor: descriptor}
	if got := (plain.Renderer{}).Render([]shell.Block{empty}, 0); got != "The site has no networks." {
		t.Errorf("an empty list rendered %q", got)
	}
}
