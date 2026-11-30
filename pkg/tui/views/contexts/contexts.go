// Package contexts renders the contexts of the configuration: the list shown
// by `unifi ctx get` and the detail view shown by `unifi ctx describe`.
//
//	contexts.go  the entry type and the list
//	describe.go  the detail view with the connectivity check
package contexts

import (
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Entry is one context with what it resolves to.
type Entry struct {
	// Name is the context's name.
	Name string `json:"name" yaml:"name"`

	// Current reports whether commands use the context by default.
	Current bool `json:"current" yaml:"current"`

	// Account names the account the context authenticates with.
	Account string `json:"account" yaml:"account"`

	// Type is the account's type, empty when the account is missing.
	Type config.AccountType `json:"type" yaml:"type"`

	// Controller names the controller the context talks to.
	Controller string `json:"controller" yaml:"controller"`

	// Site is the context's default site, empty when the controller's
	// default applies.
	Site string `json:"site" yaml:"site"`

	// Target is where the controller is: its address for a local account,
	// the console's identifier for a cloud account.
	Target string `json:"target" yaml:"target"`
}

// Entries lists the contexts of a configuration in name order.
func Entries(file config.File) []Entry {
	names := file.ContextNames()
	entries := make([]Entry, 0, len(names))

	for _, name := range names {
		context, _ := file.Context(name)
		entries = append(entries, EntryOf(context, file))
	}

	return entries
}

// EntryOf describes one context of a configuration.
func EntryOf(context config.Context, file config.File) Entry {
	account, _ := file.Account(context.Account)
	controller, _ := file.Controller(context.Controller)

	target := controller.Address
	if target == "" {
		target = controller.ConsoleID
	}

	return Entry{
		Name:       context.Name,
		Current:    context.Name == file.CurrentContext,
		Account:    context.Account,
		Type:       account.Type,
		Controller: context.Controller,
		Site:       context.Site,
		Target:     target,
	}
}

// List renders contexts as a table. The current context is marked and
// highlighted.
func List(listTheme theme.Theme, entries []Entry, width int) string {
	return list(listTheme, entries, width, false)
}

// WideList is List with the column of --output wide: where each controller
// is, by address or console.
func WideList(listTheme theme.Theme, entries []Entry, width int) string {
	return list(listTheme, entries, width, true)
}

// list renders the table of List and WideList.
func list(listTheme theme.Theme, entries []Entry, width int, wide bool) string {
	rows := make([][]table.Cell, 0, len(entries))

	for _, entry := range entries {
		marker, nameTone := "", theme.ToneText
		if entry.Current {
			marker, nameTone = listTheme.Glyphs.ArrowRight, theme.TonePrimary
		}

		cells := []table.Cell{
			table.Toned(marker, theme.TonePrimary),
			table.Toned(entry.Name, nameTone),
			table.Text(format.OrPlaceholder(entry.Account)),
			typeCell(entry.Type),
			table.Text(format.OrPlaceholder(entry.Controller)),
			table.Toned(format.OrPlaceholder(entry.Site), theme.ToneMuted),
		}

		if wide {
			cells = append(cells, table.Toned(format.OrPlaceholder(entry.Target), theme.ToneMuted))
		}

		rows = append(rows, cells)
	}

	columns := []table.Column{
		{Header: ""},
		{Header: "Name", Flex: true},
		{Header: "Account", Flex: true},
		{Header: "Type"},
		{Header: "Controller", Flex: true},
		{Header: "Site", Flex: true},
	}

	if wide {
		columns = append(columns, table.Column{Header: "Address or console", Flex: true})
	}

	return table.New(listTheme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage("No contexts yet. Sign in with `unifi login` to create the first one."),
	).Render(width)
}

// typeCell renders an account type; a missing account is a problem.
func typeCell(accountType config.AccountType) table.Cell {
	switch accountType {
	case config.AccountCloud:
		return table.Toned(string(accountType), theme.ToneSecondary)
	case config.AccountLocal:
		return table.Toned(string(accountType), theme.TonePrimary)
	}

	return table.Toned("missing", theme.ToneDanger)
}
