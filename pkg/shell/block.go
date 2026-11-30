package shell

import (
	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// Tone is the meaning a piece of output carries. A renderer maps it to a
// color; the plain renderer ignores it.
type Tone string

// The tones of shell output.
const (
	TonePlain  Tone = ""
	ToneMuted  Tone = "muted"
	ToneAccent Tone = "accent"
	ToneGood   Tone = "good"
	ToneWarn   Tone = "warn"
	ToneBad    Tone = "bad"
	ToneInfo   Tone = "info"
)

// Block is one piece of a command's output. The concrete types are Text,
// Table, Objects, Pairs, Notice, Faceplate, Tree, Diff, HelpList and
// Marker.
type Block interface {
	// blockKind names the concrete type, for diagnostics.
	blockKind() string
}

// Text is preformatted text, such as a manifest.
type Text struct {
	// Title is an optional heading above the text.
	Title string

	// Body is the text, possibly spanning several lines.
	Body string

	// Tone colors the body.
	Tone Tone
}

// Cell is one cell of a table.
type Cell struct {
	// Text is the cell's content.
	Text string

	// Tone colors the content.
	Tone Tone
}

// Column describes one column of a table.
type Column struct {
	// Header is the column title.
	Header string

	// Right aligns the column to the right edge, for numbers.
	Right bool

	// Flex marks a column that may be truncated when the table is too wide.
	Flex bool
}

// Table is a table with a header row.
type Table struct {
	// Title is an optional heading above the table.
	Title string

	// Columns describes the columns.
	Columns []Column

	// Rows holds one slice of cells per row.
	Rows [][]Cell

	// Empty is shown instead of the table when it has no rows.
	Empty string

	// Footer is an optional summary line below the table.
	Footer string
}

// Objects is a list of configuration objects of one kind. A renderer draws
// it as a table with the columns of the kind.
type Objects struct {
	// Descriptor describes the kind.
	Descriptor resource.Descriptor

	// Manifests are the objects.
	Manifests []api.Manifest

	// References maps the identifiers of the kinds the columns refer to
	// onto object names, so tables show names instead of identifiers.
	References map[api.Kind]map[string]string
}

// Pair is one labeled value.
type Pair struct {
	// Label names the value.
	Label string

	// Value is the value's text.
	Value string

	// Tone colors the value.
	Tone Tone
}

// Pairs is a description list.
type Pairs struct {
	// Title is an optional heading above the list.
	Title string

	// Items are the labeled values.
	Items []Pair
}

// NoticeKind ranks a notice.
type NoticeKind string

// The kinds of notices.
const (
	NoticeSuccess NoticeKind = "success"
	NoticeInfo    NoticeKind = "info"
	NoticeWarning NoticeKind = "warning"
	NoticeError   NoticeKind = "error"
)

// Notice is a one-line result or problem with optional hints.
type Notice struct {
	// Kind ranks the notice.
	Kind NoticeKind

	// Message is the notice's sentence.
	Message string

	// Hints are follow-up suggestions, or the advice of an error.
	Hints []string

	// Guidance marks a notice that only guides a person at the prompt,
	// such as the banner of configuration mode. Scripts do not print it.
	Guidance bool
}

// FaceplatePort is one port on a faceplate.
type FaceplatePort struct {
	// Idx is the port number.
	Idx int

	// Up reports whether the port has link.
	Up bool

	// Enabled reports whether the port is administratively enabled.
	Enabled bool

	// SpeedMbps is the negotiated speed.
	SpeedMbps int

	// PoE reports whether the port delivers power.
	PoE bool

	// Uplink reports whether the port is the device's uplink.
	Uplink bool

	// SFP reports whether the port is an SFP cage.
	SFP bool
}

// Faceplate is the front of a switch: its ports as they are laid out on the
// device.
type Faceplate struct {
	// Title names the device.
	Title string

	// Subtitle describes it, for example model and address.
	Subtitle string

	// Ports are the device's ports.
	Ports []FaceplatePort
}

// TreeNode is one node of a tree.
type TreeNode struct {
	// Label is the node's text.
	Label string

	// Tone colors the label.
	Tone Tone

	// Suffix is secondary text after the label.
	Suffix string

	// Children are the node's child nodes.
	Children []TreeNode
}

// Tree is a hierarchy, such as the site's topology.
type Tree struct {
	// Title is an optional heading above the tree.
	Title string

	// Roots are the top-level nodes.
	Roots []TreeNode

	// Empty is shown instead of the tree when it has no nodes.
	Empty string
}

// Change is one field that differs between the stored and the staged
// configuration of an object.
type Change struct {
	// Path is the dotted path of the field inside the object's spec.
	Path string `json:"path"`

	// Old is the stored value; nil when the field was not set.
	Old any `json:"old"`

	// New is the staged value; nil when the field is removed.
	New any `json:"new"`

	// Secret marks a change of a secret such as a passphrase. Its values
	// are redacted wherever a change is shown.
	Secret bool `json:"secret,omitempty"`
}

// Diff lists the changes staged for one object.
type Diff struct {
	// Title names the object.
	Title string

	// Changes are the differing fields, sorted by path.
	Changes []Change

	// Empty is shown when nothing differs.
	Empty string
}

// HelpEntry is one possible next word of a line.
type HelpEntry struct {
	// Text is the word, or a placeholder such as "<device>" or "<cr>".
	Text string

	// Description explains it.
	Description string
}

// HelpList is the answer to "?": the words that can follow.
type HelpList struct {
	// Title is an optional heading above the list.
	Title string

	// Entries are the possible next words.
	Entries []HelpEntry
}

// Marker points at the word of a line that could not be understood, the way
// a network operating system prints a caret below it.
type Marker struct {
	// Indent is the number of cells the line was indented by on screen: the
	// width of the prompt.
	Indent int

	// Position is the column of the offending word inside the line.
	Position int

	// Message is the complaint, such as "% Invalid input detected at '^' marker."
	Message string

	// Hints are suggestions to fix the line.
	Hints []string
}

func (Text) blockKind() string      { return "text" }
func (Table) blockKind() string     { return "table" }
func (Objects) blockKind() string   { return "objects" }
func (Pairs) blockKind() string     { return "pairs" }
func (Notice) blockKind() string    { return "notice" }
func (Faceplate) blockKind() string { return "faceplate" }
func (Tree) blockKind() string      { return "tree" }
func (Diff) blockKind() string      { return "diff" }
func (HelpList) blockKind() string  { return "help" }
func (Marker) blockKind() string    { return "marker" }

// plain returns a cell without a tone.
func plain(text string) Cell {
	return Cell{Text: text, Tone: TonePlain}
}

// toned returns a cell in a tone.
func toned(text string, tone Tone) Cell {
	return Cell{Text: text, Tone: tone}
}

// success returns a success notice.
func success(message string) Notice {
	return Notice{Kind: NoticeSuccess, Message: message}
}

// guide returns an informational notice that only matters to a person at
// the prompt.
func guide(message string) Notice {
	return Notice{Kind: NoticeInfo, Message: message, Guidance: true}
}

// info returns an informational notice.
func info(message string) Notice {
	return Notice{Kind: NoticeInfo, Message: message}
}
