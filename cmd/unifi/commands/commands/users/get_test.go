package users_test

import (
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

func TestGet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     []string
		wantCode int
		wants    []string
	}{
		{
			name:  "lists the administrators",
			args:  []string{"users", "get"},
			wants: []string{"NAME", "EMAIL", "ROLE", "SUPER ADMIN", "LAST LOGIN", "admin admin@example.net Owner yes 35m ago", "viewer viewer@example.net View only no"},
		},
		{
			name:  "wide adds the id and the absolute time",
			args:  []string{"users", "get", "-o", "wide"},
			wants: []string{"LAST LOGIN AT", "ID", "2026-"},
		},
		{
			name:  "one by e-mail address",
			args:  []string{"admins", "ls", "viewer@example.net"},
			wants: []string{"viewer", "View only"},
		},
		{
			name:     "unknown administrator",
			args:     []string{"users", "get", "nobody"},
			wantCode: 1,
			wants:    []string{`No administrator matches "nobody".`, "login name, e-mail address or ID", "unifi users get"},
		},
		{
			name:     "writing verbs do not exist",
			args:     []string{"users", "delete", "viewer"},
			wantCode: 1,
			wants:    []string{`"delete" is not a command of ` + "`unifi users`"},
		},
		{
			name:     "too many arguments",
			args:     []string{"user", "get", "a", "b"},
			wantCode: 1,
			wants:    []string{"`unifi users get` takes at most one argument: <user>."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			expect(t, run(t, clitest.New(t), tc.args...), tc.wantCode, tc.wants...)
		})
	}
}

func TestGetStructured(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	var admins []api.Admin

	decode(t, run(t, env, "users", "get", "-o", "json"), &admins)

	if len(admins) != 2 || admins[0].Name != "admin" || !admins[0].SuperAdmin || admins[1].Role != "readonly" {
		t.Fatalf("admins = %+v", admins)
	}

	var one api.Admin

	decode(t, run(t, env, "users", "get", "viewer", "-o", "json"), &one)

	if one.Email != "viewer@example.net" || one.LastLogin.IsZero() {
		t.Errorf("admin = %+v", one)
	}

	expect(t, run(t, env, "users", "get", "-o", "yaml"), 0, "name: admin", "superAdmin: true")
}
