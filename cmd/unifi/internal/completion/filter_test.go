package completion_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
)

func TestFilter(t *testing.T) {
	t.Parallel()

	complete := completion.Filter([]string{"ip", "ipv6", "name", "signalDbm", "type"})

	cases := []struct {
		name  string
		typed string
		want  []string
	}{
		{name: "nothing typed offers the fields", typed: "", want: []string{"ip", "ipv6", "name", "signalDbm", "type"}},
		{name: "a prefix narrows them", typed: "s", want: []string{"signalDbm"}},
		{name: "case does not matter", typed: "SIG", want: []string{"signalDbm"}},
		{name: "a field that begins another one stays a field", typed: "ip", want: []string{"ip", "ipv6"}},
		{name: "a whole field offers the operators", typed: "name", want: []string{"name == ", "name != ", "name contains ", "name startswith ", "name endswith ", "name like ", "name in ", "name < ", "name <= ", "name > ", "name >= "}},
		{name: "a field and a space offer the operators", typed: "name ", want: []string{"name == ", "name != ", "name contains ", "name startswith ", "name endswith ", "name like ", "name in ", "name < ", "name <= ", "name > ", "name >= "}},
		{name: "an operator word narrows", typed: "name st", want: []string{"name startswith "}},
		{name: "a value is not completed", typed: "name == ", want: []string{}},
		{name: "a quoted value is not completed", typed: `name == "liv`, want: []string{}},
		{name: "a number is not completed", typed: "signalDbm < 60", want: []string{}},
		{name: "after a value come the connectives", typed: `type == "WIRED" `, want: []string{`type == "WIRED" && `, `type == "WIRED" || `}},
		{name: "the next condition keeps the ones before it", typed: `type == "WIRED" && na`, want: []string{`type == "WIRED" && name`}},
		{name: "a condition after a connective offers the fields", typed: "ip == x || ", want: []string{"ip == x || ip", "ip == x || ipv6", "ip == x || name", "ip == x || signalDbm", "ip == x || type"}},
		{name: "a negated field", typed: "!na", want: []string{"!name"}},
		{name: "an unknown field offers nothing", typed: "zzz", want: []string{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			candidates, directive := complete(&cobra.Command{}, nil, tc.typed)

			got := make([]string, 0, len(candidates))
			for _, candidate := range candidates {
				value, _, _ := strings.Cut(candidate, "\t")
				got = append(got, value)
			}

			if !slices.Equal(got, tc.want) {
				t.Errorf("candidates = %q, want %q", got, tc.want)
			}

			if directive&cobra.ShellCompDirectiveNoSpace == 0 || directive&cobra.ShellCompDirectiveNoFileComp == 0 {
				t.Errorf("directive = %d, want no space and no files", directive)
			}
		})
	}

	// Operators say what they mean.
	described, _ := complete(&cobra.Command{}, nil, "name")
	if !slices.Contains(described, "name contains \tcontains") {
		t.Errorf("operators are not described: %q", described)
	}
}

func TestPortSummary(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		port api.Port
		want string
	}{
		{name: "a link that is up", port: api.Port{Idx: 26, Enabled: true, Up: true, SpeedMbps: 10000}, want: "port 26 · up · 10 GbE"},
		{name: "no link", port: api.Port{Idx: 3, Enabled: true}, want: "port 3 · down"},
		{name: "a disabled port", port: api.Port{Idx: 4}, want: "port 4 · disabled"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := completion.PortSummary(tc.port); got != tc.want {
				t.Errorf("PortSummary = %q, want %q", got, tc.want)
			}
		})
	}
}
