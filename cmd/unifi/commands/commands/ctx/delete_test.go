package ctx_test

import (
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

func TestDelete(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		args         []string
		wantCode     int
		wantNames    []string
		wantAccounts []string
		wantSecrets  map[string]bool
		wantCurrent  string
		wantStdout   []string
		wantStderr   []string
	}{
		{
			name:         "a context whose account is shared keeps the account and its key",
			args:         []string{"delete", "lake", "--yes"},
			wantNames:    []string{"cloud", "home"},
			wantAccounts: []string{"local", "demo"},
			wantSecrets:  map[string]bool{"local": true, "demo": true},
			wantCurrent:  "home",
			wantStdout:   []string{`Deleted the context "lake".`},
		},
		{
			name:         "the last context of an account takes the account and its key along",
			args:         []string{"rm", "cloud", "-y"},
			wantNames:    []string{"home", "lake"},
			wantAccounts: []string{"local"},
			wantSecrets:  map[string]bool{"local": true, "demo": false},
			wantCurrent:  "home",
			wantStdout:   []string{`Deleted the context "cloud".`, `Removed the API key of the account "demo" from the credential store.`},
		},
		{
			name:         "deleting the current context leaves none selected",
			args:         []string{"delete", "home", "--yes"},
			wantNames:    []string{"cloud", "lake"},
			wantAccounts: []string{"local", "demo"},
			wantSecrets:  map[string]bool{"local": true, "demo": true},
			wantStdout:   []string{"No context is selected now", "unifi ctx use"},
		},
		{
			name:         "without --yes and without a terminal nothing is deleted",
			args:         []string{"delete", "lake"},
			wantCode:     1,
			wantNames:    []string{"cloud", "home", "lake"},
			wantAccounts: []string{"local", "demo"},
			wantSecrets:  map[string]bool{"local": true, "demo": true},
			wantCurrent:  "home",
			wantStderr:   []string{"needs confirmation", "--yes"},
		},
		{
			name:         "an unknown context",
			args:         []string{"delete", "attic", "--yes"},
			wantCode:     1,
			wantNames:    []string{"cloud", "home", "lake"},
			wantAccounts: []string{"local", "demo"},
			wantSecrets:  map[string]bool{"local": true, "demo": true},
			wantCurrent:  "home",
			wantStderr:   []string{`Context "attic" does not exist.`},
		},
		{
			name:         "the context must be named",
			args:         []string{"delete", "--yes"},
			wantCode:     1,
			wantNames:    []string{"cloud", "home", "lake"},
			wantAccounts: []string{"local", "demo"},
			wantSecrets:  map[string]bool{"local": true, "demo": true},
			wantCurrent:  "home",
			wantStderr:   []string{"takes one argument: <context>"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)

			result := run(t, env, tc.args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d; stderr:\n%s", result.Code, tc.wantCode, result.Stderr)
			}

			file := stored(t, env)
			if got := strings.Join(file.ContextNames(), ","); got != strings.Join(tc.wantNames, ",") {
				t.Errorf("contexts = %s, want %v", got, tc.wantNames)
			}

			accounts := make([]string, 0, len(file.Accounts))
			for _, account := range file.Accounts {
				accounts = append(accounts, account.Name)
			}

			if strings.Join(accounts, ",") != strings.Join(tc.wantAccounts, ",") {
				t.Errorf("accounts = %v, want %v", accounts, tc.wantAccounts)
			}

			for account, want := range tc.wantSecrets {
				_, getErr := env.Credentials.Get(t.Context(), account)
				if got := getErr == nil; got != want {
					t.Errorf("secret of %q stored = %t, want %t", account, got, want)
				}
			}

			if file.CurrentContext != tc.wantCurrent {
				t.Errorf("current context = %q, want %q", file.CurrentContext, tc.wantCurrent)
			}

			assertContains(t, result.Stdout, tc.wantStdout...)
			assertContains(t, result.Stderr, tc.wantStderr...)
		})
	}
}
