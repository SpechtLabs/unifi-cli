package golden_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// TestResourceCommandAliasesMatchTheirDescriptor guards two lists that say
// the same thing in two places: the aliases cobra accepts for a resource
// command (`unifi wan get`) and the aliases its descriptor carries, which
// `unifi export wan` and `unifi resources get wan` accept. When they drift,
// a name works in one place and is unknown in the other.
func TestResourceCommandAliasesMatchTheirDescriptor(t *testing.T) {
	t.Parallel()

	root := commands.NewRoot(commands.WithApp(clitest.New(t).App()))

	for _, descriptor := range resource.Builtin().All() {
		// The subtests share one command tree, and cobra's lookup merges
		// flags into it as it goes, so they run one after the other.
		t.Run(string(descriptor.Kind), func(t *testing.T) {
			command, remaining, findErr := root.Find(strings.Fields(descriptor.Command))
			if findErr != nil || len(remaining) > 0 || command == root {
				t.Fatalf("the descriptor names the command %q, which the command tree does not have", descriptor.Command)
			}

			// A nested command answers to every combination of its
			// parent's names and its own: `fw zone` is `firewall zones`.
			// The canonical path is the command itself, and the plural of
			// the kind is accepted on its own account, so neither counts
			// as an alias here.
			fromCommand := []string{}

			for _, spelled := range spellings(command) {
				if spelled != descriptor.Command && spelled != descriptor.Plural {
					fromCommand = append(fromCommand, spelled)
				}
			}

			fromDescriptor := []string{}

			for _, alias := range descriptor.Aliases {
				if alias != descriptor.Plural {
					fromDescriptor = append(fromDescriptor, alias)
				}
			}

			slices.Sort(fromCommand)
			slices.Sort(fromDescriptor)

			if !slices.Equal(fromCommand, fromDescriptor) {
				t.Errorf("`unifi %s` answers to %q, but the descriptor of %s lists %q",
					descriptor.Command, fromCommand, descriptor.Kind, fromDescriptor)
			}
		})
	}
}

// spellings returns every way a command can be written below the root: the
// combinations of the names and aliases of its parents and of its own.
func spellings(command *cobra.Command) []string {
	own := append([]string{command.Name()}, command.Aliases...)

	parent := command.Parent()
	if parent == nil || !parent.HasParent() {
		return own
	}

	combined := []string{}

	for _, prefix := range spellings(parent) {
		for _, name := range own {
			combined = append(combined, prefix+" "+name)
		}
	}

	return combined
}
