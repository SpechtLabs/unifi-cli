// Package widget defines the contract every dashboard widget fulfills and
// the helpers widgets read their options with. The implementations live in
// the sibling package components, as the layout rule for a view's private
// pieces asks; the contract has a package of its own because the view and
// its components both need it and must not import each other.
//
//	widget.go   the Widget interface, its frame and option documentation
//	options.go  typed access to a widget's options
package widget

import (
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Setting documents one setting a widget reads from its options.
type Setting struct {
	// Name is the key under `options` in the dashboard configuration.
	Name string `json:"name" yaml:"name"`

	// Description says what the option does.
	Description string `json:"description" yaml:"description"`

	// Default is the value used when the option is not set, as text.
	Default string `json:"default,omitempty" yaml:"default,omitempty"`
}

// Frame is what a widget contributes to the panel around its body.
type Frame struct {
	// Subtitle is set into the right of the panel's top border: a count or
	// a state.
	Subtitle string

	// SubtitleTone colors the subtitle. The zero value renders it muted.
	SubtitleTone theme.Tone

	// Footer is set into the right of the panel's bottom border.
	Footer string
}

// Widget is one kind of dashboard widget. A widget is stateless: everything
// it draws comes from the snapshot and its options.
type Widget interface {
	// Type returns the name the widget is configured by, such as "traffic".
	Type() string

	// Title returns the panel title used when the configuration sets none.
	Title() string

	// Description returns a one-line description for the widget catalog.
	Description() string

	// Sources lists the parts of a snapshot the widget draws from, so
	// structured output can be narrowed to what the shown widgets use.
	Sources() []dashboard.Part

	// Settings documents the options the widget reads.
	Settings() []Setting

	// Height returns the number of body lines the widget prefers when it is
	// rendered width cells wide.
	Height(snapshot dashboard.Snapshot, width int, options Options) int

	// Grows reports whether the widget makes use of more lines than it
	// prefers, as graphs do, so spare screen height goes to it.
	Grows() bool

	// Listing reports whether the widget's body is a list of entries, so a
	// body cut short hides entries and the panel says how many.
	Listing() bool

	// Frame returns the subtitle and the footer of the widget's panel, whose
	// body is width cells wide, so a widget can shorten them to fit.
	Frame(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width int, options Options) Frame

	// Render draws the widget's body at most width cells wide and at most
	// height lines tall.
	Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, options Options) string
}
