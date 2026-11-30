package ports

import (
	"cmp"
	"slices"
	"strconv"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/gauge"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// drawCells is the length of the bar that compares the draw of ports.
const drawCells = 12

// PoEBudget renders where the PoE power of a site goes: for every device
// that can supply power, how much it delivers in total and what each port
// draws, the hungriest port first. The bars compare the ports of the whole
// site with each other, so the biggest consumer is found at a glance.
//
// The API reports what is drawn but not how much a device could supply, so
// there is no "of 400 W" here.
func PoEBudget(budgetTheme theme.Theme, devices []api.Device, width int, _ Options) string {
	suppliers := make([]api.Device, 0, len(devices))
	highest := 0.0

	for _, device := range devices {
		if !Summarize(device).PoECapable {
			continue
		}

		suppliers = append(suppliers, device)

		for _, port := range device.Ports {
			if port.PoEActive {
				highest = max(highest, port.PoEWatts)
			}
		}
	}

	if len(suppliers) == 0 {
		return notice.Info(budgetTheme, "No device on this site can supply PoE power.",
			"See every port with `unifi ports get`.").Render(width)
	}

	blocks := make([]string, 0, len(suppliers))
	for _, device := range suppliers {
		blocks = append(blocks, deviceBudget(budgetTheme, device, highest, width))
	}

	return layout.Rows(1, blocks...)
}

// PoEDraws returns the ports of a device that deliver power, the hungriest
// first and by number among equals.
func PoEDraws(device api.Device) []api.Port {
	draws := make([]api.Port, 0, len(device.Ports))

	for _, port := range device.Ports {
		if port.PoEActive {
			draws = append(draws, port)
		}
	}

	slices.SortStableFunc(draws, func(left, right api.Port) int {
		return cmp.Or(cmp.Compare(right.PoEWatts, left.PoEWatts), cmp.Compare(left.Idx, right.Idx))
	})

	return draws
}

// deviceBudget renders the heading and the port draws of one device.
func deviceBudget(budgetTheme theme.Theme, device api.Device, highest float64, width int) string {
	summary := Summarize(device)
	muted := budgetTheme.Style(theme.ToneMuted)

	total := muted.Render("not delivering power")
	if summary.PoEPorts > 0 {
		total = budgetTheme.Style(theme.ToneWarning).Render(Watts(summary.PoEWatts)) +
			muted.Render(" in use across "+format.Plural(summary.PoEPorts, "port", "ports"))
	}

	heading := layout.Flow(width, 2, budgetTheme.Heading().Render(device.Name), total)

	draws := PoEDraws(device)
	if len(draws) == 0 {
		return heading
	}

	rows := make([][]table.Cell, 0, len(draws))

	for _, port := range draws {
		share := 0.0
		if highest > 0 {
			share = port.PoEWatts / highest * 100
		}

		port = NamingUplink(device, port)

		rows = append(rows, []table.Cell{
			table.Toned(strconv.Itoa(port.Idx), theme.ToneMuted),
			table.Text(port.Name),
			table.Toned(gauge.Bar(budgetTheme.Glyphs, share, drawCells), theme.ToneWarning),
			table.Text(Watts(port.PoEWatts)),
			table.Toned(poeModeLabel(port.PoEMode), theme.ToneMuted),
			table.Toned(format.OrPlaceholder(port.ConnectedTo), theme.ToneMuted),
		})
	}

	return layout.Rows(0, heading, table.New(budgetTheme,
		table.WithColumns(
			table.Column{Header: "#", Align: table.Right},
			table.Column{Header: "Name", Flex: true, MinWidth: nameWidth},
			table.Column{Header: "Draw", Priority: priorityRates},
			table.Column{Header: "", Align: table.Right},
			table.Column{Header: "Mode", Priority: priorityProfile},
			table.Column{Header: "Connected to", Flex: true, Priority: priorityConnected},
		),
		table.WithRows(rows...),
	).Render(width))
}
