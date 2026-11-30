package docs

import (
	"regexp"
	"strings"
)

// sectionMark starts the heading of a page's section. The page title lives
// in the front matter and counts as the only first-level heading.
const sectionMark = "## "

// codeIndent is the indentation that marks a line of help text as code: an
// example command, a snippet, a file excerpt.
const codeIndent = "  "

// bareURL matches a URL written out in help text.
var bareURL = regexp.MustCompile(`https?://[^\s<>()` + "`" + `]*[^\s<>()` + "`" + `.,;:!?'"]`)

// listItem matches the start of a list item in help text.
var listItem = regexp.MustCompile(`^([-*]|\d+\.) `)

// document accumulates the blocks of a Markdown page. Blocks are separated by
// exactly one blank line and the page ends with exactly one newline, which is
// what markdownlint asks for.
type document struct {
	blocks []string

	// pending is the run of help text lines prose is collecting.
	pending run
}

// String returns the finished page.
func (doc *document) String() string {
	return strings.Join(doc.blocks, "\n\n") + "\n"
}

// add appends a block, ignoring empty ones.
func (doc *document) add(block string) {
	block = strings.Trim(block, "\n")
	if strings.TrimSpace(block) == "" {
		return
	}

	doc.blocks = append(doc.blocks, block)
}

// frontMatter starts the page with its title.
func (doc *document) frontMatter(title string) {
	doc.add("---\ntitle: " + title + "\n---")
}

// section adds the heading of a section.
func (doc *document) section(title string) {
	doc.add(sectionMark + title)
}

// label adds a bold label, a pseudo-heading that stays out of the page's
// table of contents.
func (doc *document) label(text string) {
	doc.add("**" + text + "**")
}

// paragraph adds text that is already Markdown.
func (doc *document) paragraph(text string) {
	doc.add(text)
}

// code adds a fenced code block. The fence grows when the content itself
// contains one.
func (doc *document) code(language, content string) {
	content = trimLines(content)
	if content == "" {
		return
	}

	fence := "```"
	for strings.Contains(content, fence) {
		fence += "`"
	}

	doc.add(fence + language + "\n" + content + "\n" + fence)
}

// list adds a bullet list.
func (doc *document) list(items []string) {
	if len(items) == 0 {
		return
	}

	doc.add("- " + strings.Join(items, "\n- "))
}

// flagTable adds a table of flags.
func (doc *document) flagTable(rows []flagRow) {
	lines := make([]string, 0, len(rows)+2)
	lines = append(lines, "| Flag | Description |", "| --- | --- |")

	for _, row := range rows {
		lines = append(lines, "| "+cell(row.flag)+" | "+cell(row.description)+" |")
	}

	doc.add(strings.Join(lines, "\n"))
}

// blockKind tells what a run of help text lines is.
type blockKind int

const (
	blockNone blockKind = iota
	blockText
	blockList
	blockCode
)

// run is the block of help text lines being collected.
type run struct {
	kind  blockKind
	lines []string
}

// flush adds the pending run to the document and starts a new one.
func (doc *document) flush() {
	collected := doc.pending
	doc.pending = run{}

	switch collected.kind {
	case blockCode:
		doc.code("text", dedent(strings.Join(collected.lines, "\n")))
	case blockText, blockList:
		doc.add(strings.Join(collected.lines, "\n"))
	case blockNone:
	}
}

// prose adds a command's help text. Help text is written for a terminal:
// paragraphs are hard-wrapped, examples are indented, lists follow their
// lead-in without a blank line. prose turns that into Markdown blocks:
// indented runs become code blocks, list items a list, the rest paragraphs
// with markup characters outside of code spans made harmless.
func (doc *document) prose(text string) {
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\t", codeIndent), "\n") {
		line = strings.TrimRight(line, " ")

		if line == "" {
			// A blank line continues a code block, so that an example with
			// an empty line stays one block; it ends everything else.
			if doc.pending.kind == blockCode {
				doc.pending.lines = append(doc.pending.lines, "")
			} else {
				doc.flush()
			}

			continue
		}

		kind, content := classify(line)
		if kind != doc.pending.kind {
			doc.flush()
		}

		doc.pending.kind = kind
		doc.pending.lines = append(doc.pending.lines, content)
	}

	doc.flush()
}

// classify tells what kind of block a line of help text belongs to and
// returns the line as it goes into that block.
func classify(line string) (blockKind, string) {
	if strings.HasPrefix(line, codeIndent) {
		return blockCode, line
	}

	if marker := listItem.FindString(line); marker != "" {
		return blockList, "- " + inline(strings.TrimPrefix(line, marker))
	}

	return blockText, leading(inline(line))
}

// leading escapes a character at the start of a paragraph line that would
// turn the line into a heading, a quote or a list.
func leading(line string) string {
	if line == "" {
		return line
	}

	if strings.ContainsRune("#>+=", rune(line[0])) {
		return `\` + line
	}

	return line
}

// inline makes one line of help text safe as Markdown. Code spans are kept as
// they are. Outside of them, angle brackets are escaped so that placeholders
// such as <name> are not read as HTML, emphasis markers are escaped, and bare
// URLs become links.
func inline(text string) string {
	parts := strings.Split(text, "`")
	if len(parts)%2 == 0 {
		// An unpaired backtick: there are no code spans to protect.
		return escape(strings.ReplaceAll(text, "`", "'"))
	}

	for index := range parts {
		if index%2 == 0 {
			parts[index] = escape(parts[index])
		}
	}

	return strings.Join(parts, "`")
}

// escape neutralizes Markdown markup in plain text and links bare URLs.
func escape(text string) string {
	replacer := strings.NewReplacer(`\`, `\\`, "<", `\<`, ">", `\>`, "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`)

	escaped := strings.Builder{}
	rest := text

	for {
		location := bareURL.FindStringIndex(rest)
		if location == nil {
			break
		}

		escaped.WriteString(replacer.Replace(rest[:location[0]]))
		escaped.WriteString("<" + rest[location[0]:location[1]] + ">")
		rest = rest[location[1]:]
	}

	escaped.WriteString(replacer.Replace(rest))

	return escaped.String()
}

// cell makes Markdown safe inside a table cell.
func cell(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\n", " "), "|", `\|`)
}

// sentence ends a one-line description with a period.
func sentence(text string) string {
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsRune(".!?:", rune(text[len(text)-1])) {
		return text
	}

	return text + "."
}

// dedent removes the indentation shared by every line of a block.
func dedent(block string) string {
	lines := strings.Split(strings.ReplaceAll(block, "\t", codeIndent), "\n")
	shared := -1

	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}

		indent := len(line) - len(strings.TrimLeft(line, " "))
		if shared < 0 || indent < shared {
			shared = indent
		}
	}

	for index, line := range lines {
		if len(line) >= shared && shared > 0 {
			lines[index] = line[shared:]
		}
	}

	return strings.Join(lines, "\n")
}

// trimLines removes trailing spaces from every line and blank lines from both
// ends of a block.
func trimLines(block string) string {
	lines := strings.Split(block, "\n")
	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " ")
	}

	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// anchor returns the fragment a heading gets on the documentation website:
// lower case, spaces as dashes.
func anchor(heading string) string {
	return strings.ReplaceAll(strings.ToLower(heading), " ", "-")
}
