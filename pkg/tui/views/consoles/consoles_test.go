package consoles_test

import (
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/consoles"
)

func now() time.Time {
	return time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
}

func sample() []api.Console {
	return []api.Console{
		{
			ID: "console-home", Name: "Dream Machine Pro Max", Model: "UDM Pro Max", Version: "4.2.12",
			IPAddress: "203.0.113.10", Online: true, Owner: true, LastSeen: now().Add(-42 * time.Second),
		},
		{
			ID: "console-lake", Name: "Lake House Gateway", Model: "Cloud Gateway Ultra", Version: "4.1.9",
			IPAddress: "198.51.100.24", Online: false, Owner: false, LastSeen: now().Add(-3 * 24 * time.Hour),
		},
		{ID: "console-new", Name: "Unadopted", Online: false},
	}
}

func TestListGoldens(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		consoles []api.Console
		width    int
		options  consoles.Options
	}{
		{name: "list", consoles: sample(), width: 110, options: consoles.Options{Now: now(), CurrentID: "console-home"}},
		{name: "list_wide", consoles: sample(), width: 130, options: consoles.Options{Now: now(), Wide: true}},
		{name: "list_narrow", consoles: sample(), width: 76, options: consoles.Options{Now: now(), CurrentID: "console-lake"}},
		{name: "list_empty", width: 110, options: consoles.Options{Now: now()}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := consoles.List(tuitest.Theme(), tc.consoles, tc.width, tc.options)
			componenttest.AssertFits(t, rendered, tc.width)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestDescribeGoldens(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		console api.Console
		options consoles.Options
	}{
		{name: "describe_online_current", console: sample()[0], options: consoles.Options{Now: now(), CurrentID: "console-home"}},
		{name: "describe_offline", console: sample()[1], options: consoles.Options{Now: now()}},
		{name: "describe_sparse", console: sample()[2], options: consoles.Options{Now: now()}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := consoles.Describe(tuitest.Theme(), tc.console, 90, tc.options)
			componenttest.AssertFits(t, rendered, 90)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}
