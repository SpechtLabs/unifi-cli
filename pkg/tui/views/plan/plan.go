// Package plan renders what `unifi diff` and `unifi apply` are about to do
// and what they did: the plan as a diff, the per-object results, and the
// field changes `set` and `edit` report.
//
//	plan.go     the plan as a diff
//	results.go  the outcome of applying
//	changes.go  field changes and value formatting
package plan

import (
	"strconv"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// indent is the indentation of one nesting level.
const indent = "  "

// verbGap is the number of spaces between the action and the object.
const verbGap = 2

// fieldMargin indents what belongs to a step: its fields and its failure.
const fieldMargin = indent + indent + indent

// Options tunes the rendering of a plan.
type Options struct {
	// Fields lists the fields of objects that will be created, the way a
	// diff shows added lines.
	Fields bool

	// Unchanged lists the objects that already match, too.
	Unchanged bool
}

// Render draws plans as a diff: one block per site, one line per object that
// changes, the differing fields below it, and a closing summary.
func Render(planTheme theme.Theme, plans []manifest.Plan, width int, options Options) string {
	blocks := make([]string, 0, len(plans)+1)
	total := manifest.Summary{}

	for _, plan := range plans {
		total = total.Add(plan.Summary())
	}

	for _, plan := range plans {
		// With nothing to do anywhere, the closing line says it all: a
		// block per site would only say it a second time.
		if total.Changed() > 0 || options.Unchanged {
			blocks = append(blocks, sitePlan(planTheme, plan, width, options))
		}
	}

	blocks = append(blocks, styledLines(planTheme, summaryTone(total), wrapped(Summary(total), "", 0, width)))

	return format.Clamp(strings.Join(blocks, "\n\n"), width, planTheme.Glyphs.Ellipsis)
}

// sitePlan draws the steps of one site.
func sitePlan(planTheme theme.Theme, plan manifest.Plan, width int, options Options) string {
	lines := []string{siteHeading(planTheme, plan.Site)}
	verbWidth := len(manifest.ActionCreate) + verbGap

	if options.Unchanged && plan.Count(manifest.ActionUnchanged) > 0 {
		verbWidth = len(manifest.ActionUnchanged) + verbGap
	}

	for _, step := range plan.Steps {
		if step.Action == manifest.ActionUnchanged && !options.Unchanged {
			continue
		}

		lines = append(lines, stepLines(planTheme, step, options, verbWidth, width)...)
	}

	if len(lines) == 1 {
		lines = append(lines, indent+planTheme.Style(theme.ToneMuted).Render(
			"in sync, "+countOf(plan.Count(manifest.ActionUnchanged), "object")+" unchanged"))
	}

	return strings.Join(lines, "\n")
}

// siteHeading draws the line that names a site.
func siteHeading(planTheme theme.Theme, site api.Site) string {
	return planTheme.Style(theme.ToneMuted).Render("Site ") + planTheme.Heading().Render(site.Name)
}

// stepLines draws one step and the fields below it.
func stepLines(planTheme theme.Theme, step manifest.Step, options Options, verbWidth, width int) []string {
	mark, tone := actionMark(planTheme, step.Action)

	lines := []string{indent + actionLine(planTheme, action{mark: mark, verb: string(step.Action), tone: tone, width: verbWidth}, step)}

	switch step.Action {
	case manifest.ActionUpdate:
		for _, change := range step.Changes {
			lines = append(lines, changeLines(planTheme, change, fieldMargin, width)...)
		}
	case manifest.ActionCreate:
		if options.Fields {
			lines = append(lines, createdFields(planTheme, step, width)...)
		}
	case manifest.ActionDelete, manifest.ActionUnchanged:
	}

	return lines
}

// action is how one line of a plan or a result is marked.
type action struct {
	// mark is the leading symbol.
	mark string

	// verb words what happens or happened.
	verb string

	// tone colors the mark and the verb.
	tone theme.Tone

	// width is the width of the verb column.
	width int

	// receded draws the whole line muted, for objects nothing happens to.
	receded bool
}

// actionLine draws `<mark> <verb>  <Kind> "<name>"`.
func actionLine(planTheme theme.Theme, action action, step manifest.Step) string {
	style := planTheme.Style(action.tone)
	name := strconv.Quote(step.Name)
	lead := action.mark + " " + format.PadRight(action.verb, action.width)

	if action.receded || step.Action == manifest.ActionUnchanged {
		return style.Render(lead + string(step.Kind) + " " + name)
	}

	return style.Bold(true).Render(lead) +
		planTheme.Style(theme.ToneMuted).Render(string(step.Kind)+" ") +
		planTheme.Strong().Render(name)
}

// createdFields lists the fields of an object that will be created.
func createdFields(planTheme theme.Theme, step manifest.Step, width int) []string {
	added := step.Changes
	if len(added) == 0 {
		added = manifest.Compare(nil, withoutName(step))
	}
	lines := make([]string, 0, len(added))

	for _, change := range added {
		lines = append(lines, changeLines(planTheme, change, fieldMargin, width)...)
	}

	return lines
}

// withoutName returns a step's spec without the field that repeats the name.
func withoutName(step manifest.Step) map[string]any {
	spec := make(map[string]any, len(step.Manifest.Spec))

	// A plan is shown, never sent: its secrets are redacted.
	for key, value := range manifest.Redact(step.Manifest.Spec) {
		if key != step.Descriptor.NameField {
			spec[key] = value
		}
	}

	return spec
}

// actionMark returns the diff mark and the tone of an action.
func actionMark(planTheme theme.Theme, action manifest.Action) (string, theme.Tone) {
	switch action {
	case manifest.ActionCreate:
		return "+", theme.ToneSuccess
	case manifest.ActionUpdate:
		return "~", theme.ToneWarning
	case manifest.ActionDelete:
		return "-", theme.ToneDanger
	case manifest.ActionUnchanged:
	}

	return planTheme.Glyphs.DotEmpty, theme.ToneMuted
}

// Summary words what a plan would do, for example
// "1 to create, 2 to update, 12 unchanged".
func Summary(summary manifest.Summary) string {
	if summary.Changed() == 0 {
		return "No differences: " + countOf(summary.Unchanged, "object") + " in sync."
	}

	parts := []string{}
	parts = appendCount(parts, summary.Created, "to create")
	parts = appendCount(parts, summary.Updated, "to update")
	parts = appendCount(parts, summary.Deleted, "to delete")
	parts = appendCount(parts, summary.Unchanged, "unchanged")

	return strings.Join(parts, ", ")
}

// summaryTone is muted for a plan without changes and plain otherwise.
func summaryTone(summary manifest.Summary) theme.Tone {
	if summary.Changed() == 0 {
		return theme.ToneMuted
	}

	return theme.ToneText
}

// appendCount adds "<count> <label>" to parts when count is positive.
func appendCount(parts []string, count int, label string) []string {
	if count <= 0 {
		return parts
	}

	return append(parts, strconv.Itoa(count)+" "+label)
}

// countOf words a count with its noun, as in "1 object" and "3 objects".
func countOf(count int, noun string) string {
	return format.Plural(count, noun, noun+"s")
}

// styledLines renders lines in a tone and joins them.
func styledLines(linesTheme theme.Theme, tone theme.Tone, lines []string) string {
	style := linesTheme.Style(tone)
	styled := make([]string, 0, len(lines))

	for _, line := range lines {
		styled = append(styled, style.Render(line))
	}

	return strings.Join(styled, "\n")
}
