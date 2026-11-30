package contexts_test

import (
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/contexts"
)

func sampleFile() config.File {
	file := config.Default()
	file.CurrentContext = "home"
	file.SetAccount(config.Account{Name: "ui", Type: config.AccountCloud, Email: "me@example.com"})
	file.SetAccount(config.Account{Name: "lab", Type: config.AccountLocal})
	file.SetController(config.Controller{Name: "dream-machine", ConsoleID: "70A7419783ED0000000006797F060000000006C2A6E4000000006205E0B1:1380092679"})
	file.SetController(config.Controller{Name: "lab", Address: "https://192.168.1.1", InsecureSkipTLSVerify: true})
	file.SetContext(config.Context{Name: "home", Account: "ui", Controller: "dream-machine", Site: "Default"})
	file.SetContext(config.Context{Name: "lab", Account: "lab", Controller: "lab"})
	file.SetContext(config.Context{Name: "broken", Account: "gone", Controller: "lab", Site: "Attic"})

	return file
}

func TestEntries(t *testing.T) {
	t.Parallel()

	entries := contexts.Entries(sampleFile())

	want := []contexts.Entry{
		{Name: "broken", Account: "gone", Controller: "lab", Site: "Attic", Target: "https://192.168.1.1"},
		{Name: "home", Current: true, Account: "ui", Type: config.AccountCloud, Controller: "dream-machine", Site: "Default", Target: "70A7419783ED0000000006797F060000000006C2A6E4000000006205E0B1:1380092679"},
		{Name: "lab", Account: "lab", Type: config.AccountLocal, Controller: "lab", Target: "https://192.168.1.1"},
	}

	if len(entries) != len(want) {
		t.Fatalf("got %d entries, want %d", len(entries), len(want))
	}

	for index, entry := range want {
		if entries[index] != entry {
			t.Errorf("entry %d = %+v, want %+v", index, entries[index], entry)
		}
	}
}

func TestListGoldens(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		entries []contexts.Entry
		width   int
	}{
		{name: "list", theme: tuitest.Theme(), entries: contexts.Entries(sampleFile()), width: 100},
		{name: "list_narrow", theme: tuitest.Theme(), entries: contexts.Entries(sampleFile()), width: 48},
		{name: "list_ascii", theme: tuitest.ASCIITheme(), entries: contexts.Entries(sampleFile())},
		{name: "list_empty", theme: tuitest.Theme(), width: 100},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := contexts.List(tc.theme, tc.entries, tc.width)
			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)
			tuitest.Golden(t, tc.name, rendered)

			// The wide list adds where each controller is. Its table may be
			// wider than a narrow terminal, like every wide list.
			wide := contexts.WideList(tc.theme, tc.entries, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, wide)
			tuitest.Golden(t, tc.name+"_wide", wide)
		})
	}
}

func TestDescribeGoldens(t *testing.T) {
	t.Parallel()

	file := sampleFile()
	cloudAccount, _ := file.Account("ui")
	cloudController, _ := file.Controller("dream-machine")
	localAccount, _ := file.Account("lab")
	localController, _ := file.Controller("lab")

	now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	nextYear, lastMonth := now.AddDate(1, 0, 0), now.AddDate(0, -1, 0)

	cases := []struct {
		name   string
		detail contexts.Detail
		width  int
	}{
		{
			name: "describe_cloud_reachable", width: 100,
			detail: contexts.Detail{
				Name: "home", Current: true, Site: "Default", Account: cloudAccount, Controller: cloudController, CredentialStore: "keyring",
				Check: &contexts.Check{Reachable: true, Version: "9.4.19", Sites: []string{"Default", "Lake House"}},
			},
		},
		{
			name: "describe_cloud_own_certificate", width: 100,
			detail: contexts.Detail{
				Name: "demo", Site: "Default", Account: cloudAccount, CredentialStore: "keyring",
				Controller: config.Controller{Name: "demo", ConsoleID: "demo-console-home", CloudAddress: "https://localhost:8443/cloud", CAFile: "/etc/unifi/demo.pem"},
			},
		},
		{
			name: "describe_cloud_unverified", width: 100,
			detail: contexts.Detail{
				Name: "demo", Site: "Default", Account: cloudAccount, CredentialStore: "keyring",
				Controller: config.Controller{Name: "demo", ConsoleID: "demo-console-home", CloudAddress: "https://localhost:8443/cloud", InsecureSkipTLSVerify: true},
			},
		},
		{
			name: "describe_key_created_by_sign_in", width: 100,
			detail: contexts.Detail{
				Name: "home", Site: "Default", Controller: cloudController, CredentialStore: "keyring", Now: now,
				Account: config.Account{Name: "ui", Type: config.AccountCloud, Email: "me@example.com", KeyID: "key-1", KeyName: "unifi-cli (laptop)", CreatedBySSO: true, KeyExpiresAt: &nextYear},
			},
		},
		{
			name: "describe_key_expired", width: 100,
			detail: contexts.Detail{
				Name: "home", Site: "Default", Controller: cloudController, CredentialStore: "keyring", Now: now,
				Account: config.Account{Name: "ui", Type: config.AccountCloud, KeyID: "key-1", KeyName: "unifi-cli (laptop)", CreatedBySSO: true, KeyExpiresAt: &lastMonth},
			},
		},
		{
			name: "describe_key_without_expiry", width: 100,
			detail: contexts.Detail{
				Name: "home", Site: "Default", Controller: cloudController, CredentialStore: "file", Now: now,
				Account: config.Account{Name: "ui", Type: config.AccountCloud, KeyID: "key-1", KeyName: "unifi-cli", CreatedBySSO: true},
			},
		},
		{
			name: "describe_local_offline", width: 100,
			detail: contexts.Detail{Name: "lab", Account: localAccount, Controller: localController, CredentialStore: "file"},
		},
		{
			name: "describe_unreachable", width: 72,
			detail: contexts.Detail{
				Name: "lab", Account: localAccount, Controller: localController,
				Check: &contexts.Check{
					Problem: "The controller at \"https://192.168.1.1/proxy/network\" did not answer in time.",
					Advice: []string{
						"Check that the controller is powered on and reachable from this machine, for example with `ping`.",
						"Connect to the VPN if the controller is only reachable inside your network.",
					},
					Causes: []string{"Get \"https://192.168.1.1/proxy/network/integration/v1/info\": context deadline exceeded"},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := contexts.Describe(tuitest.Theme(), tc.detail, tc.width)
			componenttest.AssertFits(t, rendered, tc.width)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}
