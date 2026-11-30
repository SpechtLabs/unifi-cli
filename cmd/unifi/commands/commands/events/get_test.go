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
			wants: []string{"AGE", "CATEGORY", "MESSAGE", "SUBJECT", "3m ago client iPad Air connected", "security", "AP Garden was disconnected.", "✗", "▲"},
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
			wants: []string{"AGE", "TIME", "KEY", "2026-", "EVT_WU_Connected"},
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
			name:     "the filter has no short flag: -f follows, and a follow takes no value",
			args:     []string{"events", "get", "-f", `subject="AP Garden"`, "--since", "2h"},
			wantCode: 1,
		},
		{
			name:    "filter",
			args:    []string{"events", "get", "--filter", `subject == "AP Garden"`},
			wants:   []string{"AP Garden was disconnected."},
			rejects: []string{"iPad Air"},
		},
		{
			name:  "nothing matches",
			args:  []string{"event", "get", "--filter", `message == "nothing-at-all"`},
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
			args:     []string{"events", "get", "--filter", `flavor == "red"`},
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

func TestAdministrativeEventsAreAboutWhatWasActedOn(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	var audit []api.Event

	decode(t, run(t, env, "events", "get", "--audit", "--limit", "500", "-o", "json"), &audit)

	objects, withoutObject := 0, 0

	for _, event := range audit {
		if event.Subject == event.Actor {
			t.Errorf("%q has its actor %q as subject", event.Message, event.Actor)
		}

		switch {
		case strings.Contains(event.Message, "blocked Unknown ESP Device"):
			objects++

			if event.Subject != "Unknown ESP Device" {
				t.Errorf("%q has the subject %q, want what was blocked", event.Message, event.Subject)
			}
		case strings.Contains(event.Message, "signed in"):
			withoutObject++

			if event.Subject != "" {
				t.Errorf("%q has the subject %q, want none: a sign-in is about nothing but its actor", event.Message, event.Subject)
			}
		}
	}

	if objects == 0 || withoutObject == 0 {
		t.Fatalf("the audit log lacks the events this test looks at (%d with, %d without an object)", objects, withoutObject)
	}

	// For people the subject of a sign-in is the placeholder, not the actor
	// a second time.
	expect(t, run(t, env, "events", "get", "--audit", "--since", "1h"), 0, "admin admin signed in from 192.168.10.20. -")
}

func TestWideOnATerminalFitsTheWidthAndSaysWhatIsHidden(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	env.Environment["COLUMNS"] = "100"

	result := run(t, env, "events", "get", "--limit", "5", "-o", "wide")
	expect(t, result, 0, "AGE", "MESSAGE", "SUBJECT")

	for line := range strings.SplitSeq(strings.TrimRight(result.Stdout, "\n"), "\n") {
		if len([]rune(line)) > 100 {
			t.Errorf("a line is wider than the 100-column terminal: %q", line)
		}
	}

	if strings.Contains(result.Stdout, "KEY") {
		t.Errorf("the key column is shown although it does not fit:\n%s", result.Stdout)
	}

	if !strings.Contains(result.Stderr, "3 columns hidden; widen the terminal or pipe the output.") {
		t.Errorf("stderr does not say that a column is hidden: %q", result.Stderr)
	}

	// Not a terminal: everything, and nothing to say about it.
	piped := run(t, clitest.New(t), "events", "get", "--limit", "5", "-o", "wide")
	expect(t, piped, 0, "KEY", "EVT_WU_Connected")

	if piped.Stderr != "" {
		t.Errorf("a piped wide listing wrote to stderr: %q", piped.Stderr)
	}

	// The default form drops columns quietly: it never promised them.
	plain := run(t, env, "events", "get", "--limit", "5")
	if plain.Stderr != "" {
		t.Errorf("the default form wrote to stderr: %q", plain.Stderr)
	}
}

func TestBareEventsIsGet(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	bare, get := run(t, env, "events"), run(t, env, "events", "get")
	if bare.Code != 0 || bare.Stdout == "" || bare.Stdout != get.Stdout {
		t.Errorf("`unifi events` (code %d) does not print what `unifi events get` prints:\n%s%s", bare.Code, bare.Stdout, bare.Stderr)
	}

	// The global flags apply to the bare form.
	structured := run(t, env, "events", "--output", "json")
	if structured.Code != 0 || !strings.HasPrefix(strings.TrimSpace(structured.Stdout), "[") && !strings.HasPrefix(strings.TrimSpace(structured.Stdout), "{") {
		t.Errorf("`unifi events --output json` (code %d):\n%.200s%s", structured.Code, structured.Stdout, structured.Stderr)
	}

	// A mistyped verb is still an error, and the help says what bare does.
	if mistyped := run(t, env, "events", "gte"); mistyped.Code != 1 {
		t.Errorf("`unifi events gte` exits with %d, want 1", mistyped.Code)
	}

	if help := run(t, env, "events", "--help"); !strings.Contains(help.Stdout, "alone is `unifi events get`") {
		t.Errorf("the help does not document the bare form:\n%s", help.Stdout)
	}
}

func TestBareEventsTakesTheFlagsOfGet(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	cases := [][]string{
		{"--limit", "3"},
		{"--limit=3", "--severity", "warning"},
		{"--audit", "--output", "json"},
		{"--filter", `category == "security"`},
	}

	for _, flags := range cases {
		bare := run(t, env, append([]string{"events"}, flags...)...)
		get := run(t, env, append([]string{"events", "get"}, flags...)...)

		if bare.Code != 0 || bare.Stdout != get.Stdout {
			t.Errorf("`unifi events %s` (code %d) differs from `unifi events get %s`:\n%s%s",
				strings.Join(flags, " "), bare.Code, strings.Join(flags, " "), bare.Stdout, bare.Stderr)
		}
	}

	// A flag neither knows is an error that names it, and a mistyped verb
	// still is one.
	if unknown := run(t, env, "events", "--nope"); unknown.Code != 1 || !strings.Contains(unknown.Stderr, "--nope") {
		t.Errorf("`unifi events --nope`: code %d\n%s", unknown.Code, unknown.Stderr)
	}

	if mistyped := run(t, env, "events", "gte", "--limit", "3"); mistyped.Code != 1 || !strings.Contains(mistyped.Stderr, `"gte" is not a command`) {
		t.Errorf("`unifi events gte --limit 3`: code %d\n%s", mistyped.Code, mistyped.Stderr)
	}

	// The flags and their values complete on the bare subject.
	completed := run(t, env, "__complete", "events", "--sev")
	if !strings.Contains(completed.Stdout, "--severity") {
		t.Errorf("`unifi events --sev<Tab>` offers:\n%s", completed.Stdout)
	}

	values := run(t, env, "__complete", "events", "--filter", "cat")
	if !strings.Contains(values.Stdout, "category") {
		t.Errorf("`unifi events --filter cat<Tab>` offers:\n%s", values.Stdout)
	}
}
