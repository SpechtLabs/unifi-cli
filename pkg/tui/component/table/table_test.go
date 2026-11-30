package table_test

import (
	"slices"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

func TestRender(t *testing.T) {
	t.Parallel()

	columns := []table.Column{
		{Header: "Name", Flex: true},
		{Header: "IP"},
		{Header: "State"},
		{Header: "Down", Align: table.Right},
	}
	rows := [][]table.Cell{
		{table.Text("Living Room Apple TV"), table.Text("192.168.1.42"), table.Toned("online", theme.ToneSuccess), table.Text("1.2 GB")},
		{table.Text("nas"), table.Text("192.168.1.10"), table.Toned("offline", theme.ToneDanger), table.Text("12 MB")},
		{table.Text("Cedi's MacBook Pro"), table.Text("192.168.20.7"), table.Toned("online", theme.ToneSuccess), table.Text("847.3 GB")},
	}

	// Ranked columns: Down goes first, then IP; Name and State always stay.
	ranked := []table.Column{
		{Header: "Name", Flex: true},
		{Header: "IP", Priority: 2},
		{Header: "State"},
		{Header: "Down", Align: table.Right, Priority: 1},
	}
	rankedOptions := []table.Option{table.WithColumns(ranked...), table.WithRows(rows...)}

	cases := []struct {
		name    string
		width   int
		options []table.Option
	}{
		{name: "default", width: 0, options: []table.Option{table.WithColumns(columns...), table.WithRows(rows...)}},
		{name: "narrow", width: 48, options: []table.Option{table.WithColumns(columns...), table.WithRows(rows...)}},
		{name: "no-header", width: 0, options: []table.Option{table.WithColumns(columns...), table.WithRows(rows...), table.WithoutHeader(true)}},
		{name: "empty", width: 0, options: []table.Option{table.WithColumns(columns...), table.WithEmptyMessage("No clients found.")}},
		{name: "priority-unlimited", width: 0, options: rankedOptions},
		{name: "priority-fits", width: 60, options: rankedOptions},
		{name: "priority-truncates-first", width: 48, options: rankedOptions},
		{name: "priority-drops-lowest", width: 40, options: rankedOptions},
		{name: "priority-drops-two", width: 24, options: rankedOptions},
		{name: "priority-keeps-unranked", width: 10, options: rankedOptions},
		{name: "priority-every-column", width: 24, options: append(slices.Clone(rankedOptions), table.WithEveryColumn(true))},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tuitest.Golden(t, tc.name, table.New(tuitest.Theme(), tc.options...).Render(tc.width))
		})
	}
}
