package ports

import (
	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/panel"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/portgrid"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Overview renders the faceplate of every device that has ports, one titled
// panel per device, all panels equally wide.
func Overview(overviewTheme theme.Theme, devices []api.Device, width int, _ Options) string {
	withPorts := make([]api.Device, 0, len(devices))

	for _, device := range devices {
		if len(device.Ports) > 0 {
			withPorts = append(withPorts, device)
		}
	}

	if len(withPorts) == 0 {
		return notice.Info(overviewTheme, "No device on this site has ports.",
			"List the devices with `unifi devices get`.").Render(width)
	}

	innerWidth := 0
	if width > 0 {
		innerWidth = panel.New(overviewTheme).InnerWidth(width)
	}

	bodies := make([]string, 0, len(withPorts))
	widest := 0

	for _, device := range withPorts {
		body := portgrid.New(overviewTheme, portgrid.WithPorts(gridPorts(device)...)).Render(innerWidth)
		bodies = append(bodies, body)
		widest = max(widest, layout.Width(panel.New(overviewTheme,
			panel.WithTitle(device.Name),
			panel.WithSubtitle(Summarize(device).Line(overviewTheme.Glyphs)),
			panel.WithBody(body),
		).Render(0, 0)))
	}

	if width > 0 {
		widest = min(widest, width)
	}

	panels := make([]string, 0, len(withPorts))

	for index, device := range withPorts {
		panels = append(panels, panel.New(overviewTheme,
			panel.WithTitle(device.Name),
			panel.WithSubtitle(Summarize(device).Line(overviewTheme.Glyphs)),
			panel.WithBody(bodies[index]),
		).Render(widest, 0))
	}

	return layout.Rows(1, panels...)
}
