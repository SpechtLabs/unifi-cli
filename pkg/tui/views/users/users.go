// Package users renders the controller's administrators: the list shown by
// `unifi users get` and the detail view shown by `unifi users describe`.
//
//	users.go     the list and the shared labels
//	describe.go  the detail view
package users

import (
	"strings"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// The widths below which a flexible column is left out instead of being
// truncated further.
const (
	nameWidth  = 16
	emailWidth = 18
)

// Options tunes the administrator views.
type Options struct {
	// Wide adds the columns of --output wide.
	Wide bool

	// Now is the current time, for relative times; its location is the one
	// absolute times are shown in.
	Now time.Time
}

// The priorities of the columns a narrow terminal leaves out, lowest first.
const (
	priorityID = iota + 1
	priorityTimestamp
	priorityEmail
)

// List renders administrators as a table at a width; see Table.
func List(listTheme theme.Theme, admins []api.Admin, width int, options Options) string {
	return Table(listTheme, admins, options).Render(width)
}

// Table returns the administrator table. Rendered at the width of a terminal
// it leaves out the columns that do not fit: the ID and the login timestamp
// of the wide form first, then the e-mail address. Rendered without a width
// it shows every column in full.
func Table(listTheme theme.Theme, admins []api.Admin, options Options) table.Table {
	columns := []table.Column{
		{Header: "Name", Flex: true, MinWidth: nameWidth},
		{Header: "Email", Flex: true, MinWidth: emailWidth, Priority: priorityEmail},
		{Header: "Role"},
		{Header: "Super admin"},
		{Header: "Last login", Align: table.Right},
	}

	if options.Wide {
		columns = append(columns,
			table.Column{Header: "Last login at", Priority: priorityTimestamp},
			table.Column{Header: "ID", Priority: priorityID},
		)
	}

	rows := make([][]table.Cell, 0, len(admins))

	for _, admin := range admins {
		cells := []table.Cell{
			table.Text(admin.Name),
			table.Toned(format.OrPlaceholder(admin.Email), theme.ToneMuted),
			table.Toned(RoleLabel(admin.Role), RoleTone(admin)),
			superAdminCell(admin),
			table.Toned(format.Since(options.Now, admin.LastLogin), theme.ToneMuted),
		}

		if options.Wide {
			cells = append(cells,
				table.Toned(format.Timestamp(admin.LastLogin, options.Now.Location()), theme.ToneMuted),
				table.Toned(format.OrPlaceholder(admin.ID), theme.ToneSubtle),
			)
		}

		rows = append(rows, cells)
	}

	return table.New(listTheme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage("No administrators match."),
	)
}

// RoleLabel names a role the way the UniFi console does.
func RoleLabel(role string) string {
	switch strings.ToLower(role) {
	case "admin":
		return "Administrator"
	case "owner":
		return "Owner"
	case "super_admin", "superadmin":
		return "Super admin"
	case "custom":
		return "Custom role"
	case "readonly":
		return "View only"
	case "":
		return format.Placeholder
	}

	return role
}

// RoleTone colors a role by how much it may change.
func RoleTone(admin api.Admin) theme.Tone {
	if strings.EqualFold(admin.Role, "readonly") {
		return theme.ToneMuted
	}

	return theme.ToneText
}

// superAdminCell marks the owners of the controller.
func superAdminCell(admin api.Admin) table.Cell {
	if admin.SuperAdmin {
		return table.Toned("yes", theme.TonePrimary)
	}

	return table.Toned("no", theme.ToneSubtle)
}
