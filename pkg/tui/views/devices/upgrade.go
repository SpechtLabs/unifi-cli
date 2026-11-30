package devices

import (
	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Upgrades renders the devices a firmware update is about to touch: what
// each runs now and what it will run afterwards.
func Upgrades(upgradeTheme theme.Theme, devices []api.Device, width int) string {
	rows := make([][]table.Cell, 0, len(devices))

	for _, device := range devices {
		target := device.UpgradeVersion
		if target == "" {
			target = "latest"
		}

		rows = append(rows, []table.Cell{
			table.Text(DisplayName(device)),
			table.Toned(orPlaceholder(device.Model), theme.ToneMuted),
			table.Text(orPlaceholder(device.Version)),
			table.Toned(upgradeTheme.Glyphs.ArrowRight, theme.ToneMuted),
			table.Toned(target, theme.ToneWarning),
		})
	}

	return table.New(upgradeTheme,
		table.WithColumns(
			table.Column{Header: "Device", Flex: true},
			table.Column{Header: "Model", Flex: true},
			table.Column{Header: "Installed"},
			table.Column{Header: ""},
			table.Column{Header: "Update"},
		),
		table.WithRows(rows...),
		table.WithEmptyMessage("Every device runs its latest firmware."),
	).Render(width)
}
