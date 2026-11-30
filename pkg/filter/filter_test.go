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
	UptimeText  string        `json:"uptimeText"`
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
		Uptime:      3 * time.Hour,
		UptimeText:  "3h0m0s",
		Blocked:     false,
		ConnectedAt: time.Date(2026, 11, 30, 9, 30, 0, 0, time.UTC),
		Uplink:      uplink{DeviceName: "Living Room, AP", PortIdx: 3},
		Ports:       []port{{Name: "wan", SpeedMb: 2500}, {Name: "lan-1", SpeedMb: 1000}},
		Tags:        []string{"guest", "phone"},
	})
	if err != nil {
		t.Fatalf("Record failed: %v", err)
	}

	return record
}

func TestMatch(t *testing.T) {
	cases := []struct {
		expression string
		want       bool
	}{
		// Empty filters.
		{expression: "", want: true},
		{expression: "   ", want: true},

		// Equality.
		{expression: "type=WIRELESS", want: true},
		{expression: "type=wireless", want: true},
		{expression: "type==wireless", want: true},
		{expression: "type=WIRED", want: false},
		{expression: "type!=WIRED", want: true},
		{expression: "type!=wireless", want: false},
		{expression: "vlan=10", want: true},
		{expression: "vlan=10.0", want: true},
		{expression: "vlan=11", want: false},
		{expression: "vlan!=11", want: true},
		{expression: "blocked=false", want: true},
		{expression: "blocked=true", want: false},
		{expression: "ip=192.168.1.42", want: true},
		{expression: "rxBytes=1.5GB", want: true},

		// Substring and prefix.
		{expression: "name~iphone", want: true},
		{expression: "name~Cedi's", want: true},
		{expression: "name~android", want: false},
		{expression: "name!~android", want: true},
		{expression: "name!~IPHONE", want: false},
		{expression: "name^=cedi", want: true},
		{expression: "name^=iphone", want: false},
		{expression: "ip^=192.168.1.", want: true},
		{expression: "vlan~1", want: true},

		// Numeric comparisons with units.
		{expression: "vlan>5", want: true},
		{expression: "vlan>10", want: false},
		{expression: "vlan>=10", want: true},
		{expression: "vlan<10", want: false},
		{expression: "vlan<=10", want: true},
		{expression: "rxBytes>10MB", want: true},
		{expression: "rxBytes>1GB", want: true},
		{expression: "rxBytes>1.5GB", want: false},
		{expression: "rxBytes>=1.5GB", want: true},
		{expression: "rxBytes<2GiB", want: true},
		{expression: "rxBytes>1.4GiB", want: false},
		{expression: "rxBytes>1500M", want: false},
		{expression: "rxBytes>1400M", want: true},
		{expression: "rxBytes<1e12", want: true},
		{expression: "txRateBps>100Mbps", want: true},
		{expression: "txRateBps>=1Gbps", want: false},
		{expression: "txRateBps<1gbps", want: true},

		// Durations.
		{expression: "uptime>2h", want: true},
		{expression: "uptime>2h30m", want: true},
		{expression: "uptime<1d", want: true},
		{expression: "uptime>1w", want: false},
		{expression: "uptime>=180m", want: true},
		{expression: "uptime<90s", want: false},
		{expression: "uptimeText>2h", want: true},
		{expression: "uptimeText=180m", want: true},

		// Timestamps and text ordering.
		{expression: "connectedAt>=2026-11-30T08:00:00Z", want: true},
		{expression: "connectedAt<2026-11-30T08:00:00Z", want: false},
		{expression: "type>vpn", want: true},
		{expression: "type>10", want: false},
		{expression: "vlan>abc", want: false},

		// Field lookup.
		{expression: "RXBYTES>1GB", want: true},
		{expression: "rx_bytes>1GB", want: true},
		{expression: "rx-bytes>1GB", want: true},
		{expression: "uplink.deviceName~living", want: true},
		{expression: "uplink.device_name~living", want: true},
		{expression: "Uplink.PortIdx=3", want: true},
		{expression: "uplink.portIdx>3", want: false},
		{expression: "uplink.missing=x", want: false},
		{expression: "name.nested=x", want: false},

		// Lists.
		{expression: "tags=guest", want: true},
		{expression: "tags=iot", want: false},
		{expression: "tags!=iot", want: true},
		{expression: "tags!=guest", want: false},
		{expression: "tags~pho", want: true},
		{expression: "ports.name=wan", want: true},
		{expression: "ports.name=dmz", want: false},
		{expression: "ports.speedMb>2000", want: true},
		{expression: "ports.speed_mb>3000", want: false},
		{expression: "ports.name!~lan", want: false},

		// Missing and empty fields.
		{expression: "note=", want: true},
		{expression: "note!=", want: false},
		{expression: "name=", want: false},
		{expression: "name!=", want: true},
		{expression: "note!=x", want: true},
		{expression: "note~x", want: false},
		{expression: "note!~x", want: true},
		{expression: "note>1", want: false},
		{expression: "note<1", want: false},

		// Quoting.
		{expression: `uplink.deviceName="Living Room, AP"`, want: true},
		{expression: `uplink.deviceName='living room, ap'`, want: true},
		{expression: `uplink.deviceName~"room, ap"`, want: true},
		{expression: `name="Cedi's iPhone"`, want: true},
		{expression: `name = "Cedi's iPhone" `, want: true},
		{expression: `type="a&&b"`, want: false},

		// Free text.
		{expression: "iphone", want: true},
		{expression: "IPHONE", want: true},
		{expression: "living", want: true},
		{expression: "lan-1", want: true},
		{expression: "guest", want: true},
		{expression: `"room, ap"`, want: true},
		{expression: "192.168.1", want: true},
		{expression: "android", want: false},
		{expression: "1500000000", want: false},

		// Combinations.
		{expression: "type=WIRELESS,name~iphone", want: true},
		{expression: "type=WIRELESS && name~iphone", want: true},
		{expression: "type=WIRELESS&&name~android", want: false},
		{expression: "type=WIRED,name~iphone", want: false},
		{expression: "iphone, vlan>=10 && rxBytes>1GB", want: true},
		{expression: "iphone,android", want: false},
	}

	record := sampleRecord(t)

	for _, tc := range cases {
		t.Run(tc.expression, func(t *testing.T) {
			parsed, err := filter.Parse(tc.expression)
			if err != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, err)
			}

			if got := parsed.Match(record); got != tc.want {
				t.Errorf("Parse(%q).Match() = %v, want %v", tc.expression, got, tc.want)
			}
		})
	}
}

func TestMatchHandBuiltRecord(t *testing.T) {
	record := map[string]any{
		"count":   7,
		"big":     int64(2_000_000),
		"ratio":   float32(0.5),
		"elapsed": 90 * time.Minute,
		"usage":   "95%",
		"size":    "10 MB",
	}

	cases := []struct {
		expression string
		want       bool
	}{
		{expression: "count>5", want: true},
		{expression: "count=7", want: true},
		{expression: "big>=2M", want: true},
		{expression: "big>2M", want: false},
		{expression: "ratio<1", want: true},
		{expression: "elapsed>1h", want: true},
		{expression: "elapsed>5m", want: true},
		{expression: "elapsed>5M", want: false},
		{expression: "usage>90%", want: true},
		{expression: "usage>=96", want: false},
		{expression: "size>=10mb", want: true},
		{expression: "size<1KiB", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.expression, func(t *testing.T) {
			parsed, err := filter.Parse(tc.expression)
			if err != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, err)
			}

			if got := parsed.Match(record); got != tc.want {
				t.Errorf("Parse(%q).Match() = %v, want %v", tc.expression, got, tc.want)
			}
		})
	}
}

func TestZeroFilter(t *testing.T) {
	zero := filter.Filter{}

	if !zero.Match(map[string]any{"a": 1}) || !zero.Match(nil) {
		t.Error("the zero Filter does not match every record")
	}

	if !zero.Empty() || len(zero.Fields()) != 0 || zero.String() != "" {
		t.Error("the zero Filter is not empty")
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name       string
		expression string
		wantTerm   string
		wantReason string
		wantAdvice string
	}{
		{name: "empty term in the middle", expression: "a=1,,b=2", wantReason: "empty term", wantAdvice: "separator"},
		{name: "trailing separator", expression: "a=1,", wantReason: "empty term", wantAdvice: "separator"},
		{name: "leading and", expression: "&& a=1", wantReason: "empty term", wantAdvice: "separator"},
		{name: "missing field", expression: "=value", wantTerm: "=value", wantReason: "no field name", wantAdvice: "`name=value`"},
		{name: "missing field in second term", expression: "a=1, >5", wantTerm: ">5", wantReason: "no field name", wantAdvice: "Name the field"},
		{name: "invalid field", expression: "na me=x", wantTerm: "na me=x", wantReason: `"na me" is not a valid field name`, wantAdvice: "letters, digits"},
		{name: "empty path segment", expression: "uplink..name=x", wantTerm: "uplink..name=x", wantReason: "not a valid field name", wantAdvice: "`.` between"},
		{name: "lone bang", expression: "name!value", wantTerm: "name!value", wantReason: `operator starting with "!" is incomplete`, wantAdvice: "`!=`"},
		{name: "lone caret", expression: "name^value", wantTerm: "name^value", wantReason: `operator starting with "^" is incomplete`, wantAdvice: "`^=`"},
		{name: "unterminated double quote", expression: `name="abc`, wantTerm: `name="abc`, wantReason: `opened with " is never closed`, wantAdvice: `closing "`},
		{name: "unterminated single quote", expression: `a=1,name='abc, b=2`, wantTerm: `name='abc, b=2`, wantReason: "opened with ' is never closed", wantAdvice: "closing '"},
		{name: "text after quote", expression: `name="abc"def`, wantTerm: `name="abc"def`, wantReason: "text after the closing", wantAdvice: "one pair of quotes"},
		{name: "comparison without value", expression: "rxBytes>", wantTerm: "rxBytes>", wantReason: `operator ">" needs a value`, wantAdvice: "`rxBytes>10MB`"},
		{name: "contains without value", expression: "name~", wantTerm: "name~", wantReason: `operator "~" needs a value`, wantAdvice: "`name~text`"},
		{name: "prefix without value", expression: `name^=""`, wantTerm: `name^=""`, wantReason: `operator "^=" needs a value`, wantAdvice: "`name^=text`"},
		{name: "empty free text", expression: `""`, wantTerm: `""`, wantReason: "search text is empty", wantAdvice: "between the quotes"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := filter.Parse(tc.expression)
			if err == nil {
				t.Fatalf("Parse(%q) succeeded, want an error", tc.expression)
			}

			var syntax filter.SyntaxError
			if !errors.As(err, &syntax) {
				t.Fatalf("cause of %v is not a SyntaxError", err)
			}

			if syntax.Expression != tc.expression || syntax.Term != tc.wantTerm {
				t.Errorf("SyntaxError = %#v, want expression %q and term %q", syntax, tc.expression, tc.wantTerm)
			}

			if !strings.Contains(syntax.Reason, tc.wantReason) || !strings.Contains(err.Error(), tc.wantReason) {
				t.Errorf("reason %q / message %q do not contain %q", syntax.Reason, err.Error(), tc.wantReason)
			}

			advice := strings.Join(err.Advice(), "\n")
			if !strings.Contains(advice, tc.wantAdvice) {
				t.Errorf("advice %q does not contain %q", advice, tc.wantAdvice)
			}

			if !strings.Contains(advice, "field<op>value") {
				t.Errorf("advice %q does not explain the syntax", advice)
			}
		})
	}
}

func TestFields(t *testing.T) {
	cases := []struct {
		expression string
		want       []string
	}{
		{expression: "", want: []string{}},
		{expression: "iphone", want: []string{}},
		{expression: "name=x", want: []string{"name"}},
		{expression: "name=x, rxBytes>1GB && name~y, iphone, Uplink.Name^=a", want: []string{"name", "rxBytes", "Uplink.Name"}},
	}

	for _, tc := range cases {
		t.Run(tc.expression, func(t *testing.T) {
			parsed, err := filter.Parse(tc.expression)
			if err != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, err)
			}

			if got := parsed.Fields(); !slices.Equal(got, tc.want) {
				t.Errorf("Fields() = %v, want %v", got, tc.want)
			}

			if parsed.String() != tc.expression {
				t.Errorf("String() = %q, want %q", parsed.String(), tc.expression)
			}

			if parsed.Empty() != (strings.TrimSpace(tc.expression) == "") {
				t.Errorf("Empty() = %v for %q", parsed.Empty(), tc.expression)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	known := []string{"name", "type", "rxBytes", "txRateBps", "uplink", "ports.name", "connectedAt"}

	cases := []struct {
		name           string
		expression     string
		known          []string
		wantField      string
		wantSuggestion string
		wantAdvice     string
	}{
		{name: "all known", expression: "name=x,type=y,rxBytes>1", known: known},
		{name: "case and separators ignored", expression: "RX_BYTES>1,tx-rate-bps>1,NAME=x", known: known},
		{name: "child of a known field", expression: "uplink.deviceName=x", known: known},
		{name: "known dotted path", expression: "Ports.Name=wan", known: known},
		{name: "free text needs no field", expression: "iphone", known: known},
		{name: "empty filter", expression: "", known: known},
		{name: "nothing to validate against", expression: "whatever=1", known: nil},
		{name: "typo", expression: "nmae=x", known: known, wantField: "nmae", wantSuggestion: "name", wantAdvice: `Did you mean "name"?`}, //nolint:misspell // the typo is the test input
		{name: "typo in second term", expression: "name=x,rxByte>1", known: known, wantField: "rxByte", wantSuggestion: "rxBytes", wantAdvice: `Did you mean "rxBytes"?`},
		{name: "typo with other case", expression: "CONNECTEDAT2>1", known: known, wantField: "CONNECTEDAT2", wantSuggestion: "connectedAt", wantAdvice: `Did you mean "connectedAt"?`},
		{name: "parent of a known path is unknown", expression: "ports=x", known: known, wantField: "ports", wantAdvice: "available fields"},
		{name: "nothing close", expression: "temperature>1", known: known, wantField: "temperature", wantAdvice: "available fields: connectedAt, name, ports.name, rxBytes, txRateBps, type, uplink."},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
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
