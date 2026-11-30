package theme_test

import (
	"image/color"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// hex resolves a #RRGGBB value through a Definition, so tests compare
// against colors built the same way the package builds them.
func hex(t *testing.T, value string) color.Color {
	t.Helper()

	definition := theme.Definition{Name: "hex", Dark: theme.TokenDefinition{Text: value}}

	resolved, resolveErr := definition.Resolve(theme.Dark)
	if resolveErr != nil {
		t.Fatalf("resolve %s: %v", value, resolveErr)
	}

	return resolved.Colors.Text
}

func TestParse(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		data    string
		wantErr bool
	}{
		{name: "minimal", data: "kind: Theme\nname: tiny\n"},
		{name: "full token", data: "kind: Theme\ndark:\n  primary: \"#123456\"\n  series: [\"#123456\"]\n"},
		{name: "unknown top-level field", data: "kind: Theme\nshade: red\n", wantErr: true},
		{name: "unknown token", data: "kind: Theme\ndark:\n  primay: \"#123456\"\n", wantErr: true},
		{name: "wrong type", data: "kind: Theme\npalette: [1, 2]\n", wantErr: true},
		{name: "malformed yaml", data: "kind: [\n", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, parseErr := theme.Parse([]byte(tc.data))
			if (parseErr != nil) != tc.wantErr {
				t.Fatalf("Parse error = %v, want error %t", parseErr, tc.wantErr)
			}

			if parseErr != nil && len(parseErr.Advice()) == 0 {
				t.Errorf("Parse error carries no advice")
			}
		})
	}
}

func TestResolveRejectsBadColors(t *testing.T) {
	t.Parallel()

	palette := map[string]string{"blue": "#0000FF", "broken": "blue"}

	cases := []struct {
		name   string
		tokens theme.TokenDefinition
	}{
		{name: "unknown palette reference", tokens: theme.TokenDefinition{Primary: "p:nope"}},
		{name: "empty palette reference", tokens: theme.TokenDefinition{Primary: "p:"}},
		{name: "palette entry is not a color", tokens: theme.TokenDefinition{Border: "p:broken"}},
		{name: "color name", tokens: theme.TokenDefinition{Text: "red"}},
		{name: "short hex", tokens: theme.TokenDefinition{Text: "#FFF"}},
		{name: "missing hash", tokens: theme.TokenDefinition{Muted: "A0A0A0"}},
		{name: "not hex digits", tokens: theme.TokenDefinition{Danger: "#GG0000"}},
		{name: "alpha channel", tokens: theme.TokenDefinition{Info: "#11223344"}},
		{name: "bad series reference", tokens: theme.TokenDefinition{Series: []string{"p:blue", "p:nope"}}},
		{name: "bad series hex", tokens: theme.TokenDefinition{Series: []string{"#12345"}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			for _, scheme := range schemes() {
				definition := theme.Definition{Name: "bad", Palette: palette, Dark: tc.tokens, Light: tc.tokens}

				_, resolveErr := definition.Resolve(scheme)
				if resolveErr == nil {
					t.Fatalf("Resolve(%s) succeeded, want an error", scheme)
				}

				if len(resolveErr.Advice()) == 0 {
					t.Errorf("Resolve(%s) error carries no advice", scheme)
				}
			}
		})
	}
}

func TestResolveOnlyValidatesTheRequestedScheme(t *testing.T) {
	t.Parallel()

	definition := theme.Definition{Name: "half", Light: theme.TokenDefinition{Text: "nonsense"}}

	if _, resolveErr := definition.Resolve(theme.Dark); resolveErr != nil {
		t.Errorf("Resolve(dark) = %v, want success", resolveErr)
	}

	if _, resolveErr := definition.Resolve(theme.Light); resolveErr == nil {
		t.Errorf("Resolve(light) succeeded, want an error")
	}
}

func TestResolveFallsBackToDefault(t *testing.T) {
	t.Parallel()

	for _, scheme := range schemes() {
		t.Run(string(scheme), func(t *testing.T) {
			t.Parallel()

			definition := theme.Definition{
				Name:    "partial",
				Palette: map[string]string{"hot": "#FF00AA"},
				Dark:    theme.TokenDefinition{Primary: "p:hot"},
				Light:   theme.TokenDefinition{Primary: "p:hot"},
			}

			resolved, resolveErr := definition.Resolve(scheme)
			if resolveErr != nil {
				t.Fatalf("resolve: %v", resolveErr)
			}

			want := theme.Default(scheme).Colors
			want.Primary = hex(t, "#FF00AA")
			assertSameTokens(t, resolved.Colors, want)

			if resolved.Name != "partial" || resolved.Scheme != scheme {
				t.Errorf("name/scheme = %q/%q, want partial/%s", resolved.Name, resolved.Scheme, scheme)
			}
		})
	}
}

func TestResolveBorderAndGlyphs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		border     string
		glyphs     string
		wantTop    string
		wantGlyphs theme.GlyphSet
	}{
		{name: "defaults", wantTop: "─", wantGlyphs: theme.GlyphsUnicode},
		{name: "rounded", border: "rounded", glyphs: "unicode", wantTop: "─", wantGlyphs: theme.GlyphsUnicode},
		{name: "square", border: "Square", wantTop: "─", wantGlyphs: theme.GlyphsUnicode},
		{name: "thick", border: "thick", wantTop: "━", wantGlyphs: theme.GlyphsUnicode},
		{name: "double", border: "double", wantTop: "═", wantGlyphs: theme.GlyphsUnicode},
		{name: "ascii", border: "ascii", glyphs: "ascii", wantTop: "-", wantGlyphs: theme.GlyphsASCII},
		{name: "unknown falls back", border: "wobbly", glyphs: "emoji", wantTop: "─", wantGlyphs: theme.GlyphsUnicode},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			definition := theme.Definition{Name: tc.name, Border: tc.border, Glyphs: tc.glyphs}

			resolved, resolveErr := definition.Resolve(theme.Dark)
			if resolveErr != nil {
				t.Fatalf("resolve: %v", resolveErr)
			}

			if resolved.Border.Top != tc.wantTop {
				t.Errorf("border top = %q, want %q", resolved.Border.Top, tc.wantTop)
			}

			if resolved.Glyphs.Set != tc.wantGlyphs {
				t.Errorf("glyph set = %q, want %q", resolved.Glyphs.Set, tc.wantGlyphs)
			}
		})
	}
}
