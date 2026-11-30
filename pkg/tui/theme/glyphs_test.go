package theme_test

import (
	"reflect"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// glyphStrings collects every string and []string field of a glyph set by
// field name, so glyphs added later are covered without touching the test.
func glyphStrings(glyphs theme.Glyphs) map[string][]string {
	collected := map[string][]string{}
	value := reflect.ValueOf(glyphs)

	for index := range value.NumField() {
		name := value.Type().Field(index).Name
		field := value.Field(index)

		switch field.Kind() { //nolint:exhaustive // only string-like fields carry glyphs
		case reflect.String:
			collected[name] = []string{field.String()}
		case reflect.Slice:
			if field.Type().Elem().Kind() != reflect.String {
				continue
			}

			levels := make([]string, 0, field.Len())
			for level := range field.Len() {
				levels = append(levels, field.Index(level).String())
			}

			collected[name] = levels
		}
	}

	return collected
}

func TestGlyphsFor(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		set         theme.GlyphSet
		wantSet     theme.GlyphSet
		wantBraille bool
		sevenBit    bool
	}{
		{name: "unicode", set: theme.GlyphsUnicode, wantSet: theme.GlyphsUnicode, wantBraille: true},
		{name: "ascii", set: theme.GlyphsASCII, wantSet: theme.GlyphsASCII, sevenBit: true},
		{name: "empty falls back to unicode", set: theme.GlyphSet(""), wantSet: theme.GlyphsUnicode, wantBraille: true},
		{name: "unknown falls back to unicode", set: theme.GlyphSet("emoji"), wantSet: theme.GlyphsUnicode, wantBraille: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			glyphs := theme.GlyphsFor(tc.set)

			if glyphs.Set != tc.wantSet {
				t.Errorf("Set = %q, want %q", glyphs.Set, tc.wantSet)
			}

			if glyphs.Braille != tc.wantBraille {
				t.Errorf("Braille = %t, want %t", glyphs.Braille, tc.wantBraille)
			}

			for field, values := range glyphStrings(glyphs) {
				if len(values) == 0 {
					t.Errorf("%s is empty", field)
				}

				for _, value := range values {
					if value == "" {
						t.Errorf("%s holds an empty glyph", field)
					}

					if tc.sevenBit && !sevenBit(value) {
						t.Errorf("%s = %q is not 7-bit ASCII", field, value)
					}
				}
			}
		})
	}
}

// sevenBit reports whether text holds only printable 7-bit characters.
func sevenBit(text string) bool {
	for _, char := range text {
		if char < 0x20 || char > 0x7E {
			return false
		}
	}

	return true
}

func TestGlyphSetsAgreeOnShape(t *testing.T) {
	t.Parallel()

	unicode := glyphStrings(theme.GlyphsFor(theme.GlyphsUnicode))
	ascii := glyphStrings(theme.GlyphsFor(theme.GlyphsASCII))

	for field, unicodeValues := range unicode {
		asciiValues := ascii[field]

		if len(asciiValues) != len(unicodeValues) {
			t.Errorf("%s has %d ascii glyphs but %d unicode glyphs", field, len(asciiValues), len(unicodeValues))

			continue
		}

		// Components lay out with either set, so a glyph must occupy the
		// same number of cells in both.
		for index := range unicodeValues {
			if field == "Set" {
				continue
			}

			if got, want := ansi.StringWidth(asciiValues[index]), ansi.StringWidth(unicodeValues[index]); got != want {
				t.Errorf("%s[%d]: ascii %q is %d cells wide, unicode %q is %d", field, index, asciiValues[index], got, unicodeValues[index], want)
			}
		}
	}

	if spark := unicode["Spark"]; len(spark) != 8 {
		t.Errorf("Spark has %d levels, want 8", len(spark))
	}
}

func TestWithGlyphSetKeepsTheThemeConsistent(t *testing.T) {
	t.Parallel()

	rounded := theme.Default(theme.Dark)

	ascii := rounded.WithGlyphSet(theme.GlyphsASCII)
	if ascii.Glyphs.Set != theme.GlyphsASCII {
		t.Fatalf("the glyph set is %q", ascii.Glyphs.Set)
	}

	border := ascii.Border
	for _, piece := range []string{border.Top, border.Bottom, border.Left, border.Right, border.TopLeft, border.TopRight, border.BottomLeft, border.BottomRight} {
		for _, char := range piece {
			if char > 127 {
				t.Errorf("the ASCII glyph set kept the border piece %q", piece)
			}
		}
	}

	unicode := rounded.WithGlyphSet(theme.GlyphsUnicode)
	if unicode.Border != rounded.Border || unicode.Glyphs.Set != theme.GlyphsUnicode {
		t.Error("the unicode glyph set must keep the theme's own border")
	}

	if ascii.Glyphs.Dots() != "..." || ascii.Glyphs.Between() != ", " {
		t.Errorf("ASCII dots %q and joiner %q", ascii.Glyphs.Dots(), ascii.Glyphs.Between())
	}

	if unicode.Glyphs.Dots() != "…" || unicode.Glyphs.Between() != " · " {
		t.Errorf("unicode dots %q and joiner %q", unicode.Glyphs.Dots(), unicode.Glyphs.Between())
	}
}
