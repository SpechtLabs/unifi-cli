package events_test

import (
	"strings"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

func TestGet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     []string
		wantCode int
		wants    []string
		rejects  []string
	}{
		{
			name:  "newest first with category and subject",
			args:  []string{"events", "get", "--limit", "8"},
			wants: []string{"TIME", "CATEGORY", "MESSAGE", "SUBJECT", "3m ago client iPad Air connected", "security", "AP Garden was disconnected.", "✗", "▲"},
		},
		{
			name:    "category",
			args:    []string{"events", "get", "--category", "security"},
			wants:   []string{"Blocked ET SCAN"},
			rejects: []string{"iPad Air", "AP Garden was disconnected."},
		},
		{
			name:    "audit log shows the actor",
			args:    []string{"logs", "get", "--audit", "--limit", "5"},
			wants:   []string{"ACTOR", "admin signed in from 192.168.10.20."},
			rejects: []string{"CATEGORY", "iPad Air"},
		},
		{
			name:  "wide adds absolute time and key",
			args:  []string{"events", "get", "--limit", "3", "-o", "wide"},
			wants: []string{"WHEN", "KEY", "2026-", "EVT_WU_Connected"},
		},
		{
			name:    "severity is a minimum",
			args:    []string{"events", "get", "--severity", "warning", "--since", "3h"},
			wants:   []string{"AP Garden was disconnected.", "stopped supplying PoE."},
			rejects: []string{"iPad Air"},
		},
		{
			name:    "since a duration",
			args:    []string{"events", "get", "--since", "15m"},
			wants:   []string{"iPad Air", "Blocked ET SCAN"},
			rejects: []string{"DESKTOP-7Q2K4LM"},
		},
		{
			name:    "the short flag of the filter is -f, as on every get",
			args:    []string{"events", "get", "-f", `subject="AP Garden"`, "--since", "2h"},
			wants:   []string{"AP Garden was disconnected."},
			rejects: []string{"iPad Air"},
		},
		{
			name:    "filter",
			args:    []string{"events", "get", "--filter", `subject="AP Garden"`},
			wants:   []string{"AP Garden was disconnected."},
			rejects: []string{"iPad Air"},
		},
		{
			name:  "nothing matches",
			args:  []string{"event", "get", "--filter", "message=nothing-at-all"},
			wants: []string{"No events match."},
		},
		{
			name:     "unknown category",
			args:     []string{"events", "get", "--category", "weather"},
			wantCode: 1,
			wants:    []string{`"weather" is not an event category.`, "device, client, security, admin, update, system"},
		},
		{
			name:     "unknown severity",
			args:     []string{"events", "get", "--severity", "spicy"},
			wantCode: 1,
			wants:    []string{`"spicy" is not an event severity.`, "info, warning, critical"},
		},
		{
			name:     "unreadable since",
			args:     []string{"events", "get", "--since", "yesterday"},
			wantCode: 1,
			wants:    []string{`"yesterday" is neither a duration nor a point in time.`, "`2h`"},
		},
		{
			name:     "audit with another category",
			args:     []string{"events", "get", "--audit", "--category", "device"},
			wantCode: 1,
			wants:    []string{"`--audit` selects the admin category"},
		},
		{
			name:     "zero limit",
			args:     []string{"events", "get", "--limit", "0"},
			wantCode: 1,
			wants:    []string{"`--limit 0` shows nothing."},
		},
		{
			name:     "interval too short",
			args:     []string{"events", "get", "--follow", "--interval", "1ms"},
			wantCode: 1,
			wants:    []string{"`--interval 1ms` is too short."},
		},
		{
			name:     "unknown filter field",
			args:     []string{"events", "get", "--filter", "flavor=red"},
			wantCode: 1,
			wants:    []string{"flavor"},
		},
		{
			name:     "arguments are refused",
			args:     []string{"events", "get", "device"},
			wantCode: 1,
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

func TestGetStructured(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	var limited []api.Event

	decode(t, run(t, env, "events", "get", "--limit", "7", "-o", "json"), &limited)

	if len(limited) != 7 {
		t.Fatalf("--limit 7 listed %d events", len(limited))
	}

	for index := 1; index < len(limited); index++ {
		if limited[index].Time.After(limited[index-1].Time) {
			t.Errorf("event %d is newer than the one before it; want newest first", index)
		}
	}

	var byDefault []api.Event

	decode(t, run(t, env, "events", "get", "-o", "json"), &byDefault)

	if len(byDefault) == 0 || len(byDefault) > 50 {
		t.Errorf("the default listed %d events, want 1 to 50", len(byDefault))
	}

	var audit []api.Event

	decode(t, run(t, env, "events", "get", "--audit", "-o", "json"), &audit)

	if len(audit) == 0 {
		t.Fatalf("the audit log is empty")
	}

	for _, event := range audit {
		if event.Category != api.CategoryAdmin || event.Actor == "" {
			t.Errorf("the audit log holds %+v", event)
		}
	}

	// The limit counts matches, not the events scanned to find them.
	var critical []api.Event

	decode(t, run(t, env, "events", "get", "--severity", "critical", "--limit", "3", "-o", "json"), &critical)

	if len(critical) != 3 {
		t.Fatalf("--severity critical --limit 3 listed %d events", len(critical))
	}

	for _, event := range critical {
		if event.Severity != api.SeverityCritical {
			t.Errorf("--severity critical listed a %q event", event.Severity)
		}
	}

	expect(t, run(t, env, "events", "get", "--limit", "1", "-o", "yaml"), 0, "category: client", "severity: info")
}

func TestGetRecordsWhatTheCLIDoes(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	expect(t, run(t, env, "devices", "restart", "AP Office", "--yes"), 0, "Restarting AP Office.")
	expect(t, run(t, env, "events", "get", "--audit", "--limit", "1"), 0, "admin restarted AP Office.")
}

func TestAnAdministrativeEventHasOneSubjectWhereverItIsRead(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	var all, audit []api.Event

	decode(t, run(t, env, "events", "get", "--limit", "500", "-o", "json"), &all)
	decode(t, run(t, env, "events", "get", "--audit", "--limit", "500", "-o", "json"), &audit)

	subjects := map[string]string{}
	for _, event := range audit {
		subjects[event.ID] = event.Subject
	}

	compared := 0

	for _, event := range all {
		subject, inAudit := subjects[event.ID]
		if !inAudit {
			continue
		}

		compared++

		if event.Subject != subject {
			t.Errorf("%q has the subject %q in the system log and %q in the audit log", event.Message, event.Subject, subject)
		}
	}

	if compared == 0 {
		t.Fatalf("the system log and the audit log share no event to compare")
	}
}

func TestFollowHasNoShortFlag(t *testing.T) {
	t.Parallel()

	// -f takes a value now; a bare -f must not silently start a follow.
	result := run(t, clitest.New(t), "events", "get", "-f")
	if result.Code == 0 {
		t.Errorf("a bare -f was accepted:\n%s", result.Stdout)
	}
}
