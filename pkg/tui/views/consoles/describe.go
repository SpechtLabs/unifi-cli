package consoles

import (
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Describe renders everything the UI account knows about one console.
func Describe(describeTheme theme.Theme, console api.Console, width int, options Options) string {
	state, stateTone := State(console)

	badges := []string{describeTheme.Title().Render(console.Name), status.Text(describeTheme, state, stateTone)}
	if options.CurrentID != "" && console.ID == options.CurrentID {
		badges = append(badges, status.Text(describeTheme, "current context", theme.TonePrimary))
	}

	seen := format.Placeholder
	if !console.LastSeen.IsZero() {
		seen = format.Timestamp(console.LastSeen, time.UTC) + " (" + format.Since(options.Now, console.LastSeen) + ")"
	}

	sections := []keyvalue.Section{
		{Title: "Console", Pairs: []keyvalue.Pair{
			keyvalue.Item("Name", console.Name),
			keyvalue.Item("Model", console.Model),
			keyvalue.Item("UniFi OS", console.Version),
			keyvalue.Item("ID", console.ID),
		}},
		{Title: "Cloud", Pairs: []keyvalue.Pair{
			keyvalue.Toned("Status", state, stateTone),
			keyvalue.Item("Last seen", seen),
			keyvalue.Item("WAN address", console.IPAddress),
			keyvalue.Item("Access", Access(console)),
		}},
	}

	return layout.Rows(1,
		layout.Flow(width, 2, badges...),
		keyvalue.New(describeTheme, keyvalue.WithSections(sections...)).Render(width),
	)
}
