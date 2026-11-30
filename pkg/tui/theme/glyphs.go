package theme

// GlyphSet names a set of symbols.
type GlyphSet string

const (
	// GlyphsUnicode uses box-drawing, block and braille characters.
	GlyphsUnicode GlyphSet = "unicode"

	// GlyphsASCII uses only 7-bit characters, for terminals and fonts that
	// cannot draw the unicode set.
	GlyphsASCII GlyphSet = "ascii"
)

// Glyphs is the set of symbols components draw with.
type Glyphs struct {
	// Set names the glyph set.
	Set GlyphSet

	// Dot marks a state, as in "● online".
	Dot string

	// DotEmpty marks an inactive state.
	DotEmpty string

	// Check marks success.
	Check string

	// Cross marks failure.
	Cross string

	// Warning marks a warning.
	Warning string

	// Bullet starts a list item.
	Bullet string

	// ArrowUp marks upload and increase.
	ArrowUp string

	// ArrowDown marks download and decrease.
	ArrowDown string

	// ArrowRight marks a relation or a current item.
	ArrowRight string

	// Ellipsis marks truncated text.
	Ellipsis string

	// Separator divides inline items.
	Separator string

	// BarFull is a filled bar segment.
	BarFull string

	// BarEmpty is an empty bar segment.
	BarEmpty string

	// Spark lists the sparkline levels from lowest to highest.
	Spark []string

	// Braille reports whether charts may use braille dots for sub-cell
	// resolution.
	Braille bool

	// Lightning marks PoE power.
	Lightning string

	// Wireless marks a wireless link.
	Wireless string

	// TreeBranch, TreeLast, TreePipe and TreeSpace draw tree guides.
	TreeBranch string
	TreeLast   string
	TreePipe   string
	TreeSpace  string

	// Rule is a horizontal rule segment.
	Rule string

	// RuleBold is an emphasized horizontal rule segment, as under the
	// active tab.
	RuleBold string

	// DashHorizontal and DashVertical draw dashed connector lines, as for
	// wireless links in diagrams.
	DashHorizontal string
	DashVertical   string

	// Shades lists the fill levels of heatmap cells from lightest to
	// heaviest.
	Shades []string

	// PortUp, PortDown and PortDisabled draw the ports of a switch
	// faceplate.
	PortUp       string
	PortDown     string
	PortDisabled string
}

// GlyphsFor returns the named glyph set, falling back to unicode.
func GlyphsFor(set GlyphSet) Glyphs {
	if set == GlyphsASCII {
		return Glyphs{
			Set: GlyphsASCII, Dot: "*", DotEmpty: "o", Check: "+", Cross: "x", Warning: "!",
			Bullet: "-", ArrowUp: "^", ArrowDown: "v", ArrowRight: ">", Ellipsis: "~", Separator: "|",
			BarFull: "#", BarEmpty: ".", Spark: []string{"_", ".", "-", "=", "+", "*", "#", "#"},
			Braille: false, Lightning: "z", Wireless: "~",
			TreeBranch: "|- ", TreeLast: "`- ", TreePipe: "|  ", TreeSpace: "   ",
			Rule: "-", RuleBold: "=", DashHorizontal: ".", DashVertical: ":",
			Shades: []string{".", ":", "=", "#"},
			PortUp: "#", PortDown: "-", PortDisabled: "x",
		}
	}

	return Glyphs{
		Set: GlyphsUnicode, Dot: "●", DotEmpty: "○", Check: "✓", Cross: "✗", Warning: "▲",
		Bullet: "•", ArrowUp: "↑", ArrowDown: "↓", ArrowRight: "→", Ellipsis: "…", Separator: "·",
		BarFull: "█", BarEmpty: "░", Spark: []string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"},
		Braille: true, Lightning: "ϟ", Wireless: "≈",
		TreeBranch: "├─ ", TreeLast: "└─ ", TreePipe: "│  ", TreeSpace: "   ",
		Rule: "─", RuleBold: "━", DashHorizontal: "┄", DashVertical: "┆",
		Shades: []string{"░", "▒", "▓", "█"},
		PortUp: "■", PortDown: "□", PortDisabled: "×",
	}
}
