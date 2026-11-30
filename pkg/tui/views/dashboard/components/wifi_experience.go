package components

import (
	"fmt"
	"strconv"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/barchart"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// wifiExperience shows how the wireless clients' experience scores are
// distributed.
type wifiExperience struct{}

// experienceBuckets is the number of grades the scores are sorted into.
const experienceBuckets = 4

func (wifiExperience) Type() string { return "wifi-experience" }

func (wifiExperience) Sources() []dashboard.Part { return []dashboard.Part{dashboard.PartClients} }

func (wifiExperience) Title() string              { return "WiFi Experience" }
func (wifiExperience) Settings() []widget.Setting { return nil }
func (wifiExperience) Grows() bool                { return false }
func (wifiExperience) Listing() bool              { return false }

func (wifiExperience) Description() string {
	return "Distribution of the wireless clients' experience scores: excellent, good, fair, poor"
}

func (wifiExperience) Height(_ dashboard.Snapshot, _ int, _ widget.Options) int {
	return experienceBuckets
}

func (wifiExperience) Frame(_ theme.Theme, snapshot dashboard.Snapshot, _ int, _ widget.Options) widget.Frame {
	scores := wirelessScores(snapshot.Clients)
	if len(scores) == 0 {
		return widget.Frame{}
	}

	average := mean(scores)

	return widget.Frame{
		Subtitle:     fmt.Sprintf("avg %.0f%%", average),
		SubtitleTone: experienceTone(average),
		Footer:       plural(len(scores), "wireless client", "wireless clients"),
	}
}

func (wifiExperience) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, _ int, _ widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartClients); failed != "" {
		return failed
	}

	scores := wirelessScores(snapshot.Clients)
	if len(scores) == 0 {
		return hint(widgetTheme, width, "No wireless client reports an experience score.")
	}

	excellent, good, fair, poor := 0, 0, 0, 0

	for _, score := range scores {
		switch {
		case score >= experienceExcellent:
			excellent++
		case score >= experienceGood:
			good++
		case score >= experienceFair:
			fair++
		default:
			poor++
		}
	}

	bar := func(label string, count int, tone theme.Tone) barchart.Bar {
		return barchart.Bar{Label: label, Value: float64(count), Text: strconv.Itoa(count), Tone: tone}
	}

	return barchart.New(widgetTheme,
		barchart.WithBars(
			bar(fmt.Sprintf("Excellent %d+", experienceExcellent), excellent, theme.ToneSuccess),
			bar(fmt.Sprintf("Good %d+", experienceGood), good, theme.ToneInfo),
			bar(fmt.Sprintf("Fair %d+", experienceFair), fair, theme.ToneWarning),
			bar("Poor", poor, theme.ToneDanger),
		),
		barchart.WithMax(float64(len(scores))),
	).Render(width)
}

// wirelessScores returns the experience scores of the wireless clients that
// report one.
func wirelessScores(connected []api.Client) []float64 {
	scores := make([]float64, 0, len(connected))

	for _, client := range connected {
		if client.Type == api.ClientWireless && client.Experience > 0 {
			scores = append(scores, float64(client.Experience))
		}
	}

	return scores
}
