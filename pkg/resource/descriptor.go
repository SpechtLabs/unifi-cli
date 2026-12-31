// Package resource describes the configuration kinds unifi-cli can create,
// read, update and delete on a UniFi Network controller.
//
// A Descriptor is pure data: which API serves the kind, where, and which
// fields identify an object. The client uses it to talk to the controller, the
// manifest engine to export and apply, and the commands to build one subject
// per kind. Adding a kind is adding one Descriptor to the registry.
//
//	descriptor.go  the Descriptor type and its vocabulary
//	registry.go    the Registry and the built-in catalog of kinds
package resource

import (
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// Family selects the controller API that serves a kind.
type Family string

const (
	// FamilyIntegration is the official Network Integration API
	// (/integration/v1/sites/{siteId}/...), addressed by site ID.
	FamilyIntegration Family = "integration"

	// FamilyLegacy is the controller's internal REST API
	// (/api/s/{site}/rest/...), addressed by the site's internal reference.
	// Its responses are wrapped in {"meta":…,"data":[…]}.
	FamilyLegacy Family = "legacy"

	// FamilyV2 is the controller's internal v2 API
	// (/v2/api/site/{site}/...), addressed by the site's internal reference.
	// Its responses are bare JSON arrays and objects.
	FamilyV2 Family = "v2"
)

// Format is how a value reads in a table.
type Format string

const (
	// FormatMinutes reads a number of minutes as a duration: 2880 is "2d".
	FormatMinutes Format = "minutes"

	// FormatCode reads a long numeric code in groups of five, the way it
	// is typed: "1234567890" is "12345-67890".
	FormatCode Format = "code"
)

// Requirement is a field an object must have when another field ends in a
// given suffix.
type Requirement struct {
	// Path is the dotted path of the required field.
	Path string

	// Label names the field in words, for example "WiFi passphrase".
	Label string

	// WhenPath and WhenSuffix state the condition: the requirement holds
	// when the text at WhenPath ends in WhenSuffix.
	WhenPath   string
	WhenSuffix string

	// MinLength and MaxLength bound the length of the field's text; zero
	// means no bound.
	MinLength int
	MaxLength int
}

// Column is one column of a kind's table output.
type Column struct {
	// Header is the column title.
	Header string

	// Path is the dotted path of the value inside the object, for example
	// "ipv4Configuration.hostIpAddress".
	Path string

	// Wide marks a column shown only with --output wide.
	Wide bool

	// Alternates lists further paths tried in order when Path holds no
	// value, for kinds whose objects keep the same information in different
	// fields depending on their type.
	Alternates []string

	// Reference names the kind whose identifiers the column holds. Tables
	// show the referenced objects' names instead of the raw identifiers.
	Reference api.Kind

	// Join is the path of a second value shown right after the first, for
	// values that only make sense together, such as an address and its
	// prefix length. A missing second value shows the first alone.
	Join string

	// Separator stands between the value and the joined one, for example
	// "/" or "-".
	Separator string

	// Format selects how a column's value reads in a table. The zero
	// value shows it as it is.
	Format Format

	// Inverted marks a boolean whose true value is the one that needs
	// attention, such as "blocked" or "expired".
	Inverted bool
}

// Descriptor describes one configuration kind.
type Descriptor struct {
	// Kind is the manifest kind, for example "Network".
	Kind api.Kind

	// Plural is the lowercase plural used in commands and messages.
	Plural string

	// Singular is the lowercase singular used in messages.
	Singular string

	// Description is a one-line explanation shown in help.
	Description string

	// Command is the subject that manages the kind, without the leading
	// "unifi", for example "networks" or "firewall zones".
	Command string

	// Aliases are the other names the kind's command goes by, such as
	// "wan" for "internet". A kind is found by them wherever it is found
	// by its command. They mirror the aliases of the command itself.
	Aliases []string

	// Family selects the API that serves the kind.
	Family Family

	// Path is the collection path below the family's site prefix, for
	// example "networks" or "rest/portconf".
	Path string

	// IDField is the field holding the controller-assigned identifier.
	IDField string

	// NameField is the field holding the human name objects are matched by.
	NameField string

	// Filter keeps only objects whose fields equal these values. It carves
	// several kinds out of one collection, such as VPN servers out of the
	// internal network configuration.
	Filter map[string]string

	// ReadOnlyFields lists server-managed fields stripped from manifests.
	ReadOnlyFields []string

	// Columns defines the table output.
	Columns []Column

	// PluralLabel is the plural used in prose, for example "VPN servers".
	// Empty derives it from Singular.
	PluralLabel string

	// KeyFields lists spec paths that, together with the name, identify an
	// object of a kind whose names are not unique: a firewall policy's
	// zones, a DNS record's type.
	KeyFields []string

	// Labels maps the values the API uses for the kind's enumerations to
	// the words people use: "WPA3_PERSONAL" to "WPA3 Personal", "tcp_udp"
	// to "TCP/UDP". Tables show the labels; manifests and structured
	// output keep the API's spelling. Values without a label are shown as
	// they are.
	Labels map[string]string

	// Required lists what an object of the kind cannot do without under a
	// condition, such as a passphrase for a WiFi network with a personal
	// security mode. Planning refuses an object that lacks it.
	Required []Requirement

	// Fields lists further top-level spec fields the kind has, beyond the
	// ones the columns and key fields name. Objects of one kind differ by
	// type (a DNS record has an address or a target domain), so a field may
	// be real although no object of a site uses it yet; listing it here
	// keeps it from being taken for a typo.
	Fields []string

	// Ephemeral marks kinds whose objects are not configuration, such as
	// hotspot vouchers. Exports leave them out unless the kind is named,
	// and pruning never deletes them.
	Ephemeral bool

	// Singleton marks kinds whose objects exist exactly once per name and
	// can only be updated, never created or deleted (controller settings).
	Singleton bool

	// ReadOnly marks kinds the controller only lets the CLI read.
	ReadOnly bool

	// UpdateOnly marks kinds whose objects exist outside the configuration,
	// such as devices: they can be updated, but never created or deleted.
	// Unlike a Singleton, an object is addressed by its identifier alone.
	UpdateOnly bool

	// ListPath is the collection objects are read from, when it differs
	// from the Path they are written to. Empty means Path.
	ListPath string

	// Configurable lists the only fields that are configuration, for kinds
	// whose objects are mostly observed state. Everything else is left out
	// of manifests, and an update sends only the fields that change.
	Configurable []string

	// KeyedLists maps the fields that hold a list of entries, each with an
	// identifying field, to that field. Manifests show such a list as a map
	// from identifier to entry, so that a manifest can state one entry
	// without repeating, or dropping, the others.
	KeyedLists map[string]string
}

// Fixed reports whether the kind's objects can only be updated, never
// created or deleted.
func (descriptor Descriptor) Fixed() bool {
	return descriptor.Singleton || descriptor.UpdateOnly
}

// ReadPath returns the collection the kind's objects are read from.
func (descriptor Descriptor) ReadPath() string {
	if descriptor.ListPath != "" {
		return descriptor.ListPath
	}

	return descriptor.Path
}

// Label returns the words for a value of one of the kind's enumerations, or
// the value itself when it has no label.
func (descriptor Descriptor) Label(value string) string {
	if label, known := descriptor.Labels[value]; known {
		return label
	}

	return value
}

// Value returns the API's spelling for what a user typed for one of the
// kind's enumerations: the value itself or its label, ignoring case. What
// matches neither is returned unchanged.
func (descriptor Descriptor) Value(typed string) string {
	wanted := strings.TrimSpace(typed)

	for value, label := range descriptor.Labels {
		if strings.EqualFold(value, wanted) || strings.EqualFold(label, wanted) {
			return value
		}
	}

	return typed
}

// Slug returns the kind's name for paths and arguments: its command with
// dashes for spaces, such as "firewall-policies" or "wifi". A kind without
// a command uses its plural.
func (descriptor Descriptor) Slug() string {
	if descriptor.Command == "" {
		return descriptor.Plural
	}

	return strings.ReplaceAll(descriptor.Command, " ", "-")
}

// HumanPlural returns the plural of the kind for prose, such as "port
// profiles", never the slug used in commands and paths.
func (descriptor Descriptor) HumanPlural() string {
	if descriptor.PluralLabel != "" {
		return descriptor.PluralLabel
	}

	singular := descriptor.Singular
	if singular == "" {
		return descriptor.Plural
	}

	switch {
	case strings.HasSuffix(singular, "y") && !strings.HasSuffix(singular, "ay") && !strings.HasSuffix(singular, "ey"):
		return strings.TrimSuffix(singular, "y") + "ies"
	case strings.HasSuffix(singular, "s"), strings.HasSuffix(singular, "x"), strings.HasSuffix(singular, "ch"):
		return singular + "es"
	}

	return singular + "s"
}

// Internal reports whether the kind is served by an internal controller API
// whose shape can change between UniFi Network versions.
func (descriptor Descriptor) Internal() bool {
	return descriptor.Family != FamilyIntegration
}
