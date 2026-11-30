package sites_test

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/sites"
	supportmocks "github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support/mocks"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func TestUse(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		context    string
		wantCode   int
		wantSite   string
		wantStdout []string
		wantStderr []string
	}{
		{name: "by name, ignoring case", args: []string{"use", "lake house"}, context: "home", wantSite: "Lake House", wantStdout: []string{`The context "home" now uses the site "Lake House" by default.`}},
		{name: "by internal reference, for another context", args: []string{"use", "default", "--context", "lake"}, context: "lake", wantSite: "Default"},
		{name: "structured output is the site", args: []string{"use", "Lake House", "-o", "yaml"}, context: "home", wantSite: "Lake House", wantStdout: []string{"name: Lake House", "current: true"}},
		{name: "an unknown site changes nothing", args: []string{"use", "attic"}, context: "home", wantCode: 1, wantSite: "Default", wantStderr: []string{`The site "attic" does not exist on this controller.`, "Available sites: Default, Lake House."}},
		{name: "the site must be named", args: []string{"use"}, context: "home", wantCode: 1, wantSite: "Default", wantStderr: []string{"needs the name of a site", "unifi sites use <site>", "Available sites: Default, Lake House."}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)

			result := run(t, env, tc.args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d; stderr:\n%s", result.Code, tc.wantCode, result.Stderr)
			}

			file, loadErr := env.Config.Load(t.Context())
			if loadErr != nil {
				t.Fatalf("load config: %v", loadErr)
			}

			if context, _ := file.Context(tc.context); context.Site != tc.wantSite {
				t.Errorf("site of %q = %q, want %q", tc.context, context.Site, tc.wantSite)
			}

			if file.CurrentContext != clitest.ContextHome || len(file.Contexts) != 3 {
				t.Errorf("the command changed more than the site: %+v", file)
			}

			for _, want := range tc.wantStdout {
				if !strings.Contains(flat(result.Stdout), want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}

			for _, want := range tc.wantStderr {
				if !strings.Contains(flat(result.Stderr), want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}
		})
	}
}

func TestUsePicker(t *testing.T) {
	t.Parallel()

	const question = "Which site should commands use by default?"

	env := clitest.New(t)
	prompter := supportmocks.NewPrompter()
	prompter.Selections[question] = "Lake House"

	result := env.RunCommands(t, func(application *app.App) []*cobra.Command {
		return []*cobra.Command{sites.NewCommand(sites.WithApp(application), sites.WithPrompter(prompter))}
	}, "sites", "use")
	if result.Code != 0 {
		t.Fatalf("exit code %d: %s", result.Code, result.Stderr)
	}

	file, _ := env.Config.Load(t.Context())
	if context, _ := file.Context(clitest.ContextHome); context.Site != "Lake House" {
		t.Errorf("site = %q, want the picked one", context.Site)
	}

	// The picker lists the controller's sites and starts on the current one.
	request := prompter.Requests[0]
	if len(request.Choices) != 2 || request.Choices[request.Selected].Label != "Default" {
		t.Errorf("picker: %+v, preselected %d", request.Choices, request.Selected)
	}
}
