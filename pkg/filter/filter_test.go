package filter_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/filter"
)

type uplink struct {
	DeviceName string `json:"deviceName"`
	PortIdx    int    `json:"portIdx"`
}

type port struct {
	Name    string `json:"name"`
	SpeedMb int    `json:"speed_mb"`
}

type device struct {
	Name        string        `json:"name"`
	Type        string        `json:"type"`
	IP          string        `json:"ip"`
	VLAN        int           `json:"vlan"`
	RxBytes     int64         `json:"rxBytes"`
	TxRateBps   int64         `json:"txRateBps"`
	Uptime      time.Duration `json:"uptime"`
	Blocked     bool          `json:"blocked"`
	ConnectedAt time.Time     `json:"connectedAt"`
	Note        string        `json:"note,omitempty"`
	Uplink      uplink        `json:"uplink"`
	Ports       []port        `json:"ports"`
	Tags        []string      `json:"tags"`
}

func sampleRecord(t *testing.T) map[string]any {
	t.Helper()

	record, err := filter.Record(device{
		Name:        "Cedi's iPhone",
		Type:        "WIRELESS",
		IP:          "192.168.1.42",
		VLAN:        10,
		RxBytes:     1_500_000_000,
		TxRateBps:   120_000_000,
		Blocked:     false,
		ConnectedAt: time.Now().Add(-30 * time.Minute).UTC(),
		Uplink:      uplink{DeviceName: "Living Room, AP", PortIdx: 3},
		Ports:       []port{{Name: "wan", SpeedMb: 2500}, {Name: "lan-1", SpeedMb: 1000}},
		Tags:        []string{"guest", "phone"},
	})
	if err != nil {
		t.Fatalf("Record failed: %v", err)
	}

	// Record converts through JSON, where a duration is a number; callers
	// put the time.Duration back.
	record["uptime"] = 3 * time.Hour

	return record
}

func TestMatch(t *testing.T) {
	t.Parallel()

	record := sampleRecord(t)

	cases := []struct {
		expression string
		want       bool
	}{
		// Empty filters.
		{expression: "", want: true},
		{expression: "   ", want: true},

		// Equality ignores case for text.
		{expression: `type == "wireless"`, want: true},
		{expression: `type != "WIRED"`, want: true},
		{expression: "vlan == 10", want: true},
		{expression: "blocked", want: false},
		{expression: "!blocked", want: true},

		// Text operators.
		{expression: `name contains "iphone"`, want: true},
		{expression: `name startswith "cedi"`, want: true},
		{expression: `name endswith "PHONE"`, want: true},
		{expression: `name like "*'s iphone"`, want: true},
		{expression: `type in ["WIRED", "WIRELESS"]`, want: true},

		// Logic.
		{expression: `type == "WIRED" || vlan == 10`, want: true},
		{expression: `type == "WIRED" && vlan == 10`, want: false},
		{expression: `(type == "WIRED" || vlan == 10) && !blocked`, want: true},

		// Field names ignore case, "-" and "_".
		{expression: "rx_bytes > 1000", want: true},
		{expression: "TX-RATE-BPS == 120000000", want: true},

		// Nested objects and lists.
		{expression: `uplink.deviceName contains "living"`, want: true},
		{expression: `uplink.device-name startswith "living room"`, want: true},
		{expression: `"lan-1" in ports.name`, want: true},
		{expression: `ports.name contains "wan"`, want: true},
		{expression: `ports.name like "lan-*"`, want: true},
		{expression: `"iot" in tags`, want: false},
		{expression: `tags contains "GUEST"`, want: true},

		// Missing fields are null.
		{expression: "note", want: false},
		{expression: "missing == null", want: true},

		// Durations and timestamps.
		{expression: "uptime > 2h", want: true},
		{expression: "uptime < 1h30m", want: false},
		{expression: "connectedAt > ago(1h)", want: true},
		{expression: "connectedAt > ago(10m)", want: false},
		{expression: `connectedAt > datetime("2020-01-01T00:00:00Z")`, want: true},

		// Helper functions.
		{expression: `rxBytes > size("1GB")`, want: true},
		{expression: `rxBytes >= size("1.5 GB")`, want: true},
		{expression: `rxBytes > size("1.5GiB")`, want: false},
		{expression: `txRateBps > rate("100Mbps")`, want: true},
		{expression: `txRateBps > rate("1Gbps")`, want: false},
		{expression: `ip(ip) >= ip("192.168.1.10")`, want: true},
		{expression: `ip(ip) > ip("192.168.1.100")`, want: false},
		{expression: `ip(ip) == ip("::ffff:192.168.1.42")`, want: true},
		{expression: `ip(ip) < ip("::1")`, want: true},
		{expression: `size("lots") == null`, want: true},
		{expression: `ip("not an address") == null`, want: true},
	}

	for _, tc := range cases {
		t.Run(tc.expression, func(t *testing.T) {
			t.Parallel()

			parsed, err := filter.Parse(tc.expression)
			if err != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, err)
			}

			got, matchErr := parsed.Match(record)
			if matchErr != nil {
				t.Fatalf("Parse(%q).Match() failed: %v", tc.expression, matchErr)
			}

			if got != tc.want {
				t.Errorf("Parse(%q).Match() = %v, want %v", tc.expression, got, tc.want)
			}
		})
	}
}

func TestMatchHandBuiltRecord(t *testing.T) {
	t.Parallel()

	record := map[string]any{
		"count":   7,
		"big":     int64(2_000_000),
		"ratio":   float32(0.5),
		"elapsed": 90 * time.Minute,
		"nested":  map[string]any{"inner": map[string]any{"deep": "yes"}},
		"lists":   []any{[]any{"a", "b"}, []any{"c"}},
	}

	cases := []struct {
		expression string
		want       bool
	}{
		{expression: "count > 5", want: true},
		{expression: "big >= 2000000", want: true},
		{expression: "ratio < 1", want: true},
		{expression: "elapsed > 1h", want: true},
		{expression: `nested.inner.deep == "yes"`, want: true},
		// An object has no counterpart in the language and reads as null.
		{expression: "nested == null", want: true},
		{expression: `"c" in lists`, want: true},
	}

	for _, tc := range cases {
		t.Run(tc.expression, func(t *testing.T) {
			t.Parallel()

			parsed, err := filter.Parse(tc.expression)
			if err != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, err)
			}

			got, matchErr := parsed.Match(record)
			if matchErr != nil {
				t.Fatalf("Parse(%q).Match() failed: %v", tc.expression, matchErr)
			}

			if got != tc.want {
				t.Errorf("Parse(%q).Match() = %v, want %v", tc.expression, got, tc.want)
			}
		})
	}
}

func TestZeroFilter(t *testing.T) {
	t.Parallel()

	zero := filter.Filter{}

	for _, record := range []map[string]any{{"a": 1}, nil} {
		matched, err := zero.Match(record)
		if err != nil || !matched {
			t.Errorf("the zero Filter does not match %v: %v, %v", record, matched, err)
		}
	}

	if !zero.Empty() || len(zero.Fields()) != 0 || zero.String() != "" {
		t.Error("the zero Filter is not empty")
	}
}

func TestParseErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		expression  string
		wantProblem string
		wantAdvice  string
	}{
		{name: "single equals", expression: "type=WIRELESS", wantProblem: "orphaned '='", wantAdvice: "'=='"},
		{name: "old contains operator", expression: "name ~ x", wantProblem: "unexpected '~'", wantAdvice: "valid filter query"},
		{name: "single ampersand", expression: "a == 1 & b == 2", wantProblem: "orphaned '&'", wantAdvice: "'&&'"},
		{name: "unterminated string", expression: `name == "abc`, wantProblem: "", wantAdvice: "reference/filters"},
		{name: "unknown function", expression: `bytes("1GB") > 1`, wantProblem: "bytes", wantAdvice: "reference/filters"},
		{name: "wrong arity", expression: `size("1GB", "2GB") > 1`, wantProblem: "size", wantAdvice: "reference/filters"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := filter.Parse(tc.expression)
			if err == nil {
				t.Fatalf("Parse(%q) succeeded, want an error", tc.expression)
			}

			var syntax filter.SyntaxError
			if !errors.As(err, &syntax) {
				t.Fatalf("cause of %v is not a SyntaxError", err)
			}

			if syntax.Expression != tc.expression || !strings.Contains(syntax.Problem, tc.wantProblem) {
				t.Errorf("SyntaxError = %#v, want expression %q and a problem containing %q", syntax, tc.expression, tc.wantProblem)
			}

			if strings.Contains(syntax.Problem, "(User error)") || strings.Contains(syntax.Problem, "To try and fix this") {
				t.Errorf("problem %q still carries filt-rs's framing", syntax.Problem)
			}

			if !strings.Contains(err.Error(), tc.expression) {
				t.Errorf("message %q does not name the expression", err.Error())
			}

			advice := strings.Join(err.Advice(), "\n")
			if !strings.Contains(advice, tc.wantAdvice) {
				t.Errorf("advice %q does not contain %q", advice, tc.wantAdvice)
			}
		})
	}
}

func TestFields(t *testing.T) {
	t.Parallel()

	cases := []struct {
		expression string
		want       []string
	}{
		{expression: "", want: nil},
		{expression: `name == "x"`, want: []string{"name"}},
		{expression: `name == "x" && rxBytes > size("1GB") || name contains "y" && Uplink.Name startswith "a"`, want: []string{"Uplink.Name", "name", "rxBytes"}},
		{expression: `ip(ip) > ip("10.0.0.1")`, want: []string{"ip"}},
	}

	for _, tc := range cases {
		t.Run(tc.expression, func(t *testing.T) {
			t.Parallel()

			parsed, err := filter.Parse(tc.expression)
			if err != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, err)
			}

			if got := parsed.Fields(); !slices.Equal(got, tc.want) {
				t.Errorf("Fields() = %v, want %v", got, tc.want)
			}

			if parsed.String() != tc.expression && strings.TrimSpace(tc.expression) != "" {
				t.Errorf("String() = %q, want %q", parsed.String(), tc.expression)
			}

			if parsed.Empty() != (strings.TrimSpace(tc.expression) == "") {
				t.Errorf("Empty() = %v for %q", parsed.Empty(), tc.expression)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	known := []string{"name", "type", "rxBytes", "txRateBps", "uplink", "ports.name", "connectedAt"}

	cases := []struct {
		name           string
		expression     string
		known          []string
		wantField      string
		wantSuggestion string
		wantAdvice     string
	}{
		{name: "all known", expression: `name == "x" && type == "y" && rxBytes > 1`, known: known},
		{name: "case and separators ignored", expression: `RX_BYTES > 1 && tx-rate-bps > 1 && NAME == "x"`, known: known},
		{name: "child of a known field", expression: `uplink.deviceName == "x"`, known: known},
		{name: "known dotted path", expression: `"wan" in Ports.Name`, known: known},
		{name: "functions are not fields", expression: `connectedAt > ago(1h)`, known: known},
		{name: "empty filter", expression: "", known: known},
		{name: "nothing to validate against", expression: "whatever == 1", known: nil},
		{name: "typo", expression: `nmae == "x"`, known: known, wantField: "nmae", wantSuggestion: "name", wantAdvice: `Did you mean "name"?`}, //nolint:misspell // the typo is the test input
		{name: "typo in second condition", expression: `name == "x" && rxByte > 1`, known: known, wantField: "rxByte", wantSuggestion: "rxBytes", wantAdvice: `Did you mean "rxBytes"?`},
		{name: "typo with other case", expression: "CONNECTEDAT2 > 1", known: known, wantField: "CONNECTEDAT2", wantSuggestion: "connectedAt", wantAdvice: `Did you mean "connectedAt"?`},
		{name: "a bare word is a field", expression: "iphone", known: known, wantField: "iphone", wantAdvice: "available fields"},
		{name: "parent of a known path is unknown", expression: `ports == "x"`, known: known, wantField: "ports", wantAdvice: "available fields"},
		{name: "nothing close", expression: "temperature > 1", known: known, wantField: "temperature", wantAdvice: "available fields: connectedAt, name, ports.name, rxBytes, txRateBps, type, uplink."},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			parsed, parseErr := filter.Parse(tc.expression)
			if parseErr != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, parseErr)
			}

			err := filter.Validate(parsed, tc.known)
			if tc.wantField == "" {
				if err != nil {
					t.Fatalf("Validate failed: %v", err)
				}

				return
			}

			if err == nil {
				t.Fatal("Validate succeeded, want an error")
			}

			var unknown filter.UnknownFieldError
			if !errors.As(err, &unknown) {
				t.Fatalf("cause of %v is not an UnknownFieldError", err)
			}

			if unknown.Field != tc.wantField || unknown.Suggestion != tc.wantSuggestion {
				t.Errorf("UnknownFieldError = %#v, want field %q and suggestion %q", unknown, tc.wantField, tc.wantSuggestion)
			}

			advice := strings.Join(err.Advice(), "\n")
			if !strings.Contains(advice, tc.wantAdvice) {
				t.Errorf("advice %q does not contain %q", advice, tc.wantAdvice)
			}

			if tc.wantSuggestion == "" && strings.Contains(advice, "Did you mean") {
				t.Errorf("advice %q suggests a field although none is close", advice)
			}
		})
	}
}

func TestRecord(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		value   any
		wantKey string
		wantErr string
	}{
		{name: "struct", value: device{Name: "x"}, wantKey: "rxBytes"},
		{name: "pointer", value: &device{Name: "x"}, wantKey: "connectedAt"},
		{name: "map", value: map[string]int{"a": 1}, wantKey: "a"},
		{name: "not an object", value: []int{1}, wantErr: "not an object"},
		{name: "not encodable", value: make(chan int), wantErr: "could not be converted"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			record, err := filter.Record(tc.value)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || len(err.Advice()) == 0 {
					t.Fatalf("Record error = %v, want one containing %q with advice", err, tc.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("Record failed: %v", err)
			}

			if _, found := record[tc.wantKey]; !found {
				t.Errorf("record %v lacks the key %q", record, tc.wantKey)
			}
		})
	}
}
