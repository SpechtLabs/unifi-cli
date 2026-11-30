package users

import (
	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Describe renders everything known about one administrator.
func Describe(describeTheme theme.Theme, admin api.Admin, width int, options Options) string {
	blocks := []string{describeTheme.Title().Render(admin.Name)}

	if admin.SuperAdmin {
		blocks = append(blocks, describeTheme.Style(theme.TonePrimary).Render("super admin"))
	}

	lastLogin := "never"
	if !admin.LastLogin.IsZero() {
		lastLogin = format.Timestamp(admin.LastLogin, options.Now.Location()) + " (" + format.Since(options.Now, admin.LastLogin) + ")"
	}

	sections := []keyvalue.Section{
		{Title: "Account", Pairs: []keyvalue.Pair{
			keyvalue.Item("Name", admin.Name),
			keyvalue.Item("Email", admin.Email),
			keyvalue.Item("ID", admin.ID),
		}},
		{Title: "Access", Pairs: []keyvalue.Pair{
			keyvalue.Toned("Role", RoleLabel(admin.Role), RoleTone(admin)),
			keyvalue.Item("Super admin", format.Bool(admin.SuperAdmin)),
			keyvalue.Item("Last login", lastLogin),
		}},
	}

	return layout.Rows(1,
		layout.Flow(width, 2, blocks...),
		keyvalue.New(describeTheme, keyvalue.WithSections(sections...), keyvalue.WithWrap(true)).Render(width),
	)
}
