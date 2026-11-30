package resourcecmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// The names of the standard verbs.
const (
	verbGet      = "get"
	verbDescribe = "describe"
	verbCreate   = "create"
	verbSet      = "set"
	verbEdit     = "edit"
	verbDelete   = "delete"
)

// Verbs returns the standard verbs for a kind: get, describe, set and edit,
// plus create and delete for kinds whose objects can come and go, and
// enable/disable when WithEnable names the switch. Kinds marked read-only
// only get the verbs that read.
func Verbs(application *app.App, descriptor resource.Descriptor, options ...Option) []*cobra.Command {
	config := resolve(application, descriptor, options)

	verbs := []*cobra.Command{newGetCommand(config), newDescribeCommand(config)}
	if descriptor.ReadOnly {
		return verbs
	}

	if !descriptor.Singleton {
		verbs = append(verbs, newCreateCommand(config))
	}

	verbs = append(verbs, newSetCommand(config), newEditCommand(config))

	if config.enablePath != "" {
		verbs = append(verbs, newSwitchCommand(config, true), newSwitchCommand(config, false))
	}

	if !descriptor.Singleton {
		verbs = append(verbs, newDeleteCommand(config))
	}

	return verbs
}

// StandardVerbs lists the verbs Verbs builds for a kind without options, for
// catalogs that describe a kind without its commands at hand.
func StandardVerbs(descriptor resource.Descriptor) []string {
	switch {
	case descriptor.ReadOnly:
		return []string{verbGet, verbDescribe}
	case descriptor.Singleton:
		return []string{verbGet, verbDescribe, verbSet, verbEdit}
	}

	return []string{verbGet, verbDescribe, verbCreate, verbSet, verbEdit, verbDelete}
}

// path returns the kind's command path, for example "unifi firewall zones".
func (config *config) path() string {
	return "unifi " + config.descriptor.Command
}

// quotedName returns the sample object name as typed in a shell.
func (config *config) quotedName() string {
	return shellQuote(config.examples.Name)
}

// example joins example lines of the kind's subject: each line is the part
// after the command path.
func (config *config) example(lines ...string) string {
	rendered := make([]string, 0, len(lines))

	for _, line := range lines {
		rendered = append(rendered, "  "+strings.TrimSpace(config.path()+" "+line))
	}

	return strings.Join(rendered, "\n")
}

// title returns the kind's singular with its first letter in upper case, for
// the start of a sentence.
func (config *config) title() string {
	return sentenceStart(config.descriptor.Singular)
}

// sentenceStart returns text with its first letter in upper case.
func sentenceStart(text string) string {
	return format.Sentence(text)
}

// label names one object in a message, for example `network "IoT"`.
func (config *config) label(name string) string {
	return fmt.Sprintf("%s %q", config.descriptor.Singular, name)
}

// argumentName turns the header of the name column into the name of the
// positional argument, for example "Domain" into "domain".
func argumentName(header string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(header), " ", "-"))
}

// shellQuote quotes a value for an example when it holds a space.
func shellQuote(value string) string {
	if strings.ContainsAny(value, " \t") {
		return `"` + value + `"`
	}

	return value
}

// Descriptor returns the descriptor of a kind from the application's
// registry, falling back to the built-in catalog so that a subject always
// has its kind even under a trimmed registry.
func Descriptor(application *app.App, kind api.Kind) resource.Descriptor {
	if application != nil {
		if descriptor, known := application.Registry().Lookup(string(kind)); known {
			return descriptor
		}
	}

	descriptor, _ := resource.Builtin().Lookup(string(kind))

	return descriptor
}
