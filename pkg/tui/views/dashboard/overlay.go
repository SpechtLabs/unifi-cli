package dashboard

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/panel"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// overlayMargin is the number of cells an overlay keeps free at each side
// of the screen.
const overlayMargin = 2

// overlay draws the open overlay, if any, centered over the body.
func (model Model) overlay(current theme.Theme, body string, width, height int) string {
	box := ""

	switch {
	case model.help:
		box = model.helpBox(current, width)
	case model.siteMenu:
		box = model.siteBox(current, width)
	default:
		return body
	}

	// A blank margin around the box clears what lies beneath, so its
	// border never touches the border of a panel behind it.
	box = cleared(box, width, height)

	x := max(0, (width-layout.Width(box))/2)
	y := max(0, (height-layout.Height(box))/2)

	composed := lipgloss.NewCompositor(
		lipgloss.NewLayer(body),
		lipgloss.NewLayer(box).X(x).Y(y).Z(1),
	).Render()

	return layout.Box(composed, width, height)
}

// The blank margin an overlay keeps around its box, in cells and lines.
const (
	overlayClearX = 2
	overlayClearY = 1
)

// cleared surrounds an overlay's box with a blank margin, as far as the
// screen has room for it.
func cleared(box string, width, height int) string {
	boxWidth, boxHeight := layout.Width(box), layout.Height(box)
	marginX := max(0, min(overlayClearX, (width-boxWidth)/2))
	marginY := max(0, min(overlayClearY, (height-boxHeight)/2))

	lines := strings.Split(layout.Box(box, boxWidth, boxHeight), "\n")
	side := strings.Repeat(" ", marginX)
	blank := strings.Repeat(" ", boxWidth+2*marginX)

	padded := make([]string, 0, len(lines)+2*marginY)

	for range marginY {
		padded = append(padded, blank)
	}

	for _, line := range lines {
		padded = append(padded, side+line+side)
	}

	for range marginY {
		padded = append(padded, blank)
	}

	return strings.Join(padded, "\n")
}

// helpBox draws the help overlay: every key and what it does.
func (model Model) helpBox(current theme.Theme, width int) string {
	pairs := make([]keyvalue.Pair, 0, len(helpKeys))
	for _, entry := range helpKeys {
		pairs = append(pairs, keyvalue.Item(entry.keys, entry.action))
	}

	body := keyvalue.New(current, keyvalue.WithPairs(pairs...)).Render(max(1, width-2*overlayMargin-4))

	return panel.New(current,
		panel.WithTitle("Keys"),
		panel.WithSubtitle("any key closes"),
		panel.WithTone(theme.TonePrimary),
		panel.WithBody(body),
		panel.WithVerticalPadding(1),
		panel.WithPadding(2),
	).Render(0, 0)
}

// siteBox draws the site switcher: the controller's sites with a cursor.
func (model Model) siteBox(current theme.Theme, width int) string {
	lines := make([]string, 0, len(model.options.sites))

	for index, site := range model.options.sites {
		marker, style := "  ", current.Style(theme.ToneText)
		if index == model.siteCursor {
			marker, style = current.Glyphs.ArrowRight+" ", current.Strong().Foreground(current.Colors.Primary)
		}

		suffix := ""
		if sameSite(site, model.site) {
			suffix = current.Style(theme.ToneMuted).Render("  current")
		}

		lines = append(lines, style.Render(marker+site.Name)+suffix)
	}

	return panel.New(current,
		panel.WithTitle("Switch site"),
		panel.WithSubtitle("enter selects"),
		panel.WithTone(theme.TonePrimary),
		panel.WithBody(strings.Join(lines, "\n")),
		panel.WithVerticalPadding(1),
		panel.WithPadding(2),
	).Render(min(max(1, width-2*overlayMargin), max(siteMenuWidth, layout.Width(strings.Join(lines, "\n"))+8)), 0)
}

// siteMenuWidth is the least width of the site switcher.
const siteMenuWidth = 36

// sameSite reports whether two sites are the same.
func sameSite(left, right api.Site) bool {
	return left.ID == right.ID && left.Name == right.Name
}

// openSiteMenu opens the site switcher when the controller has several
// sites, with the cursor on the current one.
func (model Model) openSiteMenu() Model {
	if len(model.options.sites) < 2 {
		return model
	}

	model.siteMenu, model.siteCursor = true, 0

	for index, site := range model.options.sites {
		if sameSite(site, model.site) {
			model.siteCursor = index
		}
	}

	return model
}

// siteMenuKey handles a key while the site switcher is open.
func (model Model) siteMenuKey(pressed string) (Model, tea.Cmd) {
	count := len(model.options.sites)

	switch pressed {
	case keyEscape, "s":
		model.siteMenu = false
	case keyDown, "j", keyTab:
		model.siteCursor = (model.siteCursor + 1) % count
	case "up", "k", "shift+tab":
		model.siteCursor = (model.siteCursor - 1 + count) % count
	case keyEnter:
		model.siteMenu = false

		selected := model.options.sites[model.siteCursor]
		if sameSite(selected, model.site) {
			return model, nil
		}

		model.site = selected
		model.snapshot = dashboard.Skeleton(model.options.contextName, selected)
		model.cachedAt, model.resumeAt = time.Time{}, time.Time{}
		model.backoff.Reset()
		model.version++
		model.failure, model.loading, model.zoom = "", true, false
		model.history.Reset()

		return model, tea.Batch(model.lookup(), model.load())
	}

	return model, nil
}
