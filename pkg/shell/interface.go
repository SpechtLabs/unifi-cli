// Package shell is the engine of `unifi shell`: an interactive configuration
// shell in the style of a network operating system. It knows modes and
// prompts, parses lines against a command grammar with unambiguous
// abbreviations, offers context-sensitive help and tab completion, and runs
// commands against a UniFi Network controller.
//
// The engine is independent of the terminal. A front end feeds it lines and
// prints what it returns; output is a list of Blocks that a Renderer turns
// into text, so the same command renders plainly in a script and themed in
// the interactive shell.
//
//	interface.go     the Backend and Renderer contracts
//	shell.go         the Shell: Execute, Prompt, Complete, Help
//	options.go       the functional options
//	block.go         the output document model
//	objects.go       configuration objects and changes as plain blocks
//	token.go         splitting a line into words and pipes
//	grammar.go       the command tree and how a line walks it
//	grammar_*.go     the commands of every mode, as data
//	handler_*.go     what the commands do
//	mode.go          modes and prompts
//	complete.go      tab completion
//	help.go          context-sensitive help and the command reference
//	pipe.go          the output filters behind "|"
//	cache.go         the names completion and parsing resolve against
//	edit.go          staged edits of configuration objects
//	history.go       the persisted command history
//	script.go        running a script of lines
//	errors.go        the typed errors
//	plain/           the plain-text Renderer
//	backend/         the Backend over a connected session
//	mocks/           the hand-written mocks
package shell

import (
	"context"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// Backend is what the shell needs from a connected session: the client of
// one controller, the site commands act on, and a way to switch sites.
type Backend interface {
	// Client returns the client of the controller the shell is attached to.
	Client() unifi.Client

	// ContextName returns the name of the context the shell was started in.
	// It leads the prompt.
	ContextName() string

	// Site returns the site commands currently act on.
	Site() api.Site

	// Sites lists the sites of the controller.
	Sites(ctx context.Context) ([]api.Site, humane.Error)

	// UseSite switches to the site with the given name, internal reference
	// or ID and returns it.
	UseSite(ctx context.Context, name string) (api.Site, humane.Error)

	// Registry returns the catalog of configuration kinds.
	Registry() resource.Registry
}

// Renderer turns the output of a command into text.
type Renderer interface {
	// Render draws blocks below each other within the given width. A width
	// of zero or less means unlimited.
	Render(blocks []Block, width int) string
}
