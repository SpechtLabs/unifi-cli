package dashboard

import (
	"fmt"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/panel"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widgets"
)

// panelOptions is the most options a widget's panel is built from.
const panelOptions = 8

// footerRoom is the number of cells of a panel's bottom border a footer
// and its separator cannot use.
const footerRoom = 5

// suggestionDistance is the largest edit distance at which a mistyped
// widget type is answered with "did you mean".
const suggestionDistance = 3

// Panel draws one configured widget framed in its panel, exactly width
// cells wide and height lines tall. A height of zero or less uses the
// widget's preferred height. An unknown widget type draws a panel that
// explains the mistake instead of failing the dashboard.
func Panel(dashboardTheme theme.Theme, snapshot dashboard.Snapshot, widgetConfig config.Widget, width, height int, focused bool) string {
	implementation, known := widgets.Lookup(widgetConfig.Type)
	if !known {
		return unknownPanel(dashboardTheme, widgetConfig.Type, width, height)
	}

	title := widgetConfig.Title
	if title == "" {
		title = implementation.Title()
	}

	innerWidth := panel.New(dashboardTheme).InnerWidth(width)
	frame := implementation.Frame(dashboardTheme, snapshot, innerWidth, widget.Options(widgetConfig.Options))

	options := make([]panel.Option, 0, panelOptions)
	options = append(options,
		panel.WithTitle(title),
		panel.WithSubtitle(frame.Subtitle),
		panel.WithFooter(frame.Footer),
	)

	if frame.SubtitleTone != "" {
		options = append(options, panel.WithSubtitleTone(frame.SubtitleTone))
	}

	if focused {
		options = append(options, panel.WithTone(theme.TonePrimary))
	}

	shell := panel.New(dashboardTheme, options...)

	if height <= 0 {
		height = implementation.Height(snapshot, innerWidth, widget.Options(widgetConfig.Options)) + frameLines
	}

	innerHeight := shell.InnerHeight(height)
	body := implementation.Render(dashboardTheme, snapshot, innerWidth, innerHeight, widget.Options(widgetConfig.Options))
	options = append(options, panel.WithBody(body))

	// A list cut short by a short screen says how much it hides. The
	// footer is supplied again, which overrides the widget's own.
	hidden := implementation.Height(snapshot, innerWidth, widget.Options(widgetConfig.Options)) - innerHeight
	if implementation.Listing() && hidden > 0 {
		more := fmt.Sprintf("+%d more", hidden)
		if frame.Footer != "" && format.Width(more)+format.Width(frame.Footer)+footerRoom <= innerWidth {
			more += " " + dashboardTheme.Glyphs.Separator + " " + frame.Footer
		}

		options = append(options, panel.WithFooter(more))
	}

	return panel.New(dashboardTheme, options...).Render(width, height)
}

// unknownBody explains a widget type that does not exist.
func unknownBody(dashboardTheme theme.Theme, widgetType string, innerWidth int) string {
	hints := []string{}

	if suggestion := closest(widgetType); suggestion != "" {
		hints = append(hints, fmt.Sprintf("Did you mean %q?", suggestion))
	}

	hints = append(hints,
		"Valid types: "+strings.Join(widgets.Types(), ", ")+".",
		"List them with `unifi dashboard --list-widgets`.")

	return notice.Warning(dashboardTheme, fmt.Sprintf("%q is not a widget type.", widgetType), hints...).Render(innerWidth)
}

// unknownPanel draws the panel shown in place of an unknown widget type.
func unknownPanel(dashboardTheme theme.Theme, widgetType string, width, height int) string {
	title := widgetType
	if title == "" {
		title = "widget"
	}

	body := unknownBody(dashboardTheme, widgetType, panel.New(dashboardTheme).InnerWidth(width))

	return panel.New(dashboardTheme,
		panel.WithTitle(title),
		panel.WithSubtitle("unknown widget"),
		panel.WithSubtitleTone(theme.ToneWarning),
		panel.WithTone(theme.ToneWarning),
		panel.WithBody(body),
	).Render(width, height)
}

// unknownHeight returns the height the unknown-widget panel prefers.
func unknownHeight(widgetType string, width int) int {
	shell := panel.New(theme.Theme{})

	return layout.Height(unknownBody(theme.Default(theme.Dark), widgetType, shell.InnerWidth(width))) + frameLines
}

// closest returns the widget type nearest to a mistyped one, or "" when
// none is close.
func closest(widgetType string) string {
	best, bestDistance := "", suggestionDistance+1

	for _, candidate := range widgets.Types() {
		if distance := editDistance(strings.ToLower(widgetType), candidate); distance < bestDistance {
			best, bestDistance = candidate, distance
		}
	}

	return best
}

// editDistance returns the Levenshtein distance between two words.
func editDistance(left, right string) int {
	previous := make([]int, len(right)+1)
	for column := range previous {
		previous[column] = column
	}

	for row := 1; row <= len(left); row++ {
		current := make([]int, len(right)+1)
		current[0] = row

		for column := 1; column <= len(right); column++ {
			cost := 1
			if left[row-1] == right[column-1] {
				cost = 0
			}

			current[column] = min(previous[column]+1, current[column-1]+1, previous[column-1]+cost)
		}

		previous = current
	}

	return previous[len(right)]
}
