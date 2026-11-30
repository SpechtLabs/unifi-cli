package support_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

func TestActionResultShape(t *testing.T) {
	t.Parallel()

	target := support.ActionTarget{Kind: support.TargetPort, Name: "Core Switch", MAC: "02:15:6d:00:01:02", Ports: []int{9, 10}}

	cases := []struct {
		name   string
		result support.ActionResult
		want   string
	}{
		{
			name:   "changed",
			result: support.Changed("poe", target, "Turned PoE off on ports 9-10 of Core Switch."),
			want: `{"status":"ok","action":"poe","target":{"kind":"port","name":"Core Switch","mac":"02:15:6d:00:01:02","ports":[9,10]},` +
				`"changes":["Turned PoE off on ports 9-10 of Core Switch."],"message":"Turned PoE off on ports 9-10 of Core Switch."}`,
		},
		{
			name:   "unchanged has an empty list of changes, not null",
			result: support.Unchanged("block", support.ActionTarget{Kind: support.TargetClient, Name: "Kindle", ID: "c1"}, "Kindle is already blocked."),
			want:   `{"status":"unchanged","action":"block","target":{"kind":"client","name":"Kindle","id":"c1"},"changes":[],"message":"Kindle is already blocked."}`,
		},
		{
			name:   "a dry run says so, and a real run does not mention it",
			result: support.WouldChange("set", support.ActionTarget{Kind: support.TargetDevice, Name: "AP"}, "Would rename AP to \"Attic\"."),
			want:   `{"status":"ok","action":"set","target":{"kind":"device","name":"AP"},"changes":["Would rename AP to \"Attic\"."],"message":"Would rename AP to \"Attic\".","dryRun":true}`,
		},
		{
			name: "failed names the root cause",
			result: support.FailedBecause("restart", support.ActionTarget{Kind: support.TargetDevice, Name: "AP"}, "The device \"AP\" could not be restarted.",
				humane.Wrap(humane.Wrap(errors.New("403 Forbidden"), "The controller refused.", "Check the key."), "The action failed.", "Try again.")),
			want: `{"status":"failed","action":"restart","target":{"kind":"device","name":"AP"},"changes":[],"message":"The device \"AP\" could not be restarted. 403 Forbidden"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			encoded, encodeErr := json.Marshal(tc.result)
			if encodeErr != nil {
				t.Fatalf("Marshal failed: %v", encodeErr)
			}

			if string(encoded) != tc.want {
				t.Errorf("the result encodes as\n%s\nwant\n%s", encoded, tc.want)
			}
		})
	}
}

func TestAnyFailed(t *testing.T) {
	t.Parallel()

	target := support.ActionTarget{Kind: support.TargetDevice, Name: "AP"}
	done := support.Changed("restart", target, "Restarting AP.")
	same := support.Unchanged("restart", target, "Nothing to do.")
	failed := support.Failed("restart", target, "It failed.")

	cases := []struct {
		name    string
		results []support.ActionResult
		want    bool
	}{
		{name: "none", results: nil, want: false},
		{name: "done and unchanged", results: []support.ActionResult{done, same}, want: false},
		{name: "one failure among successes", results: []support.ActionResult{done, failed, same}, want: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := support.AnyFailed(tc.results); got != tc.want {
				t.Errorf("AnyFailed() = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestCheckLimit(t *testing.T) {
	t.Parallel()

	cases := []struct {
		limit   int
		wantErr bool
	}{
		{limit: 0}, {limit: 1}, {limit: 500}, {limit: -1, wantErr: true}, {limit: -500, wantErr: true},
	}

	for _, tc := range cases {
		limitErr := support.CheckLimit(tc.limit, "clients")
		if (limitErr != nil) != tc.wantErr {
			t.Errorf("CheckLimit(%d) = %v, want an error: %t", tc.limit, limitErr, tc.wantErr)
		}

		if limitErr != nil && len(limitErr.Advice()) == 0 {
			t.Errorf("CheckLimit(%d) fails without advice", tc.limit)
		}
	}
}

func TestWriteAdvice(t *testing.T) {
	t.Parallel()

	status := func(code int) error {
		return humane.Wrap(&transport.StatusError{StatusCode: code}, "The controller refused.", "Look into it.")
	}

	cases := []struct {
		name    string
		cause   error
		wantKey bool
	}{
		{name: "unauthorized", cause: status(http.StatusUnauthorized), wantKey: true},
		{name: "forbidden", cause: status(http.StatusForbidden), wantKey: true},
		{name: "bad request", cause: status(http.StatusBadRequest)},
		{name: "not a status at all", cause: errors.New(`There is no port profile named "Nope".`)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			advice := strings.Join(support.WriteAdvice(tc.cause), " ")
			if advice == "" {
				t.Fatalf("WriteAdvice returned no advice")
			}

			if strings.Contains(advice, "API key") != tc.wantKey {
				t.Errorf("WriteAdvice() = %q, want it to mention the API key: %t", advice, tc.wantKey)
			}

			// Advice is read wherever it is rendered; it must not point
			// at a place on the screen.
			for _, positional := range []string{"below", "above"} {
				if strings.Contains(advice, positional) {
					t.Errorf("WriteAdvice() = %q refers to a position on screen", advice)
				}
			}
		})
	}
}
