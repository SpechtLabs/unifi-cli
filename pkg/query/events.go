package query

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/filter"
)

// hoursPerDay converts the day unit of ParseSince.
const hoursPerDay = 24

// EventCategories lists the event categories as users write them.
func EventCategories() []string {
	return []string{
		string(api.CategoryDevice), string(api.CategoryClient), string(api.CategorySecurity),
		string(api.CategoryAdmin), string(api.CategoryUpdate), string(api.CategorySystem),
	}
}

// ParseEventCategory reads an event category. The empty value selects every
// category.
func ParseEventCategory(value string) (api.EventCategory, humane.Error) {
	wanted := strings.ToLower(strings.TrimSpace(value))
	if wanted == "" || wanted == "all" {
		return api.CategoryAll, nil
	}

	for _, category := range EventCategories() {
		if category == wanted {
			return api.EventCategory(category), nil
		}
	}

	return api.CategoryAll, humane.New(fmt.Sprintf("%q is not an event category.", value),
		fmt.Sprintf("Use one of: %s.", strings.Join(EventCategories(), ", ")))
}

// EventSeverities lists the event severities from least to most severe.
func EventSeverities() []string {
	return []string{string(api.SeverityInfo), string(api.SeverityWarning), string(api.SeverityCritical)}
}

// ParseEventSeverity reads an event severity. The empty value is returned
// as is and means "any".
func ParseEventSeverity(value string) (api.EventSeverity, humane.Error) {
	wanted := strings.ToLower(strings.TrimSpace(value))
	if wanted == "" {
		return "", nil
	}

	for _, severity := range EventSeverities() {
		if severity == wanted {
			return api.EventSeverity(severity), nil
		}
	}

	return "", humane.New(fmt.Sprintf("%q is not an event severity.", value),
		fmt.Sprintf("Use one of: %s.", strings.Join(EventSeverities(), ", ")))
}

// severityRank orders severities; unknown ones rank with info.
func severityRank(severity api.EventSeverity) int {
	switch severity {
	case api.SeverityCritical:
		return 2
	case api.SeverityWarning:
		return 1
	case api.SeverityInfo:
		return 0
	}

	return 0
}

// EventsAtLeast keeps the events that are at least as severe as minimum. An
// empty minimum keeps all.
func EventsAtLeast(events []api.Event, minimum api.EventSeverity) []api.Event {
	if minimum == "" {
		return events
	}

	kept := make([]api.Event, 0, len(events))

	for _, event := range events {
		if severityRank(event.Severity) >= severityRank(minimum) {
			kept = append(kept, event)
		}
	}

	return kept
}

// EventFields lists the field names an event filter may use.
func EventFields() []string {
	return fieldsOf(api.Event{})
}

// FilterEvents keeps the events matching a filter expression. An empty
// expression keeps all.
func FilterEvents(events []api.Event, expression string) ([]api.Event, humane.Error) {
	if strings.TrimSpace(expression) == "" {
		return events, nil
	}

	parsed, parseErr := parseFilterFor(expression, EventFields(), "unifi events get", "category=device,subject=\"Core Switch\"", api.Event{})
	if parseErr != nil {
		return nil, parseErr
	}

	kept := make([]api.Event, 0, len(events))

	for _, event := range events {
		record, recordErr := filter.Record(event)
		if recordErr != nil {
			return nil, recordErr
		}

		if parsed.Match(record) {
			kept = append(kept, event)
		}
	}

	return kept, nil
}

// ParseSince reads the start of a time window: a duration counted back from
// now ("30m", "2h", "7d", "1d12h") or an absolute RFC 3339 timestamp or
// date ("2026-03-01T08:00:00Z", "2026-03-01"). The empty value returns the
// zero time, which means "no limit".
func ParseSince(now time.Time, value string) (time.Time, humane.Error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return time.Time{}, nil
	}

	if age, isDuration := parseAge(trimmed); isDuration {
		return now.Add(-age), nil
	}

	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04", time.DateOnly} {
		if moment, parseErr := time.ParseInLocation(layout, trimmed, now.Location()); parseErr == nil {
			return moment, nil
		}
	}

	return time.Time{}, humane.New(fmt.Sprintf("%q is neither a duration nor a point in time.", value),
		"Give a duration to look back, such as `30m`, `2h` or `7d`.",
		"Or give a timestamp such as `2026-03-01T08:00:00Z` or a date such as `2026-03-01`.")
}

// parseAge parses a positive duration that may use the day unit, as in "7d"
// or "1d12h".
func parseAge(value string) (time.Duration, bool) {
	rest := strings.ToLower(value)
	total := time.Duration(0)

	if days, remainder, hasDays := strings.Cut(rest, "d"); hasDays {
		count, countErr := strconv.ParseFloat(days, 64)
		if countErr != nil || count < 0 {
			return 0, false
		}

		total = time.Duration(count * hoursPerDay * float64(time.Hour))
		rest = remainder
	}

	if rest != "" {
		parsed, parseErr := time.ParseDuration(rest)
		if parseErr != nil || parsed < 0 {
			return 0, false
		}

		total += parsed
	}

	return total, true
}
