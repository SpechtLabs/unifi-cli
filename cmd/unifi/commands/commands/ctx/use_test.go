package ctx_test

import (
	"testing"

	supportmocks "github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support/mocks"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

func TestUse(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        []string
		wantCode    int
		wantCurrent string
		wantStdout  []string
		wantStderr  []string
	}{
		{name: "switches", args: []string{"use", "lake"}, wantCurrent: "lake", wantStdout: []string{`Switched to the context "lake" (site Lake House).`}},
		{name: "switching to the current context is fine", args: []string{"use", "home"}, wantCurrent: "home", wantStdout: []string{`Switched to the context "home"`}},
		{name: "structured output is the entry", args: []string{"use", "cloud", "--output", "yaml"}, wantCurrent: "cloud", wantStdout: []string{"name: cloud", "current: true", "type: cloud"}},
		{name: "an unknown context changes nothing", args: []string{"use", "attic"}, wantCode: 1, wantCurrent: "home", wantStderr: []string{`Context "attic" does not exist.`, "Known contexts: cloud, home, lake."}},
		{name: "no name and no terminal names the contexts", args: []string{"use"}, wantCode: 1, wantCurrent: "home", wantStderr: []string{"needs the name of a context", "unifi ctx use <context>", "cloud, home, lake"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)

			result := run(t, env, tc.args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d; stderr:\n%s", result.Code, tc.wantCode, result.Stderr)
			}

			if current := stored(t, env).CurrentContext; current != tc.wantCurrent {
				t.Errorf("current context = %q, want %q", current, tc.wantCurrent)
			}

			assertContains(t, result.Stdout, tc.wantStdout...)
			assertContains(t, result.Stderr, tc.wantStderr...)
		})
	}
}

func TestUsePicker(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	prompter := supportmocks.NewPrompter()
	prompter.Selections["Which context do you want to use?"] = "lake"

	result := runWith(t, env, prompter, "use")
	if result.Code != 0 {
		t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
	}

	if current := stored(t, env).CurrentContext; current != "lake" {
		t.Errorf("current context = %q, want lake", current)
	}

	request := prompter.Requests[0]
	if len(request.Choices) != 3 || request.Selected != 1 || request.Choices[1].Detail != "udm · Default · current" {
		t.Errorf("picker offered %+v with %d preselected", request.Choices, request.Selected)
	}
}
