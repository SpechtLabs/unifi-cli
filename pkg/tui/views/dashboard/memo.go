package dashboard

import (
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// memoLimit is the number of rendered panels a Memo keeps before it starts
// over, which bounds it while a window is being resized.
const memoLimit = 256

// memoKey identifies one rendered panel: which widget, at what size, in
// which state of focus.
type memoKey struct {
	index   int
	width   int
	height  int
	focused bool
}

// frameKey identifies one rendered tab body: what is shown, how it is
// scrolled and focused, and at what size.
type frameKey struct {
	tab     Tab
	zoom    bool
	focus   int
	first   int
	column  int
	line    int
	stamped bool
	width   int
	height  int
	clients bool
	layout  string
}

// Memo remembers rendered panels, so a frame that follows a key press or a
// tick redraws only what changed. A panel is reused while the data version,
// the theme and its size and focus are the same. The interactive model
// owns one; a nil Memo renders everything anew. It is not safe for
// concurrent use.
type Memo struct {
	version uint64
	theme   string
	panels  map[memoKey]string
	frames  map[frameKey]string
}

// NewMemo returns an empty memo.
func NewMemo() *Memo {
	return &Memo{panels: map[memoKey]string{}, frames: map[frameKey]string{}}
}

// Expect tells the memo which data version and theme the following renders
// belong to. Panels remembered for another version or theme are dropped.
func (memo *Memo) Expect(version uint64, current theme.Theme) {
	if memo == nil {
		return
	}

	identity := current.Name + "/" + string(current.Scheme) + "/" + string(current.Glyphs.Set)
	if memo.version == version && memo.theme == identity && len(memo.panels) < memoLimit && len(memo.frames) < memoLimit {
		return
	}

	memo.version, memo.theme = version, identity
	clear(memo.panels)
	clear(memo.frames)
}

// frame returns the remembered body of a tab, or builds and remembers it.
func (memo *Memo) frame(key frameKey, build func() string) string {
	if memo == nil {
		return build()
	}

	if rendered, found := memo.frames[key]; found {
		return rendered
	}

	rendered := build()
	memo.frames[key] = rendered

	return rendered
}

// panel returns the remembered rendering of a panel, or renders and
// remembers it.
func (memo *Memo) panel(dashboardTheme theme.Theme, snapshot dashboard.Snapshot, placed slot, height int, focused bool) string {
	if memo == nil {
		return Panel(dashboardTheme, snapshot, placed.config, placed.width, height, focused)
	}

	key := memoKey{index: placed.index, width: placed.width, height: height, focused: focused}
	if rendered, found := memo.panels[key]; found {
		return rendered
	}

	rendered := Panel(dashboardTheme, snapshot, placed.config, placed.width, height, focused)
	memo.panels[key] = rendered

	return rendered
}
