package keyvalue_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// device returns the pairs and sections of a described device.
func device() []keyvalue.Option {
	return []keyvalue.Option{
		keyvalue.WithPairs(
			keyvalue.Item("Name", "USW Pro 24 PoE"),
			keyvalue.Toned("State", "online", theme.ToneSuccess),
			keyvalue.Item("MAC", "f0:9f:c2:aa:bb:cc"),
		),
		keyvalue.WithSections(
			keyvalue.Section{Title: "Network", Pairs: []keyvalue.Pair{
				keyvalue.Item("IP address", "192.168.1.2"),
				keyvalue.Item("Uplink", "Dream Machine Pro, port 9, 10 GbE"),
				keyvalue.Item("VLAN", ""),
			}},
			keyvalue.Section{Title: "Firmware", Pairs: []keyvalue.Pair{
				keyvalue.Item("Version", "7.1.26"),
				keyvalue.Toned("Update", "7.2.0 available, released with security fixes for the management plane", theme.ToneWarning),
			}},
			keyvalue.Section{Title: "Empty section"},
		),
	}
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		theme   theme.Theme
		width   int
		options []keyvalue.Option
	}{
		{name: "default", theme: tuitest.Theme(), width: 0, options: device()},
		{name: "narrow", theme: tuitest.Theme(), width: 40, options: device()},
		{name: "wrapped", theme: tuitest.Theme(), width: 40, options: append(device(), keyvalue.WithWrap(true))},
		{name: "label-width", theme: tuitest.Theme(), width: 0, options: []keyvalue.Option{
			keyvalue.WithPairs(keyvalue.Item("Name", "nas"), keyvalue.Item("IP", "192.168.1.10")), keyvalue.WithLabelWidth(12),
		}},
		{name: "multi-line", theme: tuitest.Theme(), width: 0, options: []keyvalue.Option{
			keyvalue.WithPairs(keyvalue.Item("DNS", "1.1.1.1\n9.9.9.9"), keyvalue.Item("Gateway", "192.168.1.1")),
		}},
		{name: "wide-unicode", theme: tuitest.Theme(), width: 30, options: []keyvalue.Option{
			keyvalue.WithPairs(keyvalue.Item("名前", "東京オフィスのアクセスポイント一号機"), keyvalue.Item("状態", "良好")),
		}},
		{name: "empty", theme: tuitest.Theme(), width: 40, options: nil},
		{name: "ascii", theme: tuitest.ASCIITheme(), width: 40, options: device()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := keyvalue.New(tc.theme, tc.options...).Render(tc.width)

			componenttest.AssertFits(t, rendered, tc.width)
			componenttest.AssertGlyphs(t, tc.theme, rendered)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	t.Parallel()

	for _, width := range componenttest.Widths() {
		for _, wrap := range []bool{false, true} {
			rendered := keyvalue.New(tuitest.Theme(), append(device(), keyvalue.WithWrap(wrap))...).Render(width)

			componenttest.AssertFits(t, rendered, width)
		}
	}
}
