package clients_test

import (
	"strings"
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
		rejects  []string
	}{
		{
			name:    "a wired client names its switch port",
			args:    []string{"clients", "describe", "NAS"},
			wants:   []string{"NAS ● Online", "Type wired", "Switch Core Switch", "Port NAS (#26)", "Connected 41d ago", "Downloaded 1.8 TB"},
			rejects: []string{"WIRED"},
		},
		{
			name:    "a wireless client shows its band the way the list does",
			args:    []string{"clients", "describe", "iPad Air"},
			wants:   []string{"Type WiFi 5 GHz", "Access point AP Living Room", "Band 5 GHz", "Signal"},
			rejects: []string{"WIRELESS", "5GHz"},
		},
		{
			name:    "a blocked client was not connected never",
			args:    []string{"clients", "describe", "Unknown ESP Device"},
			wants:   []string{"Blocked", "Type blocked"},
			rejects: []string{"never"},
		},
		{
			name:     "unknown client",
			args:     []string{"clients", "describe", "toaster"},
			wantCode: 1,
			wants:    []string{`No client matches "toaster".`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := run(t, clitest.New(t), tc.args...)
			expect(t, result, tc.wantCode, tc.wants...)

			for _, reject := range tc.rejects {
				if strings.Contains(result.Stdout, reject) {
					t.Errorf("the output holds %q, which it should not:\n%s", reject, result.Stdout)
				}
			}
		})
	}
}

func TestDescribeStructuredKeepsTheAPIForm(t *testing.T) {
	t.Parallel()

	var client api.Client

	decode(t, run(t, clitest.New(t), "clients", "describe", "NAS", "-o", "json"), &client)

	// Labels such as "wired" are for people; machines get the API's values.
	if client.Type != api.ClientWired || client.UplinkPortIdx != 26 {
		t.Errorf("client = type %q on port %d, want WIRED on port 26", client.Type, client.UplinkPortIdx)
	}
}
