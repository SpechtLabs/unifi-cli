package themes_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/themes"
)

// variants resolves a built-in theme for both schemes.
func variants(t *testing.T, name string) themes.Variants {
	t.Helper()

	catalog := theme.Catalog{}

	definition, loadErr := catalog.Definition(name)
	if loadErr != nil {
		t.Fatalf("load theme %s: %v", name, loadErr)
	}

	dark, darkErr := definition.Resolve(theme.Dark)
	if darkErr != nil {
		t.Fatalf("resolve dark %s: %v", name, darkErr)
	}

	light, lightErr := definition.Resolve(theme.Light)
	if lightErr != nil {
		t.Fatalf("resolve light %s: %v", name, lightErr)
	}

	return themes.Variants{Name: name, Description: definition.Description, Dark: dark, Light: light}
}

func TestList(t *testing.T) {
	t.Parallel()

	entries := themes.Entries([]theme.Entry{
		{Name: "dracula", Description: "Dark purple with vivid accents", Builtin: true},
		{Name: "homelab", Description: "My own colors", Builtin: false},
		{Name: "unifi", Description: "The colors of the UniFi Network console", Builtin: true},
	}, "unifi")

	cases := []struct {
		name    string
		entries []themes.Entry
		width   int
	}{
		{name: "list", entries: entries, width: 0},
		{name: "list-narrow", entries: entries, width: 40},
		{name: "list-empty", entries: nil, width: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := themes.List(tuitest.Theme(), tc.entries, tc.width)
			componenttest.AssertFits(t, rendered, tc.width)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestEntriesMarksCurrent(t *testing.T) {
	t.Parallel()

	entries := themes.Entries([]theme.Entry{{Name: "nord"}, {Name: "unifi"}}, "nord")
	if !entries[0].Current || entries[1].Current {
		t.Errorf("current marks = %v, %v; want true, false", entries[0].Current, entries[1].Current)
	}
}

func TestPreview(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		theme string
		width int
	}{
		{name: "preview-stacked", theme: "unifi", width: 100},
		{name: "preview-side-by-side", theme: "unifi", width: 160},
		{name: "preview-narrow", theme: "nord", width: 48},
		{name: "preview-unknown-width", theme: "dracula", width: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := themes.Preview(variants(t, tc.theme), tc.width)
			componenttest.AssertFits(t, rendered, tc.width)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestShowcaseIsRectangular(t *testing.T) {
	t.Parallel()

	for _, width := range []int{30, 47, 64, 96} {
		rendered := themes.Showcase(variants(t, "unifi").Light, "", width)
		componenttest.AssertRectangular(t, rendered, width)
	}
}

func TestGallery(t *testing.T) {
	t.Parallel()

	entries := (theme.Catalog{}).Entries()
	all := make([]themes.Variants, 0, len(entries))

	for _, entry := range entries {
		all = append(all, variants(t, entry.Name))
	}

	cases := []struct {
		name   string
		scheme theme.Scheme
		width  int
	}{
		{name: "gallery-dark", scheme: theme.Dark, width: 140},
		{name: "gallery-light-narrow", scheme: theme.Light, width: 60},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := themes.Gallery(all, tc.scheme, tc.width)
			componenttest.AssertFits(t, rendered, tc.width)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}
