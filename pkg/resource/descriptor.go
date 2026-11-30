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

	// Ephemeral marks kinds whose objects are not configuration, such as
	// hotspot vouchers. Exports leave them out unless the kind is named,
	// and pruning never deletes them.
	Ephemeral bool

	// Singleton marks kinds whose objects exist exactly once per name and
	// can only be updated, never created or deleted (controller settings).
	Singleton bool

	// ReadOnly marks kinds the controller only lets the CLI read.
	ReadOnly bool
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
