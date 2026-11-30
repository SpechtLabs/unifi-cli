package table_test

import (
	"slices"
	"strings"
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

func TestHiddenCountsTheColumnsLeftOut(t *testing.T) {
	t.Parallel()

	columns := []table.Column{
		{Header: "Name", Flex: true, MinWidth: 12},
		{Header: "State"},
		{Header: "Address", Priority: 3},
		{Header: "Model", Priority: 2},
		{Header: "MAC", Priority: 1},
		{Header: "ID", Priority: 1},
	}
	row := []table.Cell{
		table.Text("Living Room Apple TV"), table.Text("online"), table.Text("192.168.1.42"),
		table.Text("Apple TV 4K"), table.Text("aa:bb:cc:dd:ee:ff"), table.Text("5f0c2d9e1a7b4c3d8e6f0a12"),
	}

	cases := []struct {
		name    string
		width   int
		options []table.Option
		want    int
	}{
		{name: "no width", width: 0, want: 0},
		{name: "wide enough", width: 200, want: 0},
		{name: "the lowest priority goes together", width: 70, want: 2},
		{name: "what fits after that stays", width: 50, want: 2},
		{name: "then the next", width: 34, want: 3},
		{name: "then the last that may go", width: 30, want: 4},
		{name: "columns that have to stay are never counted", width: 5, want: 4},
		{name: "every column kept on request", width: 50, options: []table.Option{table.WithEveryColumn(true)}, want: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			built := table.New(tuitest.Theme(), append([]table.Option{table.WithColumns(columns...), table.WithRows(row)}, tc.options...)...)

			if got := built.Hidden(tc.width); got != tc.want {
				t.Errorf("Hidden(%d) = %d, want %d", tc.width, got, tc.want)
			}

			// Hidden and Render agree on what is left.
			header := firstLine(tuitest.Strip(built.Render(tc.width)))
			if shown := len(strings.Fields(header)); shown != len(columns)-tc.want {
				t.Errorf("Render(%d) shows %d columns, Hidden says %d of %d are left out: %s", tc.width, shown, tc.want, len(columns), header)
			}
		})
	}

	empty := table.New(tuitest.Theme(), table.WithColumns(columns...), table.WithEmptyMessage("Nothing."))
	if got := empty.Hidden(10); got != 0 {
		t.Errorf("an empty table hides %d columns, want none", got)
	}
}

func TestMinWidthKeepsAFlexibleColumnReadable(t *testing.T) {
	t.Parallel()

	built := table.New(tuitest.Theme(),
		table.WithColumns(
			table.Column{Header: "Name", Flex: true, MinWidth: 18},
			table.Column{Header: "Uplink", Flex: true, MinWidth: 16, Priority: 1},
		),
		table.WithRows([]table.Cell{table.Text("Living Room Apple TV 4K"), table.Text("Core Switch port 26")}),
	)

	rendered := tuitest.Strip(built.Render(30))
	if strings.Contains(rendered, "UPLINK") {
		t.Errorf("the droppable column stayed although the name had to shrink below its minimum:\n%s", rendered)
	}

	if !strings.Contains(rendered, "Living Room Apple TV 4K") {
		t.Errorf("the name was shortened although it fits once the other column is gone:\n%s", rendered)
	}
}

func TestWholeColumnsAreCutOnlyWhenNothingCanBeLeftOut(t *testing.T) {
	t.Parallel()

	built := table.New(tuitest.Theme(),
		table.WithColumns(
			table.Column{Header: "Name", Flex: true, MinWidth: table.Whole},
			table.Column{Header: "State"},
			table.Column{Header: "MAC", Priority: 1},
		),
		table.WithRows([]table.Cell{table.Text("Living Room Apple TV 4K"), table.Text("online"), table.Text("aa:bb:cc:dd:ee:ff")}),
	)

	// Too narrow for everything: the droppable column goes, the name stays
	// whole.
	fits := tuitest.Strip(built.Render(40))
	if strings.Contains(fits, "MAC") || !strings.Contains(fits, "Living Room Apple TV 4K") {
		t.Errorf("at 40 columns the MAC should go and the name stay whole:\n%s", fits)
	}

	// Too narrow even for what has to stay: now, and only now, the name is
	// shortened, and the table fits.
	tight := tuitest.Strip(built.Render(20))
	if strings.Contains(tight, "Living Room Apple TV 4K") || !strings.Contains(tight, "online") {
		t.Errorf("at 20 columns the name should be shortened and the state kept:\n%s", tight)
	}

	for line := range strings.SplitSeq(tight, "\n") {
		if len([]rune(line)) > 20 {
			t.Errorf("a line is wider than 20 columns: %q", line)
		}
	}
}

// firstLine returns the first line of a rendering: the header of a table.
func firstLine(rendered string) string {
	line, _, _ := strings.Cut(rendered, "\n")

	return line
}
