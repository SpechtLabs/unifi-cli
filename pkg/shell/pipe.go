package shell

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	humane "github.com/sierrasoftworks/humane-errors-go"
)

// filterKind names an output filter.
type filterKind string

// The output filters that can follow "|".
const (
	filterInclude filterKind = "include"
	filterExclude filterKind = "exclude"
	filterBegin   filterKind = "begin"
	filterCount   filterKind = "count"
	filterJSON    filterKind = "json"
)

// filter is one parsed output filter.
type filter struct {
	kind    filterKind
	pattern *regexp.Regexp
}

// pipeWord describes one filter keyword.
type pipeWord struct {
	kind    filterKind
	help    string
	pattern bool
}

// pipeWords lists the filters in the order help shows them.
func pipeWords() []pipeWord {
	return []pipeWord{
		{kind: filterInclude, help: "Keep the lines that match a pattern", pattern: true},
		{kind: filterExclude, help: "Drop the lines that match a pattern", pattern: true},
		{kind: filterBegin, help: "Start at the first line that matches a pattern", pattern: true},
		{kind: filterCount, help: "Count the lines"},
		{kind: filterJSON, help: "Print the data as JSON instead of a table"},
	}
}

// parsePipes parses the segments after the command into filters. Filter
// names can be abbreviated like every keyword.
func parsePipes(line string, segments []segment) ([]filter, humane.Error) {
	filters := make([]filter, 0, len(segments))

	for _, current := range segments {
		parsed, parseErr := parsePipe(line, current)
		if parseErr != nil {
			return nil, parseErr
		}

		filters = append(filters, parsed)
	}

	return filters, nil
}

// parsePipe parses one segment into a filter.
func parsePipe(line string, current segment) (filter, humane.Error) {
	names := make([]string, 0, len(pipeWords()))
	for _, word := range pipeWords() {
		names = append(names, string(word.kind))
	}

	if len(current.tokens) == 0 {
		return filter{}, SyntaxError{Kind: SyntaxIncomplete, Line: line, Position: len(line), Candidates: names}.humane()
	}

	head := current.tokens[0]
	matches := []pipeWord{}

	for _, word := range pipeWords() {
		if strings.HasPrefix(string(word.kind), strings.ToLower(head.text)) {
			matches = append(matches, word)
		}
	}

	if len(matches) != 1 {
		return filter{}, SyntaxError{
			Kind: SyntaxInvalid, Line: line, Position: head.start, Word: head.text, Suggestion: closest(head.text, names),
		}.humane()
	}

	if !matches[0].pattern {
		if len(current.tokens) > 1 {
			extra := current.tokens[1]
			return filter{}, SyntaxError{Kind: SyntaxInvalid, Line: line, Position: extra.start, Word: extra.text}.humane()
		}

		return filter{kind: matches[0].kind}, nil
	}

	if len(current.tokens) < 2 {
		return filter{}, SyntaxError{Kind: SyntaxIncomplete, Line: line, Position: len(line), Candidates: []string{"<pattern>"}}.humane()
	}

	return filter{kind: matches[0].kind, pattern: compilePattern(joinTokens(current.tokens[1:]))}, nil
}

// compilePattern compiles a case-insensitive pattern. Text that is not a
// valid regular expression matches literally.
func compilePattern(text string) *regexp.Regexp {
	compiled, compileErr := regexp.Compile("(?i)" + text)
	if compileErr != nil {
		return regexp.MustCompile("(?i)" + regexp.QuoteMeta(text))
	}

	return compiled
}

// piped is the output of a command on its way through the filters.
type piped struct {
	// rendered is the rendered output.
	rendered string

	// data is the structured form of the whole output.
	data any

	// records are the objects behind the rows of the output's table, and
	// rows the plain text of those rows, one per record. Both are nil for
	// output that is not a list.
	records []any
	rows    []string
}

// applyFilters runs a command's output through the filters in order. Text
// filters select lines of the rendered output and, in step, the records
// behind them, so that `| json` after them prints exactly the selected
// records.
func applyFilters(output piped, filters []filter) (string, humane.Error) {
	if len(output.rows) != len(output.records) {
		output.records, output.rows = nil, nil
	}

	narrowed := false
	counted := false

	for _, current := range filters {
		switch current.kind {
		case filterJSON:
			encoded, encodeErr := output.json(narrowed, counted)
			if encodeErr != nil {
				return "", encodeErr
			}

			return encoded, nil
		case filterCount:
			output.rendered = "Number of lines: " + strconv.Itoa(len(nonEmptyLines(output.rendered)))
			counted = true
		case filterInclude, filterExclude, filterBegin:
			output.rendered = filterLines(output.rendered, current)
			output.records, output.rows = filterRecords(output.records, output.rows, current)
			narrowed = true
		}
	}

	return output.rendered, nil
}

// json encodes what is left of the output: the selected records after
// text filters, else the whole structured output. `| json` ends the chain.
func (output piped) json(narrowed, counted bool) (string, humane.Error) {
	switch {
	case counted:
		return "", humane.New("`| json` cannot follow `| count`: a count has no structured form.",
			"Use `| json` alone, or after `| include` and `| exclude`.")
	case narrowed && output.rows == nil:
		return "", humane.New("`| json` cannot follow a text filter here: this output is not a list of records.",
			"Use `| json` as the only filter of this command.")
	case narrowed:
		records := output.records
		if records == nil {
			records = []any{}
		}

		return encodeJSON(records)
	}

	return encodeJSON(output.data)
}

// encodeJSON renders the structured form of a command's output.
func encodeJSON(data any) (string, humane.Error) {
	if data == nil {
		return "", humane.New("This command has no structured output to print as JSON.",
			"Use `| json` after a `show` command that lists objects, such as `show clients | json`.")
	}

	encoded, encodeErr := json.MarshalIndent(data, "", "  ")
	if encodeErr != nil {
		return "", humane.Wrap(encodeErr, "The output could not be encoded as JSON.",
			"Run the command without `| json`.")
	}

	return string(encoded), nil
}

// matchLines returns which of the lines a filter keeps.
func matchLines(lines []string, current filter) []bool {
	kept := make([]bool, len(lines))
	started := false

	for index, line := range lines {
		matches := current.pattern.MatchString(ansi.Strip(line))

		switch current.kind {
		case filterInclude:
			kept[index] = matches
		case filterExclude:
			kept[index] = !matches
		case filterBegin:
			started = started || matches
			kept[index] = started
		case filterCount, filterJSON:
		}
	}

	return kept
}

// filterLines keeps, drops or skips to the lines matching a pattern.
// Styling is ignored for matching and kept in the result.
func filterLines(rendered string, current filter) string {
	lines := strings.Split(rendered, "\n")
	kept := make([]string, 0, len(lines))

	for index, keep := range matchLines(lines, current) {
		if keep {
			kept = append(kept, lines[index])
		}
	}

	return strings.Join(kept, "\n")
}

// filterRecords selects the records whose rows a filter keeps.
func filterRecords(records []any, rows []string, current filter) ([]any, []string) {
	if rows == nil {
		return nil, nil
	}

	keptRecords := make([]any, 0, len(records))
	keptRows := make([]string, 0, len(rows))

	for index, keep := range matchLines(rows, current) {
		if keep {
			keptRecords = append(keptRecords, records[index])
			keptRows = append(keptRows, rows[index])
		}
	}

	return keptRecords, keptRows
}

// recordRows returns the plain text of the rows of the first table of an
// output, as the lines text filters match records by.
func recordRows(blocks []Block) []string {
	for _, block := range blocks {
		var rows [][]Cell

		switch typed := block.(type) {
		case Table:
			rows = typed.Rows
		case Objects:
			rows = ObjectTable(typed).Rows
		default:
			continue
		}

		lines := make([]string, 0, len(rows))

		for _, row := range rows {
			cells := make([]string, 0, len(row))
			for _, cell := range row {
				cells = append(cells, cell.Text)
			}

			lines = append(lines, strings.Join(cells, "  "))
		}

		return lines
	}

	return nil
}

// nonEmptyLines returns the lines of a text that are not blank.
func nonEmptyLines(text string) []string {
	lines := []string{}

	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(ansi.Strip(line)) != "" {
			lines = append(lines, line)
		}
	}

	return lines
}

// pipeHelp returns the help entries for the word after a pipe sign.
func pipeHelp(prefix string) []HelpEntry {
	entries := []HelpEntry{}

	for _, word := range pipeWords() {
		if !strings.HasPrefix(string(word.kind), strings.ToLower(prefix)) {
			continue
		}

		text := string(word.kind)
		if word.pattern {
			text += " <pattern>"
		}

		entries = append(entries, HelpEntry{Text: text, Description: word.help})
	}

	return entries
}

// describeFilters is used in the help text.
func describeFilters() string {
	parts := make([]string, 0, len(pipeWords()))
	for _, word := range pipeWords() {
		parts = append(parts, fmt.Sprintf("| %s", word.kind))
	}

	return strings.Join(parts, ", ")
}
