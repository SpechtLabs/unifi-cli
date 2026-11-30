package query_test

import (
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/query"
)

func TestParseSince(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.March, 14, 20, 30, 0, 0, time.UTC)

	cases := []struct {
		name    string
		value   string
		want    time.Time
		wantErr bool
	}{
		{name: "empty means no limit", value: "", want: time.Time{}},
		{name: "minutes", value: "30m", want: now.Add(-30 * time.Minute)},
		{name: "hours", value: "2h", want: now.Add(-2 * time.Hour)},
		{name: "days", value: "7d", want: now.Add(-7 * 24 * time.Hour)},
		{name: "days and hours", value: "1d12h", want: now.Add(-36 * time.Hour)},
		{name: "upper case", value: "2H", want: now.Add(-2 * time.Hour)},
		{name: "rfc 3339", value: "2026-03-01T08:00:00Z", want: time.Date(2026, time.March, 1, 8, 0, 0, 0, time.UTC)},
		{name: "rfc 3339 with offset", value: "2026-03-01T08:00:00+01:00", want: time.Date(2026, time.March, 1, 7, 0, 0, 0, time.UTC)},
		{name: "date", value: "2026-03-01", want: time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)},
		{name: "date and time", value: "2026-03-01 08:15", want: time.Date(2026, time.March, 1, 8, 15, 0, 0, time.UTC)},
		{name: "word", value: "yesterday", wantErr: true},
		{name: "negative duration", value: "-2h", wantErr: true},
		{name: "bare number", value: "15", wantErr: true},
		{name: "bare unit", value: "d", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, parseErr := query.ParseSince(now, tc.value)
			if tc.wantErr {
				if parseErr == nil {
					t.Fatalf("ParseSince(%q) = %s, want an error", tc.value, got)
				}

				if len(parseErr.Advice()) == 0 {
					t.Errorf("the error carries no advice")
				}

				return
			}

			if parseErr != nil {
				t.Fatalf("ParseSince(%q) failed: %v", tc.value, parseErr)
			}

			if !got.Equal(tc.want) {
				t.Errorf("ParseSince(%q) = %s, want %s", tc.value, got, tc.want)
			}
		})
	}
}

func events() []api.Event {
	return []api.Event{
		{ID: "1", Category: api.CategoryClient, Severity: api.SeverityInfo, Message: "iPad connected.", Subject: "iPad"},
		{ID: "2", Category: api.CategoryDevice, Severity: api.SeverityWarning, Message: "Port 1 stopped supplying PoE.", Subject: "Garage Switch"},
		{ID: "3", Category: api.CategorySecurity, Severity: api.SeverityCritical, Message: "Blocked a scan.", Subject: "Gateway"},
		{ID: "4", Category: api.CategoryAdmin, Severity: "", Message: "admin signed in.", Actor: "admin"},
	}
}

func TestEventsAtLeast(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		minimum api.EventSeverity
		want    int
	}{
		{name: "any", minimum: "", want: 4},
		{name: "info keeps unranked events too", minimum: api.SeverityInfo, want: 4},
		{name: "warning", minimum: api.SeverityWarning, want: 2},
		{name: "critical", minimum: api.SeverityCritical, want: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := len(query.EventsAtLeast(events(), tc.minimum)); got != tc.want {
				t.Errorf("EventsAtLeast(%q) kept %d events, want %d", tc.minimum, got, tc.want)
			}
		})
	}
}

func TestFilterEvents(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		expression string
		want       int
		wantErr    bool
	}{
		{name: "empty keeps all", expression: " ", want: 4},
		{name: "field", expression: `category == "device"`, want: 1},
		{name: "quoted value", expression: `subject == "Garage Switch"`, want: 1},
		{name: "text", expression: `actor contains "admin"`, want: 1},
		{name: "unknown field", expression: `flavor == "red"`, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			kept, filterErr := query.FilterEvents(events(), tc.expression)
			if tc.wantErr {
				if filterErr == nil {
					t.Fatalf("FilterEvents(%q) kept %d events, want an error", tc.expression, len(kept))
				}

				return
			}

			if filterErr != nil {
				t.Fatalf("FilterEvents(%q) failed: %v", tc.expression, filterErr)
			}

			if len(kept) != tc.want {
				t.Errorf("FilterEvents(%q) kept %d events, want %d", tc.expression, len(kept), tc.want)
			}
		})
	}
}

func TestParseEventCategoryAndSeverity(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		category     string
		severity     string
		wantCategory api.EventCategory
		wantSeverity api.EventSeverity
		wantErr      bool
	}{
		{name: "empty selects everything", wantCategory: api.CategoryAll},
		{name: "all", category: "all", wantCategory: api.CategoryAll},
		{name: "known values ignoring case", category: "Security", severity: "WARNING", wantCategory: api.CategorySecurity, wantSeverity: api.SeverityWarning},
		{name: "unknown category", category: "weather", wantErr: true},
		{name: "unknown severity", severity: "spicy", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			category, categoryErr := query.ParseEventCategory(tc.category)
			severity, severityErr := query.ParseEventSeverity(tc.severity)

			if tc.wantErr {
				if categoryErr == nil && severityErr == nil {
					t.Fatalf("parsing %q/%q succeeded, want an error", tc.category, tc.severity)
				}

				return
			}

			if categoryErr != nil || severityErr != nil {
				t.Fatalf("parsing %q/%q failed: %v %v", tc.category, tc.severity, categoryErr, severityErr)
			}

			if category != tc.wantCategory || severity != tc.wantSeverity {
				t.Errorf("parsed %q/%q, want %q/%q", category, severity, tc.wantCategory, tc.wantSeverity)
			}
		})
	}
}

func TestFindAdmin(t *testing.T) {
	t.Parallel()

	admins := []api.Admin{
		{ID: "a1", Name: "admin", Email: "admin@example.net"},
		{ID: "a2", Name: "viewer", Email: "viewer@example.net"},
		{ID: "a3", Name: "viewer-night", Email: "night@example.net"},
	}

	cases := []struct {
		name      string
		reference string
		wantID    string
	}{
		{name: "name", reference: "Admin", wantID: "a1"},
		{name: "email", reference: "night@example.net", wantID: "a3"},
		{name: "id", reference: "a2", wantID: "a2"},
		{name: "exact name wins over a longer one", reference: "viewer", wantID: "a2"},
		{name: "ambiguous", reference: "view", wantID: ""},
		{name: "unknown", reference: "root", wantID: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			admin, findErr := query.FindAdmin(admins, tc.reference)
			if tc.wantID == "" {
				if findErr == nil {
					t.Fatalf("FindAdmin(%q) = %q, want an error", tc.reference, admin.Name)
				}

				for _, advice := range findErr.Advice() {
					if advice == "Refer to it by name, MAC address, IP address or ID." {
						t.Errorf("the advice speaks of MAC addresses, which administrators do not have")
					}
				}

				return
			}

			if findErr != nil {
				t.Fatalf("FindAdmin(%q) failed: %v", tc.reference, findErr)
			}

			if admin.ID != tc.wantID {
				t.Errorf("FindAdmin(%q) = %q, want %q", tc.reference, admin.ID, tc.wantID)
			}
		})
	}
}
