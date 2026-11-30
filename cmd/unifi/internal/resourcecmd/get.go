package resourcecmd

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/filter"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/output"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	resourcesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/resources"
)

// sortByName is the sort key every kind has.
const sortByNameKey = "name"

// getConfig holds the flags of `get`.
type getConfig struct {
	filter      string
	sort        string
	reverse     bool
	showSecrets bool
}

// newGetCommand returns `get [name]`.
func newGetCommand(config *config) *cobra.Command {
	cfg := &getConfig{}
	descriptor := config.descriptor

	filterExample := config.examples.Filter
	if filterExample == "" {
		filterExample = fmt.Sprintf("name == %q", config.examples.Name)
	}

	cmd := &cobra.Command{
		Use:     fmt.Sprintf("get [%s]", config.argument),
		Aliases: []string{"list", "ls"},
		Short:   fmt.Sprintf("List the %s, or show one", descriptor.HumanPlural()),
		Long: fmt.Sprintf("List the %s of the site, or show the one named by the argument.\n\n", descriptor.HumanPlural()) +
			"`--output wide` adds columns and the object IDs. `--output yaml` and\n" +
			"`--output json` print manifests that `unifi apply -f -` accepts unchanged.\n\n" +
			"`--show-secrets` keeps passphrases, keys and other secrets in `--output yaml`\n" +
			"and `--output json`; without it they read `<redacted>`, which `unifi apply`\n" +
			"understands as \"keep the current value\". Tables never show secrets.\n\n" +
			"`--filter` takes a filter expression such as `enabled && name contains \"guest\"`.\n" +
			"Fields are the object's own, as shown by `--output yaml`, plus `name` and `id`.\n" +
			"`--sort` takes a column: " + strings.Join(config.sortKeys(), ", ") + ",\n" +
			"or any field path.",
		Example: config.example(
			"get",
			"get --output wide",
			"get "+config.quotedName()+" --output yaml",
			"get --filter '"+filterExample+"'",
			"get --output yaml > "+descriptor.Plural+".yaml",
		),
		Args:              support.RangeArgs(0, config.argument),
		ValidArgsFunction: completion.FirstArg(completion.ResourcesDescribed(config.application, descriptor, config.descriptions)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGet(cmd, config, cfg, args)
		},
	}

	addIDFlag(cmd)
	config.addKeyFlags(cmd)
	addSecretsFlag(cmd, &cfg.showSecrets)

	flags := cmd.Flags()
	flags.StringVar(&cfg.filter, "filter", "", `filter expression, such as 'enabled && name contains "guest"'`)
	flags.StringVar(&cfg.sort, "sort", "", "sort by a column or field path: "+strings.Join(config.sortKeys(), ", "))
	flags.BoolVar(&cfg.reverse, "reverse", false, "reverse the sort order")

	_ = cmd.RegisterFlagCompletionFunc("filter", completion.None)
	_ = cmd.RegisterFlagCompletionFunc("sort", completion.Fixed(config.sortKeys()...))

	return cmd
}

// runGet lists the objects or shows the one named by the argument.
func runGet(cmd *cobra.Command, config *config, cfg *getConfig, args []string) error {
	scope, scopeErr := support.Begin(cmd, config.application)
	if scopeErr != nil {
		return scopeErr
	}

	defer scope.Working("Listing " + config.descriptor.HumanPlural()).Stop()

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	expression, parseErr := filter.Parse(cfg.filter)
	if parseErr != nil {
		return parseErr
	}

	one := selectorOf(cmd, args)
	if one.reference != "" || one.id != "" {
		// One object is picked by name or ID; the list flags do not apply.
		expression, cfg = filter.Filter{}, &getConfig{showSecrets: cfg.showSecrets}
	}

	manifests, listErr := config.tableObjects(scope, session, expression, cfg.sort)
	if listErr != nil {
		return listErr
	}

	if one.reference != "" || one.id != "" {
		return config.emitOne(scope, session, manifests, one, cfg.showSecrets)
	}

	selected, selectErr := config.selectManifests(manifests, cfg)
	if selectErr != nil {
		return selectErr
	}

	if scope.Structured() {
		if !cfg.showSecrets {
			selected = manifest.RedactManifests(selected)
		}

		return writeManifests(scope, selected)
	}

	return scope.Print(scope.Table(resourcesview.ListTable(scope.Theme, config.descriptor, manifest.RedactManifests(selected), config.viewOptions(scope, session))))
}

// emitOne shows the one object a selector means.
func (config *config) emitOne(scope *support.Scope, session app.Session, manifests []api.Manifest, one selector, showSecrets bool) humane.Error {
	found, pickErr := config.pick(scope.Context(), session, manifests, one)
	if pickErr != nil {
		return pickErr
	}

	return scope.Emit(emitted(found, showSecrets), func() string {
		// A kind without columns, such as a setting, has nothing to show
		// in a one-row table: its fields are the answer.
		if len(config.descriptor.Columns) == 0 {
			return resourcesview.Describe(scope.Theme, config.descriptor, shown(found), scope.Width, resourcesview.Options{NameHeader: config.nameHeader})
		}

		return scope.Table(resourcesview.ListTable(scope.Theme, config.descriptor, []api.Manifest{shown(found)}, config.viewOptions(scope, session)))
	})
}

// tableObjects returns the objects `get` works on. The default table is
// served from the list endpoint's summaries when they hold everything it
// shows, filters and sorts by: one request instead of one per object.
// Everything else — wide and structured output, or a table that needs a
// field only the full objects have — gets the full objects.
func (config *config) tableObjects(scope *support.Scope, session app.Session, expression filter.Filter, sortKey string) ([]api.Manifest, humane.Error) {
	if scope.Structured() || scope.Wide() {
		return config.list(scope.Context(), session)
	}

	summaries, listErr := config.summaries(scope.Context(), session)
	if listErr != nil {
		return nil, listErr
	}

	if config.descriptor.Family != resource.FamilyIntegration || config.sufficient(summaries, expression, sortKey) {
		return summaries, nil
	}

	return config.list(scope.Context(), session)
}

// sufficient reports whether summaries hold every field the default table
// needs. A field counts as held when at least one summary has it: objects
// only carry the fields that are set on them.
func (config *config) sufficient(summaries []api.Manifest, expression filter.Filter, sortKey string) bool {
	if !manifest.SummariesSuffice(config.descriptor, summaries, config.sortPath(sortKey)) {
		return false
	}

	if len(summaries) == 0 {
		return true
	}

	records := make([]map[string]any, 0, len(summaries))
	for _, document := range summaries {
		records = append(records, record(document))
	}

	return filter.Validate(expression, knownFields(records)) == nil
}

// addSecretsFlag declares --show-secrets on a verb that prints manifests.
func addSecretsFlag(cmd *cobra.Command, target *bool) {
	cmd.Flags().BoolVar(target, "show-secrets", false, "print secrets in yaml and json output instead of <redacted>; they end up in your terminal, its scrollback and any file you redirect to")
}

// emitted returns a manifest for structured output: redacted unless the
// user asked for its secrets.
func emitted(document api.Manifest, showSecrets bool) api.Manifest {
	if showSecrets {
		return document
	}

	return shown(document)
}

// viewOptions returns the rendering options of the kind for a scope.
func (config *config) viewOptions(scope *support.Scope, session app.Session) resourcesview.Options {
	return resourcesview.Options{
		Wide:         scope.Wide(),
		NameHeader:   config.nameHeader,
		References:   config.references(scope.Context(), session, scope.Wide()),
		Descriptions: config.descriptions,
	}
}

// writeManifests writes several manifests as a JSON array or a YAML stream.
func writeManifests(scope *support.Scope, manifests []api.Manifest) humane.Error {
	documents := make([]any, 0, len(manifests))
	for _, document := range manifests {
		documents = append(documents, document)
	}

	// An empty list is still a list: YAML says so with `[]`, the way JSON
	// does, instead of printing nothing at all.
	if len(documents) == 0 && scope.Format == output.YAML {
		return output.WriteYAML(scope.Cmd.OutOrStdout(), []any{})
	}

	return output.WriteDocuments(scope.Cmd.OutOrStdout(), scope.Format, documents)
}

// selectManifests applies the filter and the sort order.
func (config *config) selectManifests(manifests []api.Manifest, cfg *getConfig) ([]api.Manifest, humane.Error) {
	expression, parseErr := filter.Parse(cfg.filter)
	if parseErr != nil {
		return nil, parseErr
	}

	records := make([]map[string]any, 0, len(manifests))
	for _, document := range manifests {
		records = append(records, record(document))
	}

	// A typo in a field name would silently match nothing. The fields the
	// listed objects have are the ones a filter can refer to; an empty list
	// has none to check against.
	if validateErr := filter.Validate(expression, knownFields(records)); validateErr != nil {
		return nil, validateErr
	}

	selected := make([]api.Manifest, 0, len(manifests))

	for index, document := range manifests {
		matched, matchErr := expression.Match(records[index])
		if matchErr != nil {
			return nil, matchErr
		}

		if matched {
			selected = append(selected, document)
		}
	}

	if sortErr := config.sortManifests(selected, cfg.sort); sortErr != nil {
		return nil, sortErr
	}

	if cfg.reverse {
		slices.Reverse(selected)
	}

	return selected, nil
}

// record returns the fields a filter matches against: the object's spec, the
// status the controller manages, and its name and identifier.
func record(document api.Manifest) map[string]any {
	fields := manifest.Normalize(document.Spec)
	if fields == nil {
		fields = map[string]any{}
	}

	for key, value := range manifest.Normalize(document.Status) {
		if _, taken := fields[key]; !taken {
			fields[key] = value
		}
	}

	if _, taken := fields["name"]; !taken {
		fields["name"] = document.Metadata.Name
	}

	if _, taken := fields["id"]; !taken {
		fields["id"] = document.Metadata.ID
	}

	return fields
}

// knownFields lists the dotted paths of every field the records have, in
// sorted order: the union over all records, because an object only carries
// the fields that are set on it. Lists are looked through, the way a filter
// looks fields up, so the networks of a rule are found as "networks.name".
func knownFields(records []map[string]any) []string {
	paths := map[string]bool{}
	for _, fields := range records {
		collectPaths(paths, "", fields)
	}

	return slices.Sorted(maps.Keys(paths))
}

// collectPaths adds the paths of the values below prefix: one per field that
// holds a scalar, an empty object or an empty list.
func collectPaths(paths map[string]bool, prefix string, value any) {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			collectPaths(paths, joinPath(prefix, key), child)
		}

		if len(typed) > 0 {
			return
		}
	case []any:
		for _, element := range typed {
			collectPaths(paths, prefix, element)
		}

		if len(typed) > 0 {
			return
		}
	}

	if prefix != "" {
		paths[prefix] = true
	}
}

// joinPath appends a key to a dotted path.
func joinPath(prefix, key string) string {
	if prefix == "" {
		return key
	}

	return prefix + "." + key
}

// sortKeys lists the names --sort accepts besides field paths.
func (config *config) sortKeys() []string {
	keys := make([]string, 0, 1+len(config.descriptor.Columns))
	keys = append(keys, sortByNameKey)

	for _, column := range config.descriptor.Columns {
		keys = append(keys, argumentName(column.Header))
	}

	return keys
}

// sortManifests orders objects by a column or a field path. Objects are
// listed by name already, and the sort is stable, so equal values keep that
// order.
func (config *config) sortManifests(manifests []api.Manifest, key string) humane.Error {
	path := config.sortPath(key)
	if path == "" {
		return nil
	}

	known := slices.ContainsFunc(manifests, func(document api.Manifest) bool {
		_, present := lookupField(document, path)
		return present
	})
	if !known && len(manifests) > 0 {
		return humane.New(fmt.Sprintf("The %s cannot be sorted by %q; no object has that field.", config.descriptor.HumanPlural(), key),
			fmt.Sprintf("Sort by one of: %s.", strings.Join(config.sortKeys(), ", ")),
			fmt.Sprintf("Sort by any field path shown by `%s get --output yaml`.", config.path()))
	}

	slices.SortStableFunc(manifests, func(left, right api.Manifest) int {
		leftValue, _ := lookupField(left, path)
		rightValue, _ := lookupField(right, path)

		return compareValues(leftValue, rightValue)
	})

	return nil
}

// lookupField returns the value at a path of an object's spec or, failing
// that, of its status.
func lookupField(document api.Manifest, path string) (any, bool) {
	if value, present := lookupPath(document.Spec, path); present {
		return value, true
	}

	return lookupPath(document.Status, path)
}

// sortPath returns the field path a sort key means: a column's path, or the
// key itself as a path. Sorting by name, the order objects are listed in,
// has none.
func (config *config) sortPath(key string) string {
	wanted := argumentName(key)
	if wanted == "" || wanted == sortByNameKey {
		return ""
	}

	for _, column := range config.descriptor.Columns {
		if argumentName(column.Header) == wanted {
			return column.Path
		}
	}

	return strings.TrimSpace(key)
}

// compareValues orders two spec values: numbers numerically, everything else
// as case-insensitive text.
func compareValues(left, right any) int {
	leftNumber, leftIsNumber := numberOf(left)
	rightNumber, rightIsNumber := numberOf(right)

	if leftIsNumber && rightIsNumber {
		switch {
		case leftNumber < rightNumber:
			return -1
		case leftNumber > rightNumber:
			return 1
		}

		return 0
	}

	return strings.Compare(strings.ToLower(resourcesview.Compact(left)), strings.ToLower(resourcesview.Compact(right)))
}

// numberOf returns a spec value as a number.
func numberOf(value any) (float64, bool) {
	switch typed := value.(type) {
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case float64:
		return typed, true
	}

	return 0, false
}
