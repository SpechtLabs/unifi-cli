package completion_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

func TestResourceCompletions(t *testing.T) {
	t.Parallel()

	network, _ := resource.Builtin().Lookup("Network")
	setting, _ := resource.Builtin().Lookup("Setting")

	cases := []struct {
		name          string
		complete      func(env *clitest.Env) completion.Func
		args          []string
		toComplete    string
		want          []string
		unwanted      []string
		described     []string
		wantDirective cobra.ShellCompDirective
	}{
		{
			name:     "names of every object for the first argument",
			complete: func(env *clitest.Env) completion.Func { return completion.ResourceArgs(env.App(), network) },
			want:     []string{"Default", "Guest", "IoT"}, wantDirective: cobra.ShellCompDirectiveNoFileComp,
		},
		{
			name:     "names already given are left out",
			complete: func(env *clitest.Env) completion.Func { return completion.ResourceArgs(env.App(), network) },
			args:     []string{"iot", "Guest"}, want: []string{"Default", "Servers"}, unwanted: []string{"IoT", "Guest"},
			wantDirective: cobra.ShellCompDirectiveNoFileComp,
		},
		{
			name:      "names come with what the table shows next to them",
			complete:  func(env *clitest.Env) completion.Func { return completion.Resources(env.App(), network) },
			described: []string{"Default\tVLAN 1", "IoT\tVLAN 20"}, wantDirective: cobra.ShellCompDirectiveNoFileComp,
		},
		{
			name: "names with descriptions of their own use those",
			complete: func(env *clitest.Env) completion.Func {
				return completion.ResourcesDescribed(env.App(), network, map[string]string{"IoT": "Things that should not talk to laptops"})
			},
			described: []string{"Default\tVLAN 1", "IoT\tThings that should not talk to laptops"}, wantDirective: cobra.ShellCompDirectiveNoFileComp,
		},
		{
			name:     "with the object named, only its fields are offered",
			complete: func(env *clitest.Env) completion.Func { return completion.SpecPaths(env.App(), setting) },
			args:     []string{"ntp"}, want: []string{"ntp_server_1"}, unwanted: []string{"timezone", "auto_upgrade"},
			wantDirective: cobra.ShellCompDirectiveNoFileComp,
		},
		{
			name:     "assignments for a named object are its fields, too",
			complete: func(env *clitest.Env) completion.Func { return completion.SpecAssignments(env.App(), setting) },
			args:     []string{"NTP"}, want: []string{"ntp_server_1="}, unwanted: []string{"timezone="},
			wantDirective: cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace,
		},
		{
			name:     "an object that does not exist offers the fields of all",
			complete: func(env *clitest.Env) completion.Func { return completion.SpecPaths(env.App(), setting) },
			args:     []string{"no-such-key"}, want: []string{"ntp_server_1", "timezone"},
			wantDirective: cobra.ShellCompDirectiveNoFileComp,
		},
		{
			name:     "field paths for --unset",
			complete: func(env *clitest.Env) completion.Func { return completion.SpecPaths(env.App(), network) },
			want:     []string{"vlanId", "ipv4Configuration.hostIpAddress", "ipv4Configuration.dhcpConfiguration.mode"}, unwanted: []string{"ipv4Configuration"},
			wantDirective: cobra.ShellCompDirectiveNoFileComp,
		},
		{
			name:          "assignments for --set stop after the equals sign",
			complete:      func(env *clitest.Env) completion.Func { return completion.SpecAssignments(env.App(), network) },
			want:          []string{"vlanId=", "ipv4Configuration.hostIpAddress="},
			wantDirective: cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace,
		},
		{
			name:       "values of an assignment are not completed",
			complete:   func(env *clitest.Env) completion.Func { return completion.SpecAssignments(env.App(), network) },
			toComplete: "vlanId=2", unwanted: []string{"vlanId="}, wantDirective: cobra.ShellCompDirectiveNoFileComp,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)

			cmd := &cobra.Command{Use: "test"}
			support.AddGlobalFlags(cmd)
			cmd.SetContext(t.Context())

			described, directive := tc.complete(env)(cmd, tc.args, tc.toComplete)
			if directive != tc.wantDirective {
				t.Errorf("directive = %v, want %v", directive, tc.wantDirective)
			}

			// A candidate may carry a description after a tab; the cases
			// name the candidates themselves.
			candidates := make([]string, 0, len(described))
			for _, candidate := range described {
				name, _, _ := strings.Cut(candidate, "\t")
				candidates = append(candidates, name)
			}

			for _, want := range tc.want {
				if !slices.Contains(candidates, want) {
					t.Errorf("candidates lack %q: %s", want, strings.Join(candidates, ", "))
				}
			}

			for _, want := range tc.described {
				if !slices.Contains(described, want) {
					t.Errorf("candidates lack %q: %q", want, described)
				}
			}

			for _, unwanted := range tc.unwanted {
				if slices.Contains(candidates, unwanted) {
					t.Errorf("candidates must not hold %q: %s", unwanted, strings.Join(candidates, ", "))
				}
			}
		})
	}
}
