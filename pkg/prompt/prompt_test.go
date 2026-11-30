package prompt_test

import (
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/prompt"
)

func TestSegment(t *testing.T) {
	t.Parallel()

	resolved := config.Resolved{
		Context:    config.Context{Name: "home", Site: "Default"},
		Account:    config.Account{Name: "cedi"},
		Controller: config.Controller{Name: "udm"},
	}
	withoutSite := resolved
	withoutSite.Context.Site = ""

	cases := []struct {
		name     string
		format   string
		resolved config.Resolved
		want     string
	}{
		{name: "default format is the context", format: "", resolved: resolved, want: "home"},
		{name: "all placeholders", format: "{account}@{controller}/{site} ({context})", resolved: resolved, want: "cedi@udm/Default (home)"},
		{name: "dangling separator is trimmed", format: "{context} · {site}", resolved: withoutSite, want: "home"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := prompt.Segment(tc.format, tc.resolved); got != tc.want {
				t.Errorf("Segment() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSnippet(t *testing.T) {
	t.Parallel()

	for _, target := range append(prompt.Targets(), "omp", "pwsh") {
		t.Run(target, func(t *testing.T) {
			t.Parallel()

			snippet, snippetErr := prompt.Snippet(target)
			if snippetErr != nil {
				t.Fatalf("Snippet(%q) failed: %v", target, snippetErr)
			}

			if !strings.Contains(snippet, "unifi prompt") {
				t.Errorf("Snippet(%q) does not call `unifi prompt`", target)
			}
		})
	}

	_, snippetErr := prompt.Snippet("tcsh")
	if snippetErr == nil {
		t.Fatalf("Snippet(tcsh) succeeded, want an error")
	}

	if len(snippetErr.Advice()) == 0 {
		t.Errorf("the error carries no advice")
	}
}
