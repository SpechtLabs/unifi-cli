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

// timestampLayout is how absolute times are written.
const timestampLayout = "2006-01-02 15:04"

// emailWidth is the narrowest terminal on which the table has an e-mail
// column.
const emailWidth = 64

// Options tunes the administrator views.
type Options struct {
	// Wide adds the columns of --output wide.
	Wide bool

	// Now is the current time, for relative times; its location is the one
	// absolute times are shown in.
	Now time.Time
}

// List renders administrators as a table.
func List(listTheme theme.Theme, admins []api.Admin, width int, options Options) string {
	withEmail := width <= 0 || width >= emailWidth

	columns := []table.Column{{Header: "Name", Flex: true}}
	if withEmail {
		columns = append(columns, table.Column{Header: "Email", Flex: true})
	}

	columns = append(columns,
		table.Column{Header: "Role"},
		table.Column{Header: "Super admin"},
		table.Column{Header: "Last login", Align: table.Right},
	)

	// The wide form shows everything in full, however wide that gets.
	if options.Wide {
		columns = append(columns, table.Column{Header: "Last login at"}, table.Column{Header: "ID"})
		width = 0
	}

	rows := make([][]table.Cell, 0, len(admins))

	for _, admin := range admins {
		cells := []table.Cell{table.Text(admin.Name)}
		if withEmail {
			cells = append(cells, table.Toned(orPlaceholder(admin.Email), theme.ToneMuted))
		}

		cells = append(cells,
			table.Toned(RoleLabel(admin.Role), RoleTone(admin)),
			superAdminCell(admin),
			table.Toned(format.Since(options.Now, admin.LastLogin), theme.ToneMuted),
		)

		if options.Wide {
			cells = append(cells,
				table.Toned(timestamp(admin.LastLogin, options.Now), theme.ToneMuted),
				table.Toned(orPlaceholder(admin.ID), theme.ToneSubtle),
			)
		}

		rows = append(rows, cells)
	}

	return table.New(listTheme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage("No administrators match."),
	).Render(width)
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

// timestamp writes an absolute time in the location of now.
func timestamp(moment, now time.Time) string {
	if moment.IsZero() {
		return "never"
	}

	return moment.In(now.Location()).Format(timestampLayout)
}

// orPlaceholder returns the placeholder for an empty value.
func orPlaceholder(value string) string {
	if value == "" {
		return format.Placeholder
	}

	return value
}
