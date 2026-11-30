// Package resourcecmd turns a resource.Descriptor into the standard verbs of
// a subject, so that the package of each configuration kind stays tiny: it
// names the kind, adds a few typed flags and lets Verbs build the commands.
//
//	options.go   the options a kind tunes its verbs with
//	verbs.go     Verbs: the builder
//	store.go     finding objects and resolving references
//	patch.go     --set/--unset parsing and patching of spec trees
//	flags.go     typed convenience flags that map to spec paths
//	get.go       `get [name]`
//	describe.go  `describe <name>`
//	create.go    `create <name>`
//	set.go       `set <name>`, `enable <name>` and `disable <name>`
//	edit.go      `edit <name>`
//	editor.go    running the user's editor
//	delete.go    `delete <name>...`
//	shortcut.go  curated get/set pairs over selected fields
package resourcecmd

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/resource"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// FlagType is the type of a typed flag's value.
type FlagType string

// The types of typed flags.
const (
	// String is a text value.
	String FlagType = "string"

	// Int is a whole number.
	Int FlagType = "int"

	// Bool is true or false.
	Bool FlagType = "bool"

	// StringList is a comma-separated list of text values.
	StringList FlagType = "list"
)

// Flag is a typed convenience flag of `create` and `set` that maps to a path
// inside the spec, so that common fields need no `--set path=value`.
type Flag struct {
	// Name is the flag's name without the leading dashes.
	Name string

	// Path is the dotted spec path the flag sets.
	Path string

	// PathFunc chooses the path from the spec as patched so far, for fields
	// whose location depends on another field such as the object's type. It
	// takes precedence over Path.
	PathFunc func(spec map[string]any) string

	// Set writes the flag's value into the spec itself, for flags that
	// fill several fields from one value, such as an address in CIDR
	// notation. It takes precedence over Path and PathFunc and makes the
	// flag a String.
	Set func(spec map[string]any, value string) humane.Error

	// Type is the type of the value. The zero value is String.
	Type FlagType

	// Usage is the flag's help text.
	Usage string

	// Values lists the values an enumerated flag accepts, for completion
	// and help.
	Values []string

	// Enum lists the only values the flag accepts. Unlike Values, which
	// merely suggests, a value outside Enum is refused. Case is ignored and
	// the listed spelling is what gets stored.
	Enum []string

	// Range bounds the value of an Int flag.
	Range *Range

	// Reference names the kind the flag's value refers to. The user passes
	// object names, which are resolved to the identifiers the spec holds.
	Reference api.Kind

	// Implies lists further spec paths that are set whenever the flag is
	// given, such as the switch that activates the field.
	Implies map[string]any

	// Completion completes the flag's value. Values and Reference provide
	// one already; set it only for something else.
	Completion completion.Func
}

// Range is an inclusive range of whole numbers.
type Range struct {
	// Min is the smallest value allowed.
	Min int

	// Max is the largest value allowed.
	Max int
}

// openEnded is the maximum from which a range reads as "or more": such a
// bound only says that there is no real limit.
const openEnded = 1_000_000

// hint words the range for a flag's help, as in " (1 to 4094)".
func (bounds *Range) hint() string {
	if bounds.Max >= openEnded {
		return fmt.Sprintf(" (%d or more)", bounds.Min)
	}

	return fmt.Sprintf(" (%d to %d)", bounds.Min, bounds.Max)
}

// Between returns the inclusive range from minimum to maximum.
func Between(minimum, maximum int) *Range {
	return &Range{Min: minimum, Max: maximum}
}

// Examples holds the sample values a kind's help texts are written with.
type Examples struct {
	// Name is the name of a typical object, for example "IoT".
	Name string

	// Create is the flags of a typical `create`, for example
	// "--vlan 20 --subnet 192.168.20.0/24".
	Create string

	// Set is the flags of a typical `set`, for example "--vlan 21".
	Set string

	// Filter is a typical `get --filter` expression.
	Filter string
}

// config is the resolved configuration of a kind's verbs.
type config struct {
	application  *app.App
	descriptor   resource.Descriptor
	flags        []Flag
	enablePath   string
	nameHeader   string
	argument     string
	examples     Examples
	descriptions map[string]string
	defaults     map[string]any
	secrets      []SecretInput
	editor       Editor
}

// Option tunes the verbs of a kind.
type Option func(*config)

// WithFlag adds a typed flag to `create` and `set`.
func WithFlag(flag Flag) Option {
	return func(config *config) { config.flags = append(config.flags, flag) }
}

// WithEnable adds the verbs `enable <name>` and `disable <name>`, which
// switch the boolean at path.
func WithEnable(path string) Option {
	return func(config *config) { config.enablePath = path }
}

// WithNameHeader titles the name column and names the positional argument,
// for kinds whose objects are identified by something other than a name,
// such as "Domain" or "MAC".
func WithNameHeader(header string) Option {
	return func(config *config) { config.nameHeader = header }
}

// WithExamples supplies the sample values of the help texts.
func WithExamples(examples Examples) Option {
	return func(config *config) { config.examples = examples }
}

// WithDescriptions supplies a short explanation per object name, shown as a
// column of `get`.
func WithDescriptions(descriptions map[string]string) Option {
	return func(config *config) { config.descriptions = descriptions }
}

// WithCreateDefaults supplies the fields `create` sets when neither a file
// nor a flag does: what every object of the kind needs to be valid, such as
// a network being managed by the gateway and enabled. Dotted keys address
// nested fields.
func WithCreateDefaults(defaults map[string]any) Option {
	return func(config *config) { config.defaults = defaults }
}

// WithEditor replaces how `edit` opens the user's editor.
func WithEditor(editor Editor) Option {
	return func(config *config) { config.editor = editor }
}

// resolve applies the options over the defaults.
func resolve(application *app.App, descriptor resource.Descriptor, options []Option) *config {
	resolved := &config{application: application, descriptor: descriptor}

	for _, option := range options {
		if option != nil {
			option(resolved)
		}
	}

	if resolved.application == nil {
		resolved.application = app.New()
	}

	if resolved.nameHeader == "" {
		resolved.nameHeader = "Name"
	}

	resolved.argument = argumentName(resolved.nameHeader)

	if resolved.examples.Name == "" {
		resolved.examples.Name = "example"
	}

	if resolved.editor == nil {
		resolved.editor = support.EnvironmentEditor(resolved.application)
	}

	return resolved
}
