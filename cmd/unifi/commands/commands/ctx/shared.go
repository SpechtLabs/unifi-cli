package ctx

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/config"
)

// find looks up a context by name. Unlike config.File.Resolve it also finds
// a context whose account or controller is missing, so that a broken context
// can still be shown, repaired and deleted.
func find(file config.File, name string) (config.Context, humane.Error) {
	context, found := file.Context(name)
	if found {
		return context, nil
	}

	known := "none"
	if names := file.ContextNames(); len(names) > 0 {
		known = strings.Join(names, ", ")
	}

	return config.Context{}, humane.New(fmt.Sprintf("Context %q does not exist.", name),
		"List your contexts with `unifi ctx get`.",
		fmt.Sprintf("Known contexts: %s.", known))
}

// target names the context a verb acts on: its argument, the --context flag,
// or the current context.
func target(scope *support.Scope, file config.File, args []string) (config.Context, humane.Error) {
	name := scope.Selection().Context
	if len(args) > 0 {
		name = args[0]
	}

	if name == "" {
		name = file.CurrentContext
	}

	if name == "" {
		return config.Context{}, humane.New("No context is selected.",
			"Name the context, or select one with `unifi ctx use <name>`.",
			"Sign in with `unifi login` to create your first context.")
	}

	return find(file, name)
}
