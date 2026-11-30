package plan

import (
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Outcome is what applying did on one site.
type Outcome struct {
	// Site is the site the steps ran against.
	Site api.Site

	// Results holds one result per step of the site's plan.
	Results []manifest.Result
}

// Results draws the outcome of applying: one block per site with one line
// per object that was created, updated, deleted or rejected, the reason and
// advice under every rejected one, and a closing summary.
func Results(resultsTheme theme.Theme, outcomes []Outcome, width int, options Options) string {
	blocks := make([]string, 0, len(outcomes)+1)
	total := manifest.Summary{}

	for _, outcome := range outcomes {
		total = total.Add(manifest.Summarize(outcome.Results))
	}

	for _, outcome := range outcomes {
		// With nothing changed anywhere, the closing line says it all.
		if total.Changed() > 0 || total.Failed > 0 || options.Unchanged {
			blocks = append(blocks, siteResults(resultsTheme, outcome, width, options))
		}
	}

	blocks = append(blocks, styledLines(resultsTheme, resultTone(total), wrapped(ResultSummary(total), "", 0, width)))

	return format.Clamp(strings.Join(blocks, "\n\n"), width, resultsTheme.Glyphs.Ellipsis)
}

// siteResults draws the results of one site.
func siteResults(resultsTheme theme.Theme, outcome Outcome, width int, options Options) string {
	lines := []string{siteHeading(resultsTheme, outcome.Site)}
	shown := []manifest.Result{}
	verbWidth := 0

	for _, result := range outcome.Results {
		if result.Error == nil && result.Step.Action == manifest.ActionUnchanged && !options.Unchanged {
			continue
		}

		shown = append(shown, result)
		verbWidth = max(verbWidth, len(resultVerb(result))+verbGap)
	}

	for _, result := range shown {
		lines = append(lines, resultLines(resultsTheme, result, verbWidth, width)...)
	}

	if len(lines) == 1 {
		lines = append(lines, indent+resultsTheme.Style(theme.ToneMuted).Render("nothing to change"))
	}

	return strings.Join(lines, "\n")
}

// resultVerb words the outcome of one step.
func resultVerb(result manifest.Result) string {
	if result.Error != nil {
		return "failed"
	}

	return pastTense(result.Step.Action)
}

// resultLines draws one result, with the failure below a rejected object.
func resultLines(resultsTheme theme.Theme, result manifest.Result, verbWidth, width int) []string {
	verb := resultVerb(result)

	switch {
	case result.Error != nil:
		failed := result.Step
		failed.Action = manifest.ActionUpdate // drawn in full, not receded like an unchanged object

		line := indent + actionLine(resultsTheme, action{mark: resultsTheme.Glyphs.Cross, verb: verb, tone: theme.ToneDanger, width: verbWidth}, failed) +
			resultsTheme.Style(theme.ToneMuted).Render("  ("+string(result.Step.Action)+")")

		return append([]string{line}, failureLines(resultsTheme, result.Error, width)...)
	case result.Step.Action == manifest.ActionUnchanged:
		return []string{indent + actionLine(resultsTheme, action{mark: resultsTheme.Glyphs.DotEmpty, verb: verb, tone: theme.ToneMuted, width: verbWidth, receded: true}, result.Step)}
	}

	return []string{indent + actionLine(resultsTheme, action{mark: resultsTheme.Glyphs.Check, verb: verb, tone: theme.ToneSuccess, width: verbWidth}, result.Step)}
}

// failureLines draws why a step failed and what to do about it.
func failureLines(resultsTheme theme.Theme, failure humane.Error, width int) []string {
	danger := resultsTheme.Style(theme.ToneDanger)
	muted := resultsTheme.Style(theme.ToneMuted)
	bullet := resultsTheme.Glyphs.Bullet + " "

	lines := []string{}

	for _, line := range wrapped(failure.Error(), fieldMargin, 0, width) {
		lines = append(lines, danger.Render(line))
	}

	if cause := failure.Cause(); cause != nil && cause.Error() != failure.Error() {
		for _, line := range wrapped("Caused by: "+firstLine(cause.Error()), fieldMargin, len(indent), width) {
			lines = append(lines, muted.Render(line))
		}
	}

	for _, advice := range failure.Advice() {
		for _, line := range wrapped(bullet+advice, fieldMargin, format.Width(bullet), width) {
			lines = append(lines, muted.Render(line))
		}
	}

	return lines
}

// firstLine returns the first line of a text.
func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")

	return line
}

// pastTense words a completed action.
func pastTense(action manifest.Action) string {
	switch action {
	case manifest.ActionCreate:
		return "created"
	case manifest.ActionUpdate:
		return "updated"
	case manifest.ActionDelete:
		return "deleted"
	case manifest.ActionUnchanged:
	}

	return "unchanged"
}

// ResultSummary words what applying did, for example
// "3 created, 1 updated, 12 unchanged".
func ResultSummary(summary manifest.Summary) string {
	if summary.Changed() == 0 && summary.Failed == 0 {
		return "Nothing to change: " + countOf(summary.Unchanged, "object") + " unchanged."
	}

	parts := []string{}
	parts = appendCount(parts, summary.Created, "created")
	parts = appendCount(parts, summary.Updated, "updated")
	parts = appendCount(parts, summary.Deleted, "deleted")
	parts = appendCount(parts, summary.Unchanged, "unchanged")
	parts = appendCount(parts, summary.Failed, "failed")

	return strings.Join(parts, ", ")
}

// resultTone colors the summary by the worst outcome.
func resultTone(summary manifest.Summary) theme.Tone {
	switch {
	case summary.Failed > 0:
		return theme.ToneDanger
	case summary.Changed() == 0:
		return theme.ToneMuted
	}

	return theme.ToneSuccess
}
