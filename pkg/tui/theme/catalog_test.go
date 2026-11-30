package theme_test

import (
	"fmt"
	"image/color"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// seriesLength is the number of series colors every built-in theme defines.
const seriesLength = 8

// schemes lists both schemes every theme must resolve for.
func schemes() []theme.Scheme {
	return []theme.Scheme{theme.Dark, theme.Light}
}

// sameColor reports whether two colors are the same RGBA value.
func sameColor(left, right color.Color) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}

	leftR, leftG, leftB, leftA := left.RGBA()
	rightR, rightG, rightB, rightA := right.RGBA()

	return leftR == rightR && leftG == rightG && leftB == rightB && leftA == rightA
}

// namedColor is one token of a resolved theme, for table-driven comparison.
type namedColor struct {
	name  string
	color color.Color
}

// tokenColors lists the twelve semantic colors of a token set by name.
func tokenColors(tokens theme.Tokens) []namedColor {
	return []namedColor{
		{name: "background", color: tokens.Background}, {name: "surface", color: tokens.Surface},
		{name: "border", color: tokens.Border}, {name: "text", color: tokens.Text},
		{name: "muted", color: tokens.Muted}, {name: "subtle", color: tokens.Subtle},
		{name: "primary", color: tokens.Primary}, {name: "secondary", color: tokens.Secondary},
		{name: "success", color: tokens.Success}, {name: "warning", color: tokens.Warning},
		{name: "danger", color: tokens.Danger}, {name: "info", color: tokens.Info},
	}
}

// assertSameTokens fails the test for every token that differs.
func assertSameTokens(t *testing.T, got, want theme.Tokens) {
	t.Helper()

	wantColors := tokenColors(want)
	for index, gotColor := range tokenColors(got) {
		if !sameColor(gotColor.color, wantColors[index].color) {
			t.Errorf("token %q = %v, want %v", gotColor.name, gotColor.color, wantColors[index].color)
		}
	}

	if len(got.Series) != len(want.Series) {
		t.Fatalf("series has %d colors, want %d", len(got.Series), len(want.Series))
	}

	for index := range got.Series {
		if !sameColor(got.Series[index], want.Series[index]) {
			t.Errorf("series[%d] = %v, want %v", index, got.Series[index], want.Series[index])
		}
	}
}

// definedTokens lists the raw token values of one scheme by name.
func definedTokens(tokens theme.TokenDefinition) map[string]string {
	return map[string]string{
		"background": tokens.Background, "surface": tokens.Surface, "border": tokens.Border,
		"text": tokens.Text, "muted": tokens.Muted, "subtle": tokens.Subtle,
		"primary": tokens.Primary, "secondary": tokens.Secondary, "success": tokens.Success,
		"warning": tokens.Warning, "danger": tokens.Danger, "info": tokens.Info,
	}
}

// userThemes builds a user theme file system from name to file content.
func userThemes(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, content := range files {
		fsys[name+".yaml"] = &fstest.MapFile{Data: []byte(content)}
	}

	return fsys
}

func TestBuiltinThemesAreListed(t *testing.T) {
	t.Parallel()

	want := []string{"catppuccin", "dracula", "gruvbox", "mono", "nord", "solarized", "tokyo-night", "unifi"}
	got := make([]string, 0, len(want))

	for _, entry := range (theme.Catalog{}).Entries() {
		if !entry.Builtin {
			t.Errorf("entry %q is not marked builtin", entry.Name)
		}

		got = append(got, entry.Name)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("built-in themes = %v, want %v", got, want)
	}
}

func TestBuiltinThemes(t *testing.T) {
	t.Parallel()

	catalog := theme.Catalog{}

	for _, entry := range catalog.Entries() {
		t.Run(entry.Name, func(t *testing.T) {
			t.Parallel()

			definition, loadErr := catalog.Definition(entry.Name)
			if loadErr != nil {
				t.Fatalf("load: %v", loadErr)
			}

			if definition.Name != entry.Name {
				t.Errorf("name = %q, want the file name %q", definition.Name, entry.Name)
			}

			if definition.Description == "" || entry.Description != definition.Description {
				t.Errorf("description = %q, entry description = %q; want both set and equal", definition.Description, entry.Description)
			}

			if definition.Kind != theme.KindTheme || definition.APIVersion == "" {
				t.Errorf("kind = %q, apiVersion = %q; want %q and a version", definition.Kind, definition.APIVersion, theme.KindTheme)
			}

			if definition.Border == "" || definition.Glyphs == "" {
				t.Errorf("border = %q, glyphs = %q; want both set", definition.Border, definition.Glyphs)
			}

			if definition.Extends != "" {
				t.Errorf("extends = %q; built-in themes are self-contained", definition.Extends)
			}

			schemeTokens := map[theme.Scheme]theme.TokenDefinition{theme.Dark: definition.Dark, theme.Light: definition.Light}
			for _, scheme := range schemes() {
				for token, value := range definedTokens(schemeTokens[scheme]) {
					if value == "" {
						t.Errorf("%s scheme leaves %q undefined", scheme, token)
					}
				}

				if count := len(schemeTokens[scheme].Series); count != seriesLength {
					t.Errorf("%s scheme defines %d series colors, want %d", scheme, count, seriesLength)
				}

				resolved, resolveErr := catalog.Resolve(entry.Name, scheme)
				if resolveErr != nil {
					t.Fatalf("resolve %s: %v", scheme, resolveErr)
				}

				if resolved.Name != entry.Name || resolved.Scheme != scheme {
					t.Errorf("resolved name/scheme = %q/%q, want %q/%q", resolved.Name, resolved.Scheme, entry.Name, scheme)
				}

				if len(resolved.Colors.Series) != seriesLength {
					t.Errorf("%s scheme resolves %d series colors, want %d", scheme, len(resolved.Colors.Series), seriesLength)
				}
			}
		})
	}
}

func TestBuiltinUnifiMatchesDefault(t *testing.T) {
	t.Parallel()

	for _, scheme := range schemes() {
		t.Run(string(scheme), func(t *testing.T) {
			t.Parallel()

			got, resolveErr := (theme.Catalog{}).Resolve(theme.DefaultName, scheme)
			if resolveErr != nil {
				t.Fatalf("resolve: %v", resolveErr)
			}

			want := theme.Default(scheme)

			if got.Name != want.Name || got.Scheme != want.Scheme {
				t.Errorf("name/scheme = %q/%q, want %q/%q", got.Name, got.Scheme, want.Name, want.Scheme)
			}

			if got.Border != want.Border {
				t.Errorf("border = %+v, want %+v", got.Border, want.Border)
			}

			if !reflect.DeepEqual(got.Glyphs, want.Glyphs) {
				t.Errorf("glyphs = %+v, want %+v", got.Glyphs, want.Glyphs)
			}

			assertSameTokens(t, got.Colors, want.Colors)
		})
	}
}

func TestResolveEmptyNameIsDefault(t *testing.T) {
	t.Parallel()

	got, resolveErr := (theme.Catalog{}).Resolve("", theme.Dark)
	if resolveErr != nil {
		t.Fatalf("resolve: %v", resolveErr)
	}

	if got.Name != theme.DefaultName {
		t.Errorf("name = %q, want %q", got.Name, theme.DefaultName)
	}

	assertSameTokens(t, got.Colors, theme.Default(theme.Dark).Colors)
}

func TestCatalogRejectsBadNames(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		theme string
	}{
		{name: "empty", theme: ""},
		{name: "slash", theme: "a/b"},
		{name: "backslash", theme: `a\b`},
		{name: "traversal", theme: "../unifi"},
		{name: "unknown", theme: "does-not-exist"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if _, loadErr := (theme.Catalog{}).Definition(tc.theme); loadErr == nil {
				t.Errorf("Definition(%q) succeeded, want an error", tc.theme)
			} else if len(loadErr.Advice()) == 0 {
				t.Errorf("Definition(%q) error carries no advice", tc.theme)
			}
		})
	}
}

func TestUserThemeShadowsBuiltin(t *testing.T) {
	t.Parallel()

	catalog := theme.Catalog{User: userThemes(map[string]string{
		"nord": "kind: Theme\ndescription: My nord\ndark:\n  primary: \"#112233\"\nlight:\n  primary: \"#445566\"\n",
		"mine": "kind: Theme\ndescription: Mine\n",
	})}

	for scheme, want := range map[theme.Scheme]string{theme.Dark: "#112233", theme.Light: "#445566"} {
		resolved, resolveErr := catalog.Resolve("nord", scheme)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", scheme, resolveErr)
		}

		builtin, builtinErr := (theme.Catalog{}).Resolve("nord", scheme)
		if builtinErr != nil {
			t.Fatalf("resolve builtin %s: %v", scheme, builtinErr)
		}

		if !sameColor(resolved.Colors.Primary, hex(t, want)) {
			t.Errorf("%s primary = %v, want the user's %s", scheme, resolved.Colors.Primary, want)
		}

		if sameColor(resolved.Colors.Primary, builtin.Colors.Primary) {
			t.Errorf("%s primary still is the built-in nord's", scheme)
		}

		// Tokens the user's file leaves out fall back to the default theme,
		// not to the shadowed built-in.
		if !sameColor(resolved.Colors.Text, theme.Default(scheme).Colors.Text) {
			t.Errorf("%s text = %v, want the default theme's", scheme, resolved.Colors.Text)
		}
	}

	entries := map[string]theme.Entry{}
	for _, entry := range catalog.Entries() {
		entries[entry.Name] = entry
	}

	if entry := entries["nord"]; entry.Builtin || entry.Description != "My nord" {
		t.Errorf("nord entry = %+v, want the user's theme", entry)
	}

	if entry, found := entries["mine"]; !found || entry.Builtin {
		t.Errorf("mine entry = %+v (found %t), want a user theme", entry, found)
	}

	if entry := entries["unifi"]; !entry.Builtin {
		t.Errorf("unifi entry = %+v, want a built-in theme", entry)
	}
}

func TestExtends(t *testing.T) {
	t.Parallel()

	catalog := theme.Catalog{User: userThemes(map[string]string{
		"child": "kind: Theme\ndescription: Child\nextends: nord\nborder: double\n" +
			"palette:\n  hot: \"#FF00AA\"\ndark:\n  primary: p:hot\n  danger: p:nord12\n",
		"grandchild": "kind: Theme\nextends: child\nglyphs: ascii\ndark:\n  success: \"#00FF00\"\n  series: [\"p:hot\", \"p:nord8\"]\n",
	})}

	nord, nordErr := (theme.Catalog{}).Resolve("nord", theme.Dark)
	if nordErr != nil {
		t.Fatalf("resolve nord: %v", nordErr)
	}

	nordLight, nordLightErr := (theme.Catalog{}).Resolve("nord", theme.Light)
	if nordLightErr != nil {
		t.Fatalf("resolve nord light: %v", nordLightErr)
	}

	t.Run("child overrides and inherits", func(t *testing.T) {
		t.Parallel()

		definition, loadErr := catalog.Definition("child")
		if loadErr != nil {
			t.Fatalf("load: %v", loadErr)
		}

		if definition.Name != "child" || definition.Description != "Child" || definition.Extends != "" {
			t.Errorf("merged identity = %q/%q/extends %q, want child/Child/none", definition.Name, definition.Description, definition.Extends)
		}

		if definition.Palette["hot"] != "#FF00AA" || definition.Palette["nord0"] == "" {
			t.Errorf("merged palette lacks the child's or the base's entries: %v", definition.Palette)
		}

		child, resolveErr := definition.Resolve(theme.Dark)
		if resolveErr != nil {
			t.Fatalf("resolve: %v", resolveErr)
		}

		want := nord.Colors
		want.Primary = hex(t, "#FF00AA")
		want.Danger = hex(t, "#D08770")
		assertSameTokens(t, child.Colors, want)

		if child.Border == nord.Border {
			t.Errorf("border was not overridden by the child")
		}

		if child.Glyphs.Set != theme.GlyphsUnicode {
			t.Errorf("glyph set = %q, want the inherited unicode", child.Glyphs.Set)
		}

		childLight, lightErr := definition.Resolve(theme.Light)
		if lightErr != nil {
			t.Fatalf("resolve light: %v", lightErr)
		}

		assertSameTokens(t, childLight.Colors, nordLight.Colors)
	})

	t.Run("chain of two", func(t *testing.T) {
		t.Parallel()

		grandchild, resolveErr := catalog.Resolve("grandchild", theme.Dark)
		if resolveErr != nil {
			t.Fatalf("resolve: %v", resolveErr)
		}

		want := nord.Colors
		want.Primary = hex(t, "#FF00AA")
		want.Danger = hex(t, "#D08770")
		want.Success = hex(t, "#00FF00")
		want.Series = []color.Color{hex(t, "#FF00AA"), hex(t, "#88C0D0")}
		assertSameTokens(t, grandchild.Colors, want)

		if grandchild.Name != "grandchild" {
			t.Errorf("name = %q, want grandchild", grandchild.Name)
		}

		if grandchild.Glyphs.Set != theme.GlyphsASCII {
			t.Errorf("glyph set = %q, want ascii", grandchild.Glyphs.Set)
		}

		child, childErr := catalog.Resolve("child", theme.Dark)
		if childErr != nil {
			t.Fatalf("resolve child: %v", childErr)
		}

		if grandchild.Border != child.Border {
			t.Errorf("border was not inherited through the chain")
		}
	})
}

func TestExtendsErrors(t *testing.T) {
	t.Parallel()

	deep := map[string]string{}
	for index := range 12 {
		deep[fmt.Sprintf("deep%d", index)] = fmt.Sprintf("kind: Theme\nextends: deep%d\n", index+1)
	}

	deep["deep12"] = "kind: Theme\n"

	cases := []struct {
		name  string
		files map[string]string
		load  string
	}{
		{name: "unknown base", files: map[string]string{"orphan": "kind: Theme\nextends: nowhere\n"}, load: "orphan"},
		{name: "cycle", files: map[string]string{"ping": "kind: Theme\nextends: pong\n", "pong": "kind: Theme\nextends: ping\n"}, load: "ping"},
		{name: "too deep", files: deep, load: "deep0"},
		{name: "broken base", files: map[string]string{"top": "kind: Theme\nextends: broken\n", "broken": "kind: [\n"}, load: "top"},
		{name: "invalid base name", files: map[string]string{"sneaky": "kind: Theme\nextends: ../unifi\n"}, load: "sneaky"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			catalog := theme.Catalog{User: userThemes(tc.files)}
			if _, loadErr := catalog.Definition(tc.load); loadErr == nil {
				t.Errorf("Definition(%q) succeeded, want an error", tc.load)
			} else if len(loadErr.Advice()) == 0 {
				t.Errorf("Definition(%q) error carries no advice", tc.load)
			}

			if _, resolveErr := catalog.Resolve(tc.load, theme.Dark); resolveErr == nil {
				t.Errorf("Resolve(%q) succeeded, want an error", tc.load)
			}
		})
	}
}

func TestSelfExtendingThemeLoads(t *testing.T) {
	t.Parallel()

	catalog := theme.Catalog{User: userThemes(map[string]string{
		"loop": "kind: Theme\nextends: loop\ndark:\n  primary: \"#010203\"\n",
	})}

	resolved, resolveErr := catalog.Resolve("loop", theme.Dark)
	if resolveErr != nil {
		t.Fatalf("resolve: %v", resolveErr)
	}

	if !sameColor(resolved.Colors.Primary, hex(t, "#010203")) {
		t.Errorf("primary = %v, want #010203", resolved.Colors.Primary)
	}
}
