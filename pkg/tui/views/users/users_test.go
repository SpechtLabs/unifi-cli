package users_test

import (
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/users"
)

func now() time.Time {
	return time.Date(2026, time.March, 14, 20, 30, 0, 0, time.UTC)
}

func admins() []api.Admin {
	return []api.Admin{
		{ID: "b18056bff47ebc25eb71dd53", Name: "admin", Email: "admin@example.net", Role: "admin", SuperAdmin: true, LastLogin: now().Add(-35 * time.Minute)},
		{ID: "89d71b6e7a647373f59b106b", Name: "viewer", Email: "viewer@example.net", Role: "readonly", LastLogin: now().Add(-76 * time.Hour)},
		{ID: "5f0c2d9e1a7b4c3d8e6f0a12", Name: "contractor", Email: "a.very.long.address@contractors.example.net", Role: "site-admin"},
	}
}

func variants() []struct {
	suffix string
	theme  theme.Theme
	width  int
} {
	return []struct {
		suffix string
		theme  theme.Theme
		width  int
	}{
		{suffix: "", theme: tuitest.Theme(), width: 120},
		{suffix: "-narrow", theme: tuitest.Theme(), width: 50},
		{suffix: "-ascii", theme: tuitest.ASCIITheme(), width: 120},
	}
}

func TestList(t *testing.T) {
	t.Parallel()

	for _, variant := range variants() {
		tuitest.Golden(t, "list"+variant.suffix, users.List(variant.theme, admins(), variant.width, users.Options{Now: now()}))
	}

	tuitest.Golden(t, "list-wide", users.List(tuitest.Theme(), admins(), 0, users.Options{Now: now(), Wide: true}))
	tuitest.Golden(t, "list-empty", users.List(tuitest.Theme(), nil, 80, users.Options{Now: now()}))
}

func TestDescribe(t *testing.T) {
	t.Parallel()

	for _, variant := range variants() {
		tuitest.Golden(t, "describe"+variant.suffix, users.Describe(variant.theme, admins()[0], variant.width, users.Options{Now: now()}))
	}

	tuitest.Golden(t, "describe-never", users.Describe(tuitest.Theme(), admins()[2], 40, users.Options{Now: now()}))
}

func TestRoleLabel(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		role string
		want string
	}{
		{name: "admin", role: "admin", want: "Administrator"},
		{name: "readonly", role: "ReadOnly", want: "View only"},
		{name: "custom role is kept", role: "site-admin", want: "site-admin"},
		{name: "unknown", role: "", want: "-"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := users.RoleLabel(tc.role); got != tc.want {
				t.Errorf("RoleLabel(%q) = %q, want %q", tc.role, got, tc.want)
			}
		})
	}
}

// TestASCIIThemeDrawsOnlyASCII guards the ASCII glyph set: the goldens
// rendered with it must not hold a single non-ASCII rune.
func TestASCIIThemeDrawsOnlyASCII(t *testing.T) {
	t.Parallel()

	componenttest.AssertASCIIGoldens(t)
}
