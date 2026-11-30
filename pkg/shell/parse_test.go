package shell_test

import (
	"reflect"
	"strings"
	"testing"

	unifimocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/shell"
)

func TestParseAccepts(t *testing.T) {
	cases := []struct {
		name  string
		setup []string
		line  string
		want  []string
		lacks []string
	}{
		{name: "full keywords", line: "show devices", want: []string{"Core Switch", "USW Lite 8 PoE"}},
		{name: "abbreviated keywords", line: "sh dev", want: []string{"Core Switch"}},
		{name: "one letter where unambiguous by priority", line: "s ver", want: []string{"10.0.160", "1.2.3"}},
		{name: "upper case keywords", line: "SHOW VERSION", want: []string{"10.0.160"}},
		{name: "leading and trailing blanks", line: "   show   version   ", want: []string{"10.0.160"}},
		{name: "sh int abbreviates show interfaces", line: "sh int", want: []string{"PORT", "NAS", "Office Desk"}},
		{name: "singular interface abbreviates interfaces", line: "show interface Core NAS", want: []string{"Core Switch port 3 (NAS)"}},
		{name: "double quoted name", line: `show interfaces "Core Switch" NAS`, want: []string{"Core Switch port 3 (NAS)"}},
		{name: "single quoted name", line: `show interfaces 'Core Switch' NAS`, want: []string{"Core Switch port 3 (NAS)"}},
		{name: "unquoted name with blanks", line: "show interfaces Core Switch NAS", want: []string{"Core Switch port 3 (NAS)"}},
		{name: "unquoted name abbreviated to one word", line: "show interfaces Core NAS", want: []string{"Core Switch port 3 (NAS)"}},
		{name: "unquoted device and unquoted port with blanks", line: "show interfaces Core Switch Office Desk", want: []string{"port 4 (Office Desk)"}},
		{name: "a port named like a device", line: "show interfaces Core AP Living Room", want: []string{"port 2 (AP Living Room)"}},
		{name: "port by number", line: "show interfaces Core 5", want: []string{"port 5 (Camera Driveway)"}},
		{name: "keyword after an unquoted name with blanks", line: "show interfaces Core Switch status", want: []string{"PORT", "Spare"}},
		{name: "device by address", line: "show devices 192.168.1.2", want: []string{"Core Switch", "Firmware"}},
		{name: "unquoted client with blanks", line: "block Pixel 9", want: []string{"Pixel 9 is blocked."}},
		{name: "optional argument present", line: "show events 2", want: []string{"SEVERITY"}},
		{name: "comment lines do nothing", line: "! a comment"},
		{name: "hash comment lines do nothing", line: "# a comment"},
		{name: "empty lines do nothing", line: "   "},
		{name: "include filter", line: "show clients | include nas", want: []string{"nas"}, lacks: []string{"NAME", "workstation"}},
		{name: "include is case-insensitive and abbreviates", line: "show clients | i PIXEL", want: []string{"Pixel 9"}, lacks: []string{"workstation"}},
		{name: "exclude filter", line: "show clients | exclude GHz", want: []string{"nas", "workstation"}, lacks: []string{"Pixel 9"}},
		{name: "begin filter", line: "show clients | begin Unknown", want: []string{"Unknown Tablet", "workstation"}, lacks: []string{"Guest Laptop", "Pixel 9"}},
		{name: "include takes a quoted regular expression", line: `show clients | include "^(nas|work)"`, want: []string{"nas", "workstation"}, lacks: []string{"Pixel"}},
		{name: "an invalid expression matches literally", line: "show clients | include (nas", lacks: []string{"nas"}},
		{name: "count filter", line: "show sites | count", want: []string{"Number of lines: 4"}},
		{name: "chained filters", line: "show clients | include 192.168.10 | count", want: []string{"Number of lines: 3"}},
		{name: "json filter", line: "show clients nas | json", want: []string{`"name": "nas"`, `"mac": "02:42:ac:10:00:0a"`}, lacks: []string{"NAME"}},
		{name: "filter words narrow clients", line: "show clients network=IoT", want: []string{"Unknown Tablet"}, lacks: []string{"workstation"}},
		{name: "do runs exec commands in config mode", setup: []string{"conf t"}, line: "do sh ver", want: []string{"10.0.160"}},
		{name: "show works in config mode", setup: []string{"conf t"}, line: "show sites", want: []string{"Lake House"}},
		{name: "do with a filter", setup: []string{"conf t"}, line: "do show clients | count", want: []string{"Number of lines: 7"}},
		{name: "sh means show in interface mode", setup: []string{"conf t", "int Core NAS"}, line: "sh", want: []string{"Core Switch port 3 (NAS)"}},
		{name: "shut abbreviates shutdown", setup: []string{"conf t", "int Core NAS"}, line: "shut", want: []string{"shut down."}},
		{name: "no sh negates shutdown", setup: []string{"conf t", "int Core NAS"}, line: "no sh", want: []string{"enabled."}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, _ := newShell(t)
			run(t, engine, tc.setup...)

			result := run(t, engine, tc.line)
			assertContains(t, result.Output, tc.want...)
			assertLacks(t, result.Output, tc.lacks...)
		})
	}
}

func TestParseRejects(t *testing.T) {
	cases := []struct {
		name       string
		setup      []string
		line       string
		kind       shell.SyntaxKind
		position   int
		word       string
		candidates []string
		suggestion string
		problem    []string
	}{
		{
			name: "unknown first word", line: "frobnicate", kind: shell.SyntaxInvalid, position: 0, word: "frobnicate",
			problem: []string{"% Invalid input detected at '^' marker."},
		},
		{
			name: "misspelled keyword gets a suggestion", line: "shwo devices", kind: shell.SyntaxInvalid, position: 0, word: "shwo",
			suggestion: "show", problem: []string{"Did you mean `show`?"},
		},
		{
			name: "unknown word later in the line", line: "show devises", kind: shell.SyntaxInvalid, position: 5, word: "devises",
			suggestion: "devices",
		},
		{
			name: "too many words", line: "show version now", kind: shell.SyntaxInvalid, position: 13, word: "now",
		},
		{
			name: "ambiguous abbreviation", line: "e", kind: shell.SyntaxAmbiguous, position: 0, word: "e",
			candidates: []string{"exit", "end"}, problem: []string{`% Ambiguous command: "e"`, "exit, end"},
		},
		{
			name: "ambiguous abbreviation later in the line", line: "show v", kind: shell.SyntaxAmbiguous, position: 5, word: "v",
			candidates: []string{"vlans", "version"},
		},
		{
			name: "incomplete command", line: "show firewall", kind: shell.SyntaxIncomplete, position: 13,
			candidates: []string{"zones", "policies"}, problem: []string{"% Incomplete command.", "zones, policies"},
		},
		{
			name: "incomplete command needing an argument", line: "reload", kind: shell.SyntaxIncomplete, position: 6,
			candidates: []string{"<device>"},
		},
		{
			name: "config commands are unknown in exec mode", line: "interface Core NAS", kind: shell.SyntaxInvalid, position: 0, word: "interface",
		},
		{
			name: "a quoted word is never a keyword", line: `"show" version`, kind: shell.SyntaxInvalid, position: 0, word: "show",
		},
		{
			name: "an unterminated quote", line: `show devices "Core Sw`, kind: shell.SyntaxInvalid, position: 13, word: "Core Sw",
		},
		{
			name: "unknown filter", line: "show clients | grep nas", kind: shell.SyntaxInvalid, position: 15, word: "grep",
		},
		{
			name: "filter without a pattern", line: "show clients | include", kind: shell.SyntaxIncomplete, position: 22,
			candidates: []string{"<pattern>"},
		},
		{
			name: "pipe without a filter", line: "show clients |", kind: shell.SyntaxIncomplete, position: 14,
			candidates: []string{"include", "exclude", "begin", "count", "json"},
		},
		{
			name: "count takes no argument", line: "show clients | count nas", kind: shell.SyntaxInvalid, position: 21, word: "nas",
		},
		{
			name: "a filter without a command", line: "| count", kind: shell.SyntaxIncomplete, position: 7,
		},
		{
			name: "unknown word in a sub-mode", setup: []string{"conf t", "int Core NAS"}, line: "speed 1000",
			kind: shell.SyntaxInvalid, position: 0, word: "speed",
		},
		{
			name: "unknown poe mode", setup: []string{"conf t", "int Core NAS"}, line: "poe sideways",
			kind: shell.SyntaxInvalid, position: 4, word: "sideways",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, backend := newShell(t)
			run(t, engine, tc.setup...)
			backend.Controller.ResetCalls()

			prompt := engine.Prompt().String()
			result := engine.Execute(t.Context(), tc.line)

			if result.Err == nil {
				t.Fatalf("line %q was accepted:\n%s", tc.line, result.Output)
			}

			if len(result.Err.Advice()) == 0 {
				t.Errorf("the error carries no advice: %v", result.Err)
			}

			syntaxError, isSyntax := shell.AsSyntaxError(result.Err)
			if !isSyntax {
				t.Fatalf("the error is not a syntax error: %v", result.Err)
			}

			if syntaxError.Kind != tc.kind || syntaxError.Position != tc.position || syntaxError.Word != tc.word {
				t.Errorf("syntax error = %s at %d (%q), want %s at %d (%q)",
					syntaxError.Kind, syntaxError.Position, syntaxError.Word, tc.kind, tc.position, tc.word)
			}

			if tc.candidates != nil && !reflect.DeepEqual(syntaxError.Candidates, tc.candidates) {
				t.Errorf("candidates = %v, want %v", syntaxError.Candidates, tc.candidates)
			}

			if syntaxError.Suggestion != tc.suggestion && tc.suggestion != "" {
				t.Errorf("suggestion = %q, want %q", syntaxError.Suggestion, tc.suggestion)
			}

			// The caret sits below the offending word, shifted by the prompt.
			caret := strings.Repeat(" ", len(prompt)+tc.position) + "^"
			if first, _, _ := strings.Cut(result.Problem, "\n"); first != caret {
				t.Errorf("caret line = %q, want %q", first, caret)
			}

			assertContains(t, result.Problem, tc.problem...)

			for _, call := range backend.Controller.Calls() {
				if call.Method == unifimocks.MethodSetPort || call.Method == unifimocks.MethodDeviceAction {
					t.Errorf("a rejected line changed the controller: %s", call.Method)
				}
			}
		})
	}
}

func TestJSONFilterNeedsData(t *testing.T) {
	engine, _ := newShell(t)

	result := engine.Execute(t.Context(), "help | json")
	if result.Err == nil {
		t.Fatalf("`help | json` succeeded:\n%s", result.Output)
	}

	assertContains(t, result.Problem, "% This command has no structured output", "show clients | json")
}
