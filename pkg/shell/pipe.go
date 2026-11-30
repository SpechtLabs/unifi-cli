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

// applyFilters runs rendered output through the filters in order.
func applyFilters(rendered string, data any, filters []filter) (string, humane.Error) {
	for _, current := range filters {
		switch current.kind {
		case filterJSON:
			encoded, encodeErr := encodeJSON(data)
			if encodeErr != nil {
				return "", encodeErr
			}

			rendered = encoded
		case filterCount:
			rendered = "Number of lines: " + strconv.Itoa(len(nonEmptyLines(rendered)))
		case filterInclude, filterExclude, filterBegin:
			rendered = filterLines(rendered, current)
		}
	}

	return rendered, nil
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

// filterLines keeps, drops or skips to the lines matching a pattern.
// Styling is ignored for matching and kept in the result.
func filterLines(rendered string, current filter) string {
	kept := []string{}
	started := false

	for line := range strings.SplitSeq(rendered, "\n") {
		matches := current.pattern.MatchString(ansi.Strip(line))

		switch current.kind {
		case filterInclude:
			if matches {
				kept = append(kept, line)
			}
		case filterExclude:
			if !matches {
				kept = append(kept, line)
			}
		case filterBegin:
			started = started || matches
			if started {
				kept = append(kept, line)
			}
		case filterCount, filterJSON:
		}
	}

	return strings.Join(kept, "\n")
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
