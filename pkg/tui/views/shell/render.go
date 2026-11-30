// Package shell is the screen of `unifi shell`: it renders the output of
// the shell engine with the component library and the theme, and it holds
// the interactive front end, an inline bubbletea program with a line
// editor, history, tab completion and context-sensitive help.
//
//	render.go   the themed Renderer of the engine's output blocks
//	prompt.go   the prompt, the welcome banner and the completion menu
//	editor.go   the line editor
//	model.go    the bubbletea model
//	keys.go     what every key does
//	options.go  the functional options of the model
package shell

import (
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/shell"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/portgrid"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/tree"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/resources"
)

// helpIndent is the indentation of help listings and hints.
const helpIndent = "  "

// helpGap is the number of blanks between a word and its description.
const helpGap = 2

// Renderer renders the engine's output blocks with a theme.
type Renderer struct {
	theme theme.Theme
}

var _ shell.Renderer = Renderer{}

// NewRenderer returns a renderer styled by a theme.
func NewRenderer(shellTheme theme.Theme) Renderer {
	return Renderer{theme: shellTheme}
}

// Render implements shell.Renderer. Blocks follow each other without a gap;
// a block with a title is set apart from what precedes it.
func (renderer Renderer) Render(blocks []shell.Block, width int) string {
	parts := make([]string, 0, len(blocks))

	for _, block := range blocks {
		title, body := renderer.block(block, width)
		if title == "" && body == "" {
			continue
		}

		if title != "" {
			if len(parts) > 0 {
				parts = append(parts, "")
			}

			parts = append(parts, title)
		}

		if body != "" {
			parts = append(parts, body)
		}
	}

	// Components keep their fixed columns even when the terminal is
	// narrower; the cut keeps such output from wrapping into a mess.
	return format.Clamp(strings.Join(parts, "\n"), width, renderer.theme.Glyphs.Ellipsis)
}

// block renders one block into its title line and its body.
func (renderer Renderer) block(block shell.Block, width int) (title, body string) {
	switch typed := block.(type) {
	case shell.Text:
		return renderer.title(typed.Title, "", width), renderer.text(typed, width)
	case shell.Table:
		return renderer.title(typed.Title, "", width), renderer.table(typed, width)
	case shell.Objects:
		return "", renderer.objects(typed, width)
	case shell.Pairs:
		return renderer.title(typed.Title, "", width), renderer.pairs(typed, width)
	case shell.Notice:
		return "", renderer.notice(typed, width)
	case shell.Faceplate:
		return renderer.title(typed.Title, typed.Subtitle, width), renderer.faceplate(typed, width)
	case shell.Tree:
		return renderer.title(typed.Title, "", width), renderer.tree(typed, width)
	case shell.Diff:
		return renderer.title(typed.Title, "", width), renderer.diff(typed, width)
	case shell.HelpList:
		return renderer.title(typed.Title, "", width), renderer.help(typed, width)
	case shell.Marker:
		return "", renderer.marker(typed, width)
	}

	return "", ""
}

// tone maps the engine's tones to the theme's.
func tone(engineTone shell.Tone) theme.Tone {
	switch engineTone {
	case shell.ToneMuted:
		return theme.ToneMuted
	case shell.ToneAccent:
		return theme.TonePrimary
	case shell.ToneGood:
		return theme.ToneSuccess
	case shell.ToneWarn:
		return theme.ToneWarning
	case shell.ToneBad:
		return theme.ToneDanger
	case shell.ToneInfo:
		return theme.ToneSecondary
	case shell.TonePlain:
	}

	return theme.ToneText
}

// title renders a block's heading with an optional muted subtitle.
func (renderer Renderer) title(title, subtitle string, width int) string {
	if title == "" {
		return ""
	}

	rendered := renderer.theme.Title().Render(title)
	if subtitle != "" {
		rendered += "  " + renderer.theme.Style(theme.ToneMuted).Render(subtitle)
	}

	return format.Clamp(rendered, width, renderer.theme.Glyphs.Ellipsis)
}

// text renders preformatted text. Comment lines and document separators of
// manifests are dimmed.
func (renderer Renderer) text(text shell.Text, width int) string {
	if text.Body == "" {
		return ""
	}

	lines := strings.Split(text.Body, "\n")
	for index, line := range lines {
		lineTone := tone(text.Tone)
		if strings.HasPrefix(line, "#") || line == "---" {
			lineTone = theme.ToneMuted
		}

		lines[index] = renderer.theme.Style(lineTone).Render(line)
	}

	return format.Clamp(strings.Join(lines, "\n"), width, renderer.theme.Glyphs.Ellipsis)
}

// table renders a table with the table component and a muted footer.
func (renderer Renderer) table(block shell.Table, width int) string {
	columns := make([]table.Column, 0, len(block.Columns))

	for _, column := range block.Columns {
		align := table.Left
		if column.Right {
			align = table.Right
		}

		columns = append(columns, table.Column{Header: column.Header, Align: align, Flex: column.Flex})
	}

	rows := make([][]table.Cell, 0, len(block.Rows))

	for _, row := range block.Rows {
		cells := make([]table.Cell, 0, len(row))
		for _, cell := range row {
			cells = append(cells, table.Toned(cell.Text, tone(cell.Tone)))
		}

		rows = append(rows, cells)
	}

	rendered := table.New(renderer.theme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage(block.Empty),
	).Render(width)

	if block.Footer == "" || len(block.Rows) == 0 {
		return rendered
	}

	footer := format.Clamp(renderer.theme.Style(theme.ToneMuted).Render(block.Footer), width, renderer.theme.Glyphs.Ellipsis)

	return rendered + "\n" + footer
}

// objects renders configuration objects with the resources view, so the
// shell shows a kind exactly like `unifi <kind> get` does.
func (renderer Renderer) objects(block shell.Objects, width int) string {
	muted := renderer.theme.Style(theme.ToneMuted)

	if len(block.Manifests) == 0 {
		return muted.Render(shell.ObjectsEmpty(block))
	}

	rendered := resources.List(renderer.theme, block.Descriptor, block.Manifests, width,
		resources.Options{References: block.References})

	return rendered + "\n" + muted.Render(shell.ObjectsFooter(block))
}

// pairs renders a description list with the keyvalue component.
func (renderer Renderer) pairs(block shell.Pairs, width int) string {
	items := make([]keyvalue.Pair, 0, len(block.Items))
	for _, item := range block.Items {
		items = append(items, keyvalue.Toned(item.Label, item.Value, tone(item.Tone)))
	}

	return keyvalue.New(renderer.theme, keyvalue.WithPairs(items...), keyvalue.WithWrap(true)).Render(width)
}

// notice renders a notice with the notice component. Errors are printed
// the way a network operating system complains: a line starting with a
// percent sign, like the complaint below a caret marker.
func (renderer Renderer) notice(block shell.Notice, width int) string {
	kind := notice.KindInfo

	switch block.Kind {
	case shell.NoticeSuccess:
		kind = notice.KindSuccess
	case shell.NoticeWarning:
		kind = notice.KindWarning
	case shell.NoticeError:
		return renderer.complaint("% "+block.Message, block.Hints, width)
	case shell.NoticeInfo:
	}

	return notice.New(renderer.theme,
		notice.WithKind(kind), notice.WithMessage(block.Message), notice.WithHints(block.Hints...),
	).Render(width)
}

// complaint renders an error line with its hints below it.
func (renderer Renderer) complaint(message string, hints []string, width int) string {
	muted := renderer.theme.Style(theme.ToneMuted)
	arrow := renderer.theme.Style(theme.ToneSubtle).Render(renderer.theme.Glyphs.ArrowRight)

	lines := make([]string, 0, len(hints)+1)
	lines = append(lines, renderer.theme.Style(theme.ToneDanger).Render(message))

	for _, hint := range hints {
		lines = append(lines, helpIndent+arrow+" "+muted.Render(hint))
	}

	return format.Clamp(strings.Join(lines, "\n"), width, renderer.theme.Glyphs.Ellipsis)
}

// faceplate renders the front of a switch with the portgrid component.
func (renderer Renderer) faceplate(block shell.Faceplate, width int) string {
	ports := make([]portgrid.Port, 0, len(block.Ports))
	for _, port := range block.Ports {
		ports = append(ports, portgrid.Port{
			Idx: port.Idx, Up: port.Up, Enabled: port.Enabled, SpeedMbps: port.SpeedMbps,
			PoE: port.PoE, Uplink: port.Uplink, SFP: port.SFP,
		})
	}

	return portgrid.New(renderer.theme, portgrid.WithPorts(ports...)).Render(width)
}

// tree renders a hierarchy with the tree component.
func (renderer Renderer) tree(block shell.Tree, width int) string {
	roots := make([]tree.Node, 0, len(block.Roots))
	for _, root := range block.Roots {
		roots = append(roots, treeNode(root))
	}

	return tree.New(renderer.theme, tree.WithRoots(roots...), tree.WithEmptyMessage(block.Empty)).Render(width)
}

// treeNode converts an engine tree node into a component tree node.
func treeNode(node shell.TreeNode) tree.Node {
	converted := tree.Node{Label: node.Label, Tone: tone(node.Tone), Suffix: node.Suffix}

	for _, child := range node.Children {
		converted.Children = append(converted.Children, treeNode(child))
	}

	return converted
}

// diff renders staged changes: a colored sign, the field, the old value
// dimmed and the new value after an arrow.
func (renderer Renderer) diff(block shell.Diff, width int) string {
	if len(block.Changes) == 0 {
		return renderer.theme.Style(theme.ToneMuted).Render(block.Empty)
	}

	muted := renderer.theme.Style(theme.ToneMuted)
	lines := make([]string, 0, len(block.Changes))

	for _, change := range block.Changes {
		sign := shell.DiffSign(change)
		before, after := shell.DiffValues(change)

		signTone := theme.ToneWarning
		values := muted.Render(before) + " " + muted.Render(renderer.theme.Glyphs.ArrowRight) + " " + renderer.theme.Style(theme.ToneText).Render(after)

		switch sign {
		case "+":
			signTone = theme.ToneSuccess
			values = renderer.theme.Style(theme.ToneSuccess).Render(after)
		case "-":
			signTone = theme.ToneDanger
			values = muted.Render(before)
		}

		lines = append(lines, helpIndent+renderer.theme.Style(signTone).Render(sign)+" "+
			renderer.theme.Style(theme.ToneText).Render(change.Path)+muted.Render(": ")+values)
	}

	return format.Clamp(strings.Join(lines, "\n"), width, renderer.theme.Glyphs.Ellipsis)
}

// help renders the answer to "?" in two columns: the words in the primary
// color, known names below their argument, descriptions dimmed.
func (renderer Renderer) help(block shell.HelpList, width int) string {
	wordWidth := 0
	for _, entry := range block.Entries {
		wordWidth = max(wordWidth, format.Width(entry.Text))
	}

	lines := make([]string, 0, len(block.Entries))

	for _, entry := range block.Entries {
		wordTone := theme.TonePrimary
		if strings.HasPrefix(entry.Text, " ") {
			wordTone = theme.ToneText
		}

		line := helpIndent + renderer.theme.Style(wordTone).Render(format.PadRight(entry.Text, wordWidth))
		if entry.Description != "" {
			line += strings.Repeat(" ", helpGap) + renderer.theme.Style(theme.ToneMuted).Render(entry.Description)
		}

		lines = append(lines, line)
	}

	return format.Clamp(strings.Join(lines, "\n"), width, renderer.theme.Glyphs.Ellipsis)
}

// marker renders the caret below the offending word, the complaint and the
// hints.
func (renderer Renderer) marker(block shell.Marker, width int) string {
	caret := strings.Repeat(" ", block.Indent+block.Position) + renderer.theme.Style(theme.ToneDanger).Bold(true).Render("^")

	return caret + "\n" + renderer.complaint(block.Message, block.Hints, width)
}
