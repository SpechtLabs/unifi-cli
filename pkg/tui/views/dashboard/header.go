package dashboard

import (
	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/header"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// clockLayout is how the header shows the time of the last refresh.
const clockLayout = "15:04:05"

// HeaderNote is a note shown in the header in place of the refresh time.
type HeaderNote struct {
	// Text is the note, such as "cached 2m ago · refreshing". Empty keeps
	// the refresh time.
	Text string

	// Tone colors the note. The zero value renders it muted.
	Tone theme.Tone
}

// Header draws the header line: the product, the context and the site, and
// at the right the refresh time, the controller version and the alerts.
func Header(dashboardTheme theme.Theme, snapshot dashboard.Snapshot, width int) string {
	return HeaderNoted(dashboardTheme, snapshot, width, HeaderNote{})
}

// HeaderNoted draws the header with a note in place of the refresh time,
// such as "cached 2m ago · refreshing" while cached data is shown.
func HeaderNoted(dashboardTheme theme.Theme, snapshot dashboard.Snapshot, width int, note HeaderNote) string {
	return header.New(dashboardTheme,
		header.WithContext(snapshot.Context),
		header.WithSite(snapshot.Site.Name),
		header.WithItems(headerItems(dashboardTheme, snapshot, note)...),
		header.WithFill(true),
	).Render(width)
}

// headerItems returns the status items, least important first: when the
// header is narrow the front ones are dropped.
func headerItems(dashboardTheme theme.Theme, snapshot dashboard.Snapshot, note HeaderNote) []header.Item {
	items := []header.Item{}

	switch {
	case note.Text != "":
		items = append(items, header.Item{Text: note.Text, Tone: note.Tone})
	case snapshot.Empty():
		return append(items, header.Item{Text: "connecting" + dashboardTheme.Glyphs.Dots(), Tone: theme.ToneMuted})
	default:
		items = append(items, header.Item{Text: "updated " + snapshot.FetchedAt.Format(clockLayout)})
	}

	if snapshot.Controller.ApplicationVersion != "" {
		items = append(items, header.Item{Text: "v" + snapshot.Controller.ApplicationVersion})
	}

	if snapshot.Loading(dashboard.PartDevices) {
		return items
	}

	offline, pending, updates := 0, 0, 0

	for _, device := range snapshot.Devices {
		switch device.State {
		case api.DeviceOffline:
			offline++
		case api.DevicePendingAdoption:
			pending++
		case api.DeviceOnline, api.DeviceUpdating, api.DeviceAdopting, api.DeviceUnknown:
		}

		if device.Upgradable {
			updates++
		}
	}

	if pending > 0 {
		items = append(items, header.Item{Text: plural(pending, "pending"), Tone: theme.ToneInfo})
	}

	if updates > 0 {
		items = append(items, header.Item{Text: plural(updates, "update", "updates"), Tone: theme.ToneWarning})
	}

	if offline > 0 {
		return append(items, header.Item{Text: status.Glyph(dashboardTheme.Glyphs, theme.ToneDanger) + " " + plural(offline, "offline"), Tone: theme.ToneDanger})
	}

	if snapshot.Failed(dashboard.PartDevices) != "" {
		return append(items, header.Item{Text: status.Glyph(dashboardTheme.Glyphs, theme.ToneWarning) + " Degraded", Tone: theme.ToneWarning})
	}

	return append(items, header.Item{Text: status.Glyph(dashboardTheme.Glyphs, theme.ToneSuccess) + " All online", Tone: theme.ToneSuccess})
}

// plural formats a count with its noun; forms holds the singular and,
// optionally, the plural.
func plural(count int, forms ...string) string {
	noun := forms[0]
	if count != 1 && len(forms) > 1 {
		noun = forms[1]
	}

	return itoa(count) + " " + noun
}
