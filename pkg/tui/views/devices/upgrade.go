package devices

import (
	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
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
			table.Toned(format.OrPlaceholder(device.Model), theme.ToneMuted),
			table.Text(format.OrPlaceholder(device.Version)),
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

// UpgradeOutcome is what became of one device of a firmware update run.
type UpgradeOutcome struct {
	// Device is the device as it was before the run.
	Device api.Device

	// Result says what happened, as in "started" or "up to date".
	Result string

	// Tone colors the result.
	Tone theme.Tone

	// Detail explains a failure.
	Detail string
}

// UpgradeResults renders what a firmware update run did, one device per
// row in the order the devices were updated.
func UpgradeResults(upgradeTheme theme.Theme, outcomes []UpgradeOutcome, width int) string {
	rows := make([][]table.Cell, 0, len(outcomes))
	withDetail := false

	for _, outcome := range outcomes {
		withDetail = withDetail || outcome.Detail != ""
	}

	for _, outcome := range outcomes {
		target := outcome.Device.UpgradeVersion
		if target == "" {
			target = format.Placeholder
		}

		cells := []table.Cell{
			table.Text(DisplayName(outcome.Device)),
			table.Toned(format.OrPlaceholder(outcome.Device.Model), theme.ToneMuted),
			table.Text(format.OrPlaceholder(outcome.Device.Version)),
			table.Toned(upgradeTheme.Glyphs.ArrowRight, theme.ToneMuted),
			table.Toned(target, theme.ToneWarning),
			table.Toned(outcome.Result, outcome.Tone),
		}

		if withDetail {
			cells = append(cells, table.Toned(format.OrPlaceholder(outcome.Detail), theme.ToneMuted))
		}

		rows = append(rows, cells)
	}

	columns := []table.Column{
		{Header: "Device", Flex: true, MinWidth: nameWidth},
		{Header: "Model", Flex: true, Priority: priorityModel},
		{Header: "Installed"},
		{Header: ""},
		{Header: "Update"},
		{Header: "Result"},
	}

	if withDetail {
		columns = append(columns, table.Column{Header: "Detail", Flex: true})
	}

	return table.New(upgradeTheme, table.WithColumns(columns...), table.WithRows(rows...)).Render(width)
}
