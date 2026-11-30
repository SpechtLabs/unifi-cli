package shell_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/shell"
)

// helpWords returns the words of a help answer, and its marker if the line
// could not be parsed.
func helpWords(t *testing.T, blocks []shell.Block) ([]string, *shell.Marker) {
	t.Helper()

	if len(blocks) != 1 {
		t.Fatalf("help returned %d blocks, want 1", len(blocks))
	}

	switch typed := blocks[0].(type) {
	case shell.HelpList:
		words := make([]string, 0, len(typed.Entries))
		for _, entry := range typed.Entries {
			words = append(words, entry.Text)
		}

		return words, nil
	case shell.Marker:
		return nil, &typed
	}

	t.Fatalf("help returned a %T", blocks[0])

	return nil, nil
}

func TestHelp(t *testing.T) {
	cases := []struct {
		name     string
		setup    []string
		text     string
		want     []string
		contains []string
		marker   int
	}{
		{name: "empty line lists the commands of the mode", text: "", want: []string{"show", "configure", "site", "reload", "locate", "upgrade", "block", "unblock", "kick", "exit", "end", "quit", "logout", "help", "clear"}, marker: -1},
		{name: "a partial word lists the keywords it begins", text: "s", want: []string{"show", "site"}, marker: -1},
		{name: "a partial word that is complete", text: "show", want: []string{"show"}, marker: -1},
		{name: "after a keyword", text: "show firewall ", want: []string{"zones", "policies"}, marker: -1},
		{name: "after an abbreviated keyword", text: "sh fire ", want: []string{"zones", "policies"}, marker: -1},
		{name: "a complete command offers filters and <cr>", text: "show version ", want: []string{"|", "<cr>"}, marker: -1},
		{name: "an optional argument", text: "show events ", want: []string{"<count>", "|", "<cr>"}, marker: -1},
		{name: "an argument lists known names below it", text: "reload ", want: []string{"<device>", `  "AP Living Room"`, `  "Core Switch"`, `  "Dream Machine Pro Max"`}, marker: -1},
		{name: "names narrowed by a prefix", text: "reload c", want: []string{"<device>", `  "Core Switch"`}, marker: -1},
		{name: "ports of the device", text: "show interfaces Core Switch n", want: []string{"<port>", "  NAS"}, marker: -1},
		{name: "a rest argument", text: "show clients ", contains: []string{"<filter...>", "<cr>"}, marker: -1},
		{name: "after a pipe", text: "show clients | ", want: []string{"include <pattern>", "exclude <pattern>", "begin <pattern>", "count", "json"}, marker: -1},
		{name: "after a partial filter", text: "show clients | c", want: []string{"count"}, marker: -1},
		{name: "after a filter keyword", text: "show clients | include ", want: []string{"<pattern>"}, marker: -1},
		{name: "an invalid word gets a marker", text: "show bogus ", marker: 5},
		{name: "an invalid partial word gets a marker", text: "show xyz", marker: 5},
		{name: "an ambiguous word gets a marker", text: "e x", marker: 0},
		{name: "config mode", setup: []string{"conf t"}, text: "", contains: []string{"interface", "device", "client", "network", "wifi", "resource", "no", "show", "do", "exit", "end"}, marker: -1},
		{name: "config mode interface", setup: []string{"conf t"}, text: "interface ", contains: []string{"range", "<device>", `  "Core Switch"`}, marker: -1},
		{name: "interface mode", setup: []string{"conf t", "int Core NAS"}, text: "", contains: []string{"description", "poe", "shutdown", "profile", "switchport", "no", "show", "do"}, marker: -1},
		{name: "interface mode poe", setup: []string{"conf t", "int Core NAS"}, text: "poe ", want: []string{"auto", "off", "passthrough", "24v", "cycle"}, marker: -1},
		{name: "interface mode no", setup: []string{"conf t", "int Core NAS"}, text: "no ", want: []string{"description", "name", "poe", "shutdown"}, marker: -1},
		{name: "show in a sub-mode can end or continue", setup: []string{"conf t", "int Core NAS"}, text: "show ", contains: []string{"clients", "devices", "<cr>"}, marker: -1},
		{name: "resource mode", setup: []string{"conf t", "network IoT"}, text: "", contains: []string{"vlan", "set", "unset", "enable", "disable", "diff", "commit", "abort"}, marker: -1},
		{name: "resource mode paths", setup: []string{"conf t", "network IoT"}, text: "unset ipv4", want: []string{"<path>", "  ipv4Configuration.subnet"}, marker: -1},
		{name: "do lists exec commands", setup: []string{"conf t"}, text: "do ", contains: []string{"show", "reload", "site"}, marker: -1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, backend := newShell(t)

			if refreshErr := engine.Refresh(t.Context()); refreshErr != nil {
				t.Fatalf("refresh: %v", refreshErr)
			}

			run(t, engine, tc.setup...)
			backend.Controller.ResetCalls()

			words, marker := helpWords(t, engine.Help(tc.text))

			if tc.marker >= 0 {
				if marker == nil {
					t.Fatalf("Help(%q) listed %q, want a marker", tc.text, words)
				}

				if marker.Position != tc.marker || marker.Indent != len(engine.Prompt().String()) {
					t.Errorf("marker at %d (indent %d), want %d (indent %d)", marker.Position, marker.Indent, tc.marker, len(engine.Prompt().String()))
				}

				return
			}

			if marker != nil {
				t.Fatalf("Help(%q) returned a marker: %+v", tc.text, marker)
			}

			if tc.want != nil && !reflect.DeepEqual(words, tc.want) {
				t.Errorf("Help(%q)\n got %q\nwant %q", tc.text, words, tc.want)
			}

			joined := "\n" + strings.Join(words, "\n") + "\n"
			for _, want := range tc.contains {
				if !strings.Contains(joined, "\n"+want+"\n") {
					t.Errorf("Help(%q) lacks %q: %q", tc.text, want, words)
				}
			}

			if made := backend.Controller.Calls(); len(made) != 0 {
				t.Errorf("help ran something: %+v", made)
			}
		})
	}
}

func TestHelpCapsTheNames(t *testing.T) {
	engine, _ := newShell(t)
	run(t, engine, "conf t", "int Core NAS")

	if refreshErr := engine.Refresh(t.Context()); refreshErr != nil {
		t.Fatalf("refresh: %v", refreshErr)
	}

	run(t, engine, "end")

	// The switch has eight ports plus the "status" keyword and the
	// placeholder: the listing never grows past the cap.
	words, _ := helpWords(t, engine.Help(`show interfaces "Core Switch" `))
	if len(words) > 16 {
		t.Errorf("the listing has %d entries: %q", len(words), words)
	}
}

func TestReference(t *testing.T) {
	sections := shell.Reference()

	modes := make([]string, 0, len(sections))
	syntax := map[string]string{}

	for _, section := range sections {
		modes = append(modes, section.Mode)

		if section.Prompt == "" || section.Enter == "" || len(section.Commands) == 0 {
			t.Errorf("section %q is incomplete: %+v", section.Mode, section)
		}

		for _, command := range section.Commands {
			if command.Description == "" {
				t.Errorf("%s: %q has no description", section.Mode, command.Syntax)
			}

			syntax[section.Mode+": "+command.Syntax] = command.Description
		}
	}

	wantModes := []string{"Exec mode", "Configuration mode", "Interface mode", "Device mode", "Client mode", "Resource mode", "Output filters"}
	if !reflect.DeepEqual(modes, wantModes) {
		t.Errorf("modes = %q, want %q", modes, wantModes)
	}

	for _, want := range []string{
		"Exec mode: show clients",
		"Exec mode: show clients <filter...>",
		"Exec mode: show interfaces <device> <port>",
		"Exec mode: show interfaces <device> status",
		"Exec mode: show running-config <kind>",
		"Exec mode: configure terminal",
		"Exec mode: locate <device> off",
		"Exec mode: site <site>",
		"Configuration mode: interface range <device> <ports>",
		"Configuration mode: interface <device> <port>",
		"Configuration mode: no network <name>",
		"Configuration mode: resource <kind> <name>",
		"Configuration mode: do ...",
		"Configuration mode: show ...",
		"Interface mode: description <text...>",
		"Interface mode: poe cycle",
		"Interface mode: no shutdown",
		"Interface mode: switchport access vlan <network>",
		"Interface mode: show",
		"Device mode: reload",
		"Client mode: block",
		"Resource mode: vlan <id>",
		"Resource mode: set <path> <value...>",
		"Resource mode: commit",
		"Resource mode: abort",
		"Output filters: | include <pattern>",
		"Output filters: | json",
	} {
		if _, listed := syntax[want]; !listed {
			t.Errorf("the reference lacks %q", want)
		}
	}

	// A link into the exec grammar is one line, not a copy of it.
	if _, repeated := syntax["Configuration mode: do show clients"]; repeated {
		t.Errorf("the reference repeats the exec commands below `do`")
	}
}
