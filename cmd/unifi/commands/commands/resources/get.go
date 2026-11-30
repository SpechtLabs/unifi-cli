package resources

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	resourcesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/resources"
)

// The values of the API column.
const (
	apiOfficial = "official"
	apiInternal = "internal"
)

// kindEntry is the structured form of one kind.
type kindEntry struct {
	// Kind is the manifest kind.
	Kind string `json:"kind" yaml:"kind"`

	// Plural is the lowercase plural, as `unifi export` accepts it.
	Plural string `json:"plural" yaml:"plural"`

	// Command is the command that manages the kind.
	Command string `json:"command" yaml:"command"`

	// API is "official" or "internal".
	API string `json:"api" yaml:"api"`

	// Verbs lists what the command can do.
	Verbs []string `json:"verbs" yaml:"verbs"`

	// Description explains the kind.
	Description string `json:"description" yaml:"description"`
}

// getConfig holds the flags of `unifi resources get`.
type getConfig struct {
	api string
}

// newGetCommand returns `unifi resources get`.
func newGetCommand(opts *options) *cobra.Command {
	cfg := &getConfig{}

	cmd := &cobra.Command{
		Use:     "get [kind]",
		Aliases: []string{"list", "ls"},
		Short:   "List the configuration kinds, or show one",
		Long: "List the configuration kinds with the command that manages each, the API\n" +
			"that serves it and the verbs the command offers. `--output wide` adds the\n" +
			"plural that `unifi export` accepts and the API path.",
		Example: "  unifi resources get\n" +
			"  unifi resources get --api official\n" +
			"  unifi resources get Network --output yaml\n" +
			"  unifi resources get --output wide",
		Args:              support.RangeArgs(0, "kind"),
		ValidArgsFunction: completion.FirstArg(completion.Kinds(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGet(cmd, opts, cfg, args)
		},
	}

	cmd.Flags().StringVar(&cfg.api, "api", "", "only kinds served by this API: "+apiOfficial+", "+apiInternal)
	_ = cmd.RegisterFlagCompletionFunc("api", completion.Fixed(apiOfficial, apiInternal))

	return cmd
}

// runGet lists the kinds.
func runGet(cmd *cobra.Command, opts *options, cfg *getConfig, args []string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	descriptors, selectErr := selectKinds(opts.application.Registry(), cfg.api, args)
	if selectErr != nil {
		return selectErr
	}

	kinds := make([]resourcesview.Kind, 0, len(descriptors))
	entries := make([]kindEntry, 0, len(descriptors))

	for _, descriptor := range descriptors {
		verbs := verbsOf(cmd.Root(), descriptor)

		kinds = append(kinds, resourcesview.Kind{Descriptor: descriptor, Verbs: verbs})
		entries = append(entries, kindEntry{
			Kind: string(descriptor.Kind), Plural: descriptor.Plural, Command: "unifi " + descriptor.Command,
			API: apiOf(descriptor), Verbs: verbs, Description: descriptor.Description,
		})
	}

	// One kind named by the argument is one object, like every other
	// `get <name>`; a list stays a list.
	var value any = entries
	if len(args) == 1 && len(entries) == 1 {
		value = entries[0]
	}

	return scope.Emit(value, func() string {
		return resourcesview.Kinds(scope.Theme, kinds, scope.Width, resourcesview.Options{Wide: scope.Wide()})
	})
}

// selectKinds returns the kinds that pass the --api filter and the argument.
func selectKinds(registry resource.Registry, api string, args []string) ([]resource.Descriptor, humane.Error) {
	wanted := strings.ToLower(strings.TrimSpace(api))
	if wanted != "" && wanted != apiOfficial && wanted != apiInternal {
		return nil, humane.New(fmt.Sprintf("%q is not an API.", api),
			fmt.Sprintf("Use `--api %s` or `--api %s`.", apiOfficial, apiInternal))
	}

	if len(args) == 1 {
		descriptor, known := registry.Lookup(args[0])
		if !known {
			return nil, humane.New(fmt.Sprintf("%q is not a known kind.", args[0]),
				fmt.Sprintf("Use one of: %s.", strings.Join(registry.Names(), ", ")),
				"A kind is also accepted by its manifest kind, such as WifiBroadcast.")
		}

		return []resource.Descriptor{descriptor}, nil
	}

	selected := []resource.Descriptor{}

	for _, descriptor := range registry.All() {
		if wanted == "" || apiOf(descriptor) == wanted {
			selected = append(selected, descriptor)
		}
	}

	return selected, nil
}

// apiOf names the API that serves a kind.
func apiOf(descriptor resource.Descriptor) string {
	if descriptor.Internal() {
		return apiInternal
	}

	return apiOfficial
}

// verbsOf lists the verbs of the command that manages a kind, read from the
// command tree so that it shows exactly what the user can type. When the
// kind's command is not part of the tree, it falls back to the standard
// verbs of the kind.
func verbsOf(root *cobra.Command, descriptor resource.Descriptor) []string {
	subject, remaining, findErr := root.Find(strings.Fields(descriptor.Command))
	if findErr != nil || subject == root || len(remaining) > 0 {
		return resourcecmd.StandardVerbs(descriptor)
	}

	verbs := []string{}

	for _, verb := range subject.Commands() {
		if verb.Runnable() && !verb.HasSubCommands() && !verb.Hidden {
			verbs = append(verbs, verb.Name())
		}
	}

	if len(verbs) == 0 {
		return resourcecmd.StandardVerbs(descriptor)
	}

	slices.SortStableFunc(verbs, func(left, right string) int {
		return cmp.Compare(verbRank(left), verbRank(right))
	})

	return verbs
}

// verbRank orders verbs the way help lists them: the shared vocabulary
// first, a kind's own verbs after it.
func verbRank(verb string) int {
	order := []string{"get", "describe", "create", "set", "edit", "enable", "disable", "delete"}

	if rank := slices.Index(order, verb); rank >= 0 {
		return rank
	}

	return len(order)
}
