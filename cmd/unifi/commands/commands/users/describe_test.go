package users_test

import (
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

func TestDescribe(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     []string
		wantCode int
		wants    []string
	}{
		{
			name:  "owner",
			args:  []string{"users", "describe", "admin"},
			wants: []string{"admin", "super admin", "Account", "Email admin@example.net", "Access", "Role Owner", "Super admin yes", "(35m ago)"},
		},
		{
			name:  "view-only administrator by e-mail",
			args:  []string{"users", "describe", "viewer@example.net"},
			wants: []string{"viewer", "Role View only", "Super admin no", "(3d ago)"},
		},
		{
			name:     "missing argument",
			args:     []string{"users", "describe"},
			wantCode: 1,
			wants:    []string{"`unifi users describe` takes one argument: <user>."},
		},
		{
			name:     "unknown administrator",
			args:     []string{"users", "describe", "nobody"},
			wantCode: 1,
			wants:    []string{`No administrator matches "nobody".`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			expect(t, run(t, clitest.New(t), tc.args...), tc.wantCode, tc.wants...)
		})
	}
}

func TestDescribeStructured(t *testing.T) {
	t.Parallel()

	var admin api.Admin

	decode(t, run(t, clitest.New(t), "users", "describe", "admin", "-o", "json"), &admin)

	if admin.Name != "admin" || admin.Role != "owner" || !admin.SuperAdmin {
		t.Errorf("admin = %+v", admin)
	}
}
