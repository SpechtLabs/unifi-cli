package resourcecmd

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	planview "github.com/spechtlabs/unifi-cli/pkg/tui/views/plan"
)

// flagDryRun is the flag that shows a change without making it.
const flagDryRun = "dry-run"

// setConfig holds the flags of `set`.
type setConfig struct {
	patch  patchConfig
	dryRun bool
}

// newSetCommand returns `set <name>`.
func newSetCommand(config *config) *cobra.Command {
	cfg := &setConfig{}
	descriptor := config.descriptor

	setExample := config.examples.Set
	if setExample == "" {
		setExample = "--set <path>=<value>"
	}

	cmd := &cobra.Command{
		Use:   fmt.Sprintf("set <%s>", config.argument),
		Short: fmt.Sprintf("Change fields of %s", resource.Indefinite(descriptor.Singular)),
		Long: fmt.Sprintf("Change fields of %s and show what changed.\n\n", resource.Indefinite(descriptor.Singular)) +
			"`--set path=value` sets any field; address nested fields with dots. Values\n" +
			"are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list\n" +
			"(a list replaces the whole field). `--unset path` removes a field.\n" +
			"`--dry-run` shows the change without making it.\n\n" +
			fmt.Sprintf("Find the field paths with `%s get <%s> --output yaml`.", config.path(), config.argument),
		Example: config.example(
			"set "+config.quotedName()+" "+setExample,
			"set "+config.quotedName()+" --set <path>=<value> --dry-run",
			"set "+config.quotedName()+" --unset <path>",
		),
		Args:              config.referenceArgs(),
		ValidArgsFunction: completion.FirstArg(completion.ResourcesDescribed(config.application, descriptor, config.descriptions)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSet(cmd, config, cfg, selectorOf(cmd, args))
		},
	}

	addIDFlag(cmd)

	cmd.Flags().BoolVar(&cfg.dryRun, flagDryRun, false, "show what would change without changing it")
	config.addPatchFlags(cmd, &cfg.patch, true)
	addForceFlag(cmd)
	support.AddYesFlag(cmd)
	config.addSecretFlags(cmd)

	return cmd
}

// runSet patches an object and stores it.
func runSet(cmd *cobra.Command, config *config, cfg *setConfig, selected selector) error {
	if !config.patched(cmd, &cfg.patch) {
		return humane.New(fmt.Sprintf("`%s set` was given nothing to change.", config.path()),
			"Pass at least one `--set path=value` or `--unset path`.",
			fmt.Sprintf("Find the field paths with `%s get <%s> --output yaml`.", config.path(), config.argument))
	}

	scope, scopeErr := support.Begin(cmd, config.application)
	if scopeErr != nil {
		return scopeErr
	}

	defer scope.Working("Looking up the " + config.descriptor.Singular).Stop()

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	current, summaries, fetchErr := config.fetchMutable(scope.Context(), session, selected)
	if fetchErr != nil {
		return fetchErr
	}

	spec := config.namedSpec(current)
	if patchErr := config.applyPatch(scope.Context(), cmd, session, &cfg.patch, spec); patchErr != nil {
		return patchErr
	}

	// --set-stdin goes first: what it supplies may be the very secret the
	// kind requires.
	if stdinErr := config.applySetStdin(scope, &cfg.patch, spec, false); stdinErr != nil {
		return stdinErr
	}

	if secretErr := config.applySecrets(scope, config.namedSpec(current), spec, false); secretErr != nil {
		return secretErr
	}

	// The object itself and the summaries of its kind say which fields
	// exist; that costs no request beyond the ones made already. Only what
	// this command sets is checked, not what the object already holds.
	changed := map[string]any{}
	for _, change := range manifest.Compare(config.namedSpec(current), spec) {
		if change.New != nil {
			_ = manifest.Set(changed, change.Path, change.New)
		}
	}

	if fieldErr := config.checkFields(scope, config.label(current.Metadata.Name), changed, append(summaries, current)); fieldErr != nil {
		return fieldErr
	}

	return config.revise(scope, session, current, spec, revision{dryRun: cfg.dryRun})
}

// newSwitchCommand returns `enable <name>` or `disable <name>`.
func newSwitchCommand(config *config, enabled bool) *cobra.Command {
	verb, past := "disable", "Disabled"
	if enabled {
		verb, past = "enable", "Enabled"
	}

	descriptor := config.descriptor

	cmd := &cobra.Command{
		Use:   fmt.Sprintf("%s <%s>", verb, config.argument),
		Short: fmt.Sprintf("%s %s", sentenceStart(verb), resource.Indefinite(descriptor.Singular)),
		Long: fmt.Sprintf("%s %s. It is a shortcut for\n`%s set <%s> --set %s=%t`.",
			sentenceStart(verb), resource.Indefinite(descriptor.Singular), config.path(), config.argument, config.enablePath, enabled),
		Example:           config.example(verb + " " + config.quotedName()),
		Args:              config.referenceArgs(),
		ValidArgsFunction: completion.FirstArg(completion.ResourcesDescribed(config.application, descriptor, config.descriptions)),
		RunE: func(cmd *cobra.Command, args []string) error {
			scope, scopeErr := support.Begin(cmd, config.application)
			if scopeErr != nil {
				return scopeErr
			}

			defer scope.Working("Looking up the " + descriptor.Singular).Stop()

			session, sessionErr := scope.Session()
			if sessionErr != nil {
				return sessionErr
			}

			current, _, fetchErr := config.fetchMutable(scope.Context(), session, selectorOf(cmd, args))
			if fetchErr != nil {
				return fetchErr
			}

			spec := config.namedSpec(current)
			if setErr := setPath(spec, config.enablePath, enabled); setErr != nil {
				return setErr
			}

			// Switching something off takes it offline for whoever uses
			// it; that is worth a question. Switching on is not.
			if wasEnabled, _ := lookupPath(current.Spec, config.enablePath); !enabled && wasEnabled == true {
				question := fmt.Sprintf("Disable the %s on site %q? What uses it goes offline.", config.label(current.Metadata.Name), session.Site.Name)
				if confirmErr := scope.Confirm(question); confirmErr != nil {
					return confirmErr
				}
			}

			return config.revise(scope, session, current, spec, revision{
				action:    verb,
				done:      fmt.Sprintf("%s the %s.", past, config.label(current.Metadata.Name)),
				unchanged: fmt.Sprintf("The %s is already %sd.", config.label(current.Metadata.Name), verb),
			})
		},
	}

	addIDFlag(cmd)
	config.addKeyFlags(cmd)
	support.AddYesFlag(cmd)

	return cmd
}

// revision tunes how a changed object is stored and reported.
type revision struct {
	// action is the verb the result reports; empty means "set".
	action string

	// dryRun reports the changes without storing them.
	dryRun bool

	// done is the headline after storing; empty uses "Updated the …".
	done string

	// unchanged is the message when nothing differs; empty uses a default.
	unchanged string
}

// sendRemovals makes the removal of a top-level field explicit for kinds of
// the internal APIs. Those merge an update into the stored object, so a
// field that is merely left out stays as it was; sending it empty is what
// removes its value. The official API replaces the object and needs none of
// this.
func (config *config) sendRemovals(before, spec map[string]any) {
	if config.descriptor.Family == resource.FamilyIntegration {
		return
	}

	for key, previous := range before {
		if _, kept := spec[key]; kept || key == config.descriptor.NameField {
			continue
		}

		spec[key] = emptied(previous)
	}
}

// emptied returns the empty value of the type a field held.
func emptied(previous any) any {
	switch previous.(type) {
	case bool:
		return false
	case int, int64, float64:
		return int64(0)
	case []any:
		return []any{}
	case map[string]any:
		return map[string]any{}
	}

	return ""
}

// namedSpec returns a deep copy of an object's spec with the name field set,
// ready to be patched and compared.
func (config *config) namedSpec(current api.Manifest) map[string]any {
	spec := manifest.Normalize(current.Spec)
	if spec == nil {
		spec = map[string]any{}
	}

	if config.descriptor.NameField != "" {
		spec[config.descriptor.NameField] = current.Metadata.Name
	}

	return spec
}

// revise stores spec as the new state of current and reports the fields that
// changed. When nothing differs it changes nothing and says so.
func (config *config) revise(scope *support.Scope, session app.Session, current api.Manifest, spec map[string]any, revision revision) humane.Error {
	name := current.Metadata.Name
	before := config.namedSpec(current)

	if typeErr := manifest.CheckTypes(spec, before, config.label(name)); typeErr != nil {
		return typeErr
	}

	config.sendRemovals(before, spec)

	// Only what is shown is redacted; spec keeps the real secrets it sends.
	changes := manifest.RedactChanges(manifest.Compare(before, spec))

	action := revision.action
	if action == "" {
		action = verbSet
	}

	if len(changes) == 0 {
		message := revision.unchanged
		if message == "" {
			message = fmt.Sprintf("Nothing to change: the %s already has these values.", config.label(name))
		}

		return scope.Acted(config.acted(support.StatusUnchanged, action, current, nil, message))
	}

	if revision.dryRun {
		// For people the line leads into the list of changes; for programs
		// it stands alone and ends like a sentence.
		message := fmt.Sprintf("Would update the %s (dry run)", config.label(name))

		return scope.Emit(config.wouldChange(action, current, changes, message+"."), func() string {
			return planview.Pending(scope.Theme, message+":", changes, scope.Width)
		})
	}

	desired := current
	desired.Spec = spec

	updated, updateErr := session.Client.UpdateResource(scope.Context(), session.Site, config.descriptor, desired)
	if updateErr != nil {
		return updateErr
	}

	headline := revision.done
	if headline == "" {
		headline = fmt.Sprintf("Updated the %s.", config.label(name))
	}

	return scope.Emit(config.acted(support.StatusOK, action, updated, changes, headline), func() string {
		return planview.Applied(scope.Theme, headline, changes, scope.Width)
	})
}
