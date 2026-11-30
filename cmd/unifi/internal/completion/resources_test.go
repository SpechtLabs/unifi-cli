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

	cases := []struct {
		name          string
		complete      func(env *clitest.Env) completion.Func
		args          []string
		toComplete    string
		want          []string
		unwanted      []string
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

			candidates, directive := tc.complete(env)(cmd, tc.args, tc.toComplete)
			if directive != tc.wantDirective {
				t.Errorf("directive = %v, want %v", directive, tc.wantDirective)
			}

			for _, want := range tc.want {
				if !slices.Contains(candidates, want) {
					t.Errorf("candidates lack %q: %s", want, strings.Join(candidates, ", "))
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
