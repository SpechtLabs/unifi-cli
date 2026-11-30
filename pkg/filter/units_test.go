package filter_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/filter"
)

// unitRecord holds one field of every kind the units of a value are
// resolved against.
func unitRecord() map[string]any {
	return map[string]any{
		"rxBytes":    float64(6_000_000),       // six megabytes
		"txRateBps":  float64(6_000_000),       // six megabits per second
		"uptime":     6 * time.Minute,          // a duration field
		"uptimeJSON": float64(6 * time.Minute), // a duration that went through JSON
		"uptimeText": "6m0s",                   // a duration as text
		"sizeText":   "6MB",                    // a size as text
		"plainText":  "6000000",                // a number as text
		"shortText":  "6m",                     // an ambiguous text
		"empty":      "",                       // an empty text
		"ip":         "192.168.1.9",            // an IPv4 address
		"ip6":        "2001:db8::9",            // an IPv6 address
		"mapped":     "::ffff:192.168.1.9",     // an IPv4-mapped IPv6 address
		"name":       "host-10",                // text that is not an address
		"addresses":  []any{"10.0.0.2", "10.0.0.200"},
	}
}

func TestUnitsFollowTheField(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		expression string
		want       bool
	}{
		// The reported bug: a lowercase m on a byte counter is mega, never
		// minutes (five minutes are 3e11 nanoseconds and matched nothing).
		{name: "5m on bytes is mega", expression: "rxBytes>5m", want: true},
		{name: "7m on bytes is mega", expression: "rxBytes>7m", want: false},
		{name: "6m equals six million bytes", expression: "rxBytes=6m", want: true},
		{name: "5M on bytes is mega", expression: "rxBytes>5M", want: true},
		{name: "5MB on bytes", expression: "rxBytes>5MB", want: true},
		{name: "5m on a rate is mega", expression: "txRateBps>=5m", want: true},
		{name: "5Mbps on a rate", expression: "txRateBps>5Mbps", want: true},

		{name: "5m on a duration is minutes", expression: "uptime>5m", want: true},
		{name: "7m on a duration is minutes", expression: "uptime>7m", want: false},
		{name: "6m equals six minutes", expression: "uptime=6m", want: true},
		{name: "5min on a duration", expression: "uptime>5min", want: true},
		{name: "7min on a duration", expression: "uptime<7min", want: true},
		{name: "compound keeps its bare m", expression: "uptime<1h30m", want: true},
		{name: "seconds on a duration", expression: "uptime>=360s", want: true},
		{name: "plain nanoseconds on a duration", expression: "uptime>1000", want: true},

		{name: "a size never orders against a duration", expression: "uptime>5M", want: false},
		{name: "a size never orders below a duration", expression: "uptime<5M", want: false},
		{name: "megabytes never order against a duration", expression: "uptime>1MB", want: false},
		{name: "a rate never orders against a duration", expression: "uptime<900Gbps", want: false},
		{name: "a size is not equal to a duration", expression: "uptime!=5MB", want: true},

		{name: "5min on a JSON duration", expression: "uptimeJSON>5min", want: true},
		{name: "7min on a JSON duration", expression: "uptimeJSON>7min", want: false},
		{name: "hours on a JSON duration", expression: "uptimeJSON<1h", want: true},

		{name: "5m against duration text is minutes", expression: "uptimeText>5m", want: true},
		{name: "7m against duration text is minutes", expression: "uptimeText>7m", want: false},
		{name: "a size never orders against duration text", expression: "uptimeText>1MB", want: false},
		{name: "5m against size text is mega", expression: "sizeText>5m", want: true},
		{name: "7m against size text is mega", expression: "sizeText>7m", want: false},
		{name: "a duration never orders against size text", expression: "sizeText>1s", want: false},
		{name: "5m against a number as text is mega", expression: "plainText>5m", want: true},
		{name: "ambiguous text against ambiguous value", expression: "shortText>5m", want: true},
		{name: "ambiguous text against minutes", expression: "shortText<7min", want: true},
		{name: "ambiguous text against a size", expression: "shortText>5MB", want: true},

		{name: "a missing field never orders", expression: "missing>5m", want: false},
		{name: "an empty text never orders", expression: "empty<5m", want: false},
	}

	record := unitRecord()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			parsed, parseErr := filter.Parse(tc.expression)
			if parseErr != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, parseErr)
			}

			if got := parsed.Match(record); got != tc.want {
				t.Errorf("Parse(%q).Match() = %v, want %v", tc.expression, got, tc.want)
			}
		})
	}
}

func TestCheckUnits(t *testing.T) {
	t.Parallel()

	sample := map[string]any{
		"name":    "sample",
		"rxBytes": float64(1),
		"uptime":  time.Duration(1),
		"online":  true,
		"ports":   []any{map[string]any{"speedMbps": float64(1), "poeUptime": time.Duration(1)}},
		"mixed":   []any{float64(1), "one"},
	}

	cases := []struct {
		name       string
		expression string
		wantReason string
		wantAdvice string
	}{
		{name: "ambiguous on a number", expression: "rxBytes>5m"},
		{name: "ambiguous on a duration", expression: "uptime>5m"},
		{name: "ambiguous on text", expression: "name>5m"},
		{name: "ambiguous equality on an unknown field", expression: "note=5m"},
		{name: "ambiguous contains on an unknown field", expression: "note~5m"},
		{name: "minutes on an unknown field", expression: "note>5min"},
		{name: "megabytes on an unknown field", expression: "note>5MB"},
		{name: "mega on an unknown field", expression: "note>5M"},
		{name: "size on a number", expression: "rxBytes>=5MB"},
		{name: "rate on a nested number", expression: "ports.speedMbps<5Mbps"},
		{name: "duration on a duration", expression: "uptime<7d"},
		{name: "compound duration on a nested duration", expression: "ports.poeUptime>1h30m"},
		{name: "plain number on a duration", expression: "uptime>0"},
		{name: "address on text", expression: "name>10.0.0.1"},

		{name: "ambiguous ordering on an unknown field", expression: "note>5m", wantReason: "can mean mega or minutes", wantAdvice: "`5MB` for megabytes, `5Mbps` for megabits per second, `5M` for five million and `5min` for five minutes"},
		{name: "ambiguous ordering on a mixed field", expression: "mixed<=5m", wantReason: "can mean mega or minutes", wantAdvice: "`5min`"},
		{name: "duration on a number", expression: "rxBytes>2h", wantReason: `"rxBytes" is a plain number, and "2h" is a duration`, wantAdvice: "`rxBytes>5MB`"},
		{name: "minutes on a number", expression: "rxBytes>5min", wantReason: "is a duration", wantAdvice: "`5min` for five minutes"},
		{name: "duration equality on a number", expression: "rxBytes=90s", wantReason: "is a duration", wantAdvice: "a size or a rate"},
		{name: "duration on a nested number", expression: "ports.speedMbps!=1d", wantReason: "is a duration", wantAdvice: "`5Mbps`"},
		{name: "size on a duration", expression: "uptime>5MB", wantReason: `"uptime" is a duration, and "5MB" is not`, wantAdvice: "`uptime>5min`"},
		{name: "mega on a duration", expression: "uptime<5M", wantReason: "is a duration", wantAdvice: "`uptime<2h`"},
		{name: "rate on a nested duration", expression: "ports.poeUptime>=1Gbps", wantReason: "is a duration", wantAdvice: "`5min`"},
		{name: "percent on a duration", expression: "uptime=50%", wantReason: "is a duration", wantAdvice: "`uptime=90s`"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			parsed, parseErr := filter.Parse(tc.expression)
			if parseErr != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, parseErr)
			}

			checkErr := filter.Check(parsed, sample)
			if tc.wantReason == "" {
				if checkErr != nil {
					t.Fatalf("Check(%q) failed: %v", tc.expression, checkErr)
				}

				return
			}

			if checkErr == nil {
				t.Fatalf("Check(%q) succeeded, want an error", tc.expression)
			}

			var valueError filter.ValueError
			if !errors.As(checkErr, &valueError) || !strings.Contains(valueError.Reason, tc.wantReason) {
				t.Errorf("Check(%q) cause = %+v, want a ValueError with reason %q", tc.expression, valueError, tc.wantReason)
			}

			if display := checkErr.Display(); !strings.Contains(display, tc.wantAdvice) {
				t.Errorf("Check(%q) advice = %q, want it to contain %q", tc.expression, display, tc.wantAdvice)
			}
		})
	}
}

func TestQuantitySpellings(t *testing.T) {
	t.Parallel()

	record := map[string]any{"elapsed": 90 * time.Minute, "count": float64(1500)}

	cases := []struct {
		expression string
		want       bool
	}{
		{expression: "elapsed=90min", want: true},
		{expression: "elapsed=1.5h", want: true},
		{expression: "elapsed=1h30m", want: true},
		{expression: "elapsed=1h30min", want: true},
		{expression: "elapsed=1h29m60s", want: true},
		{expression: "elapsed=5400s", want: true},
		{expression: "elapsed=5400000ms", want: true},
		{expression: "elapsed=0.0625d", want: true},
		{expression: "elapsed<1w", want: true},
		{expression: "elapsed>-1h", want: true},
		{expression: "elapsed>+1h", want: true},
		{expression: "elapsed>.5h", want: true},

		{expression: "count=1.5K", want: true},
		{expression: "count=1.5k", want: true},
		{expression: "count=1.5KB", want: true},
		{expression: "count=1500", want: true},
		{expression: "count=15e2", want: true},
		{expression: "count=1.5E3", want: true},
		{expression: "count<1KiB", want: false},
		{expression: "count<2 KiB", want: true},
		{expression: "count>1Kbps", want: true},

		// What is not a quantity is text, and text never orders against a
		// number.
		{expression: "count>1h-30m", want: false},
		{expression: "count>1h30", want: false},
		{expression: "count>5H", want: false},
		{expression: "count>5MIN", want: false},
		{expression: "count>5parsecs", want: false},
		{expression: "count>1.2.3", want: false},
		{expression: "count>5e", want: false},
		{expression: "count>--5", want: false},
		{expression: "count>1e999", want: false},
		{expression: "count>.", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.expression, func(t *testing.T) {
			t.Parallel()

			parsed, parseErr := filter.Parse(tc.expression)
			if parseErr != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, parseErr)
			}

			if got := parsed.Match(record); got != tc.want {
				t.Errorf("Parse(%q).Match() = %v, want %v", tc.expression, got, tc.want)
			}
		})
	}
}

func TestAddressesOrderNumerically(t *testing.T) {
	t.Parallel()

	cases := []struct {
		expression string
		want       bool
	}{
		// As text "192.168.1.9" sorts after "192.168.1.10".
		{expression: "ip<192.168.1.10", want: true},
		{expression: "ip>192.168.1.10", want: false},
		{expression: "ip>=192.168.1.9", want: true},
		{expression: "ip<=192.168.1.9", want: true},
		{expression: "ip>192.168.1.8", want: true},
		{expression: "ip<192.168.1.100", want: true},
		{expression: "ip>192.168.0.200", want: true},
		{expression: "ip<192.168.10.1", want: true},
		{expression: "ip>=192.168.1.1, ip<=192.168.1.254", want: true},
		{expression: "ip>=192.168.1.10, ip<=192.168.1.254", want: false},

		{expression: "ip6<2001:db8::10", want: true},
		{expression: "ip6>2001:db8::8", want: true},
		{expression: "ip6>2001:db8::a", want: false},
		{expression: "ip6>=2001:DB8::9", want: true},

		{expression: "mapped<192.168.1.10", want: true},
		{expression: "mapped>=192.168.1.9", want: true},
		{expression: "ip<=::ffff:192.168.1.9", want: true},

		// Any element of a list may match.
		{expression: "addresses>10.0.0.100", want: true},
		{expression: "addresses<10.0.0.3", want: true},
		{expression: "addresses>10.0.0.200", want: false},

		// Text that is not an address still orders as text.
		{expression: "name<host-2", want: true},
		{expression: "name>192.168.1.1", want: true},
		{expression: "empty<192.168.1.1", want: true},
		{expression: "missing<192.168.1.1", want: false},

		// Equality and the text operators are unchanged.
		{expression: "ip=192.168.1.9", want: true},
		{expression: "ip^=192.168.1.", want: true},
		{expression: "ip~168", want: true},
	}

	record := unitRecord()

	for _, tc := range cases {
		t.Run(tc.expression, func(t *testing.T) {
			t.Parallel()

			parsed, parseErr := filter.Parse(tc.expression)
			if parseErr != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, parseErr)
			}

			if got := parsed.Match(record); got != tc.want {
				t.Errorf("Parse(%q).Match() = %v, want %v", tc.expression, got, tc.want)
			}
		})
	}
}

func TestFieldLookupIsDeterministic(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		record     map[string]any
		expression string
		want       bool
	}{
		{name: "the key as written wins", record: map[string]any{"rx_bytes": "under", "rxBytes": "camel", "RXBYTES": "upper"}, expression: "rx_bytes=under", want: true},
		{name: "the other spelling as written wins", record: map[string]any{"rx_bytes": "under", "rxBytes": "camel", "RXBYTES": "upper"}, expression: "rxBytes=camel", want: true},
		{name: "else the key that sorts first wins", record: map[string]any{"rx_bytes": "under", "rxBytes": "camel", "RXBYTES": "upper"}, expression: "rx-bytes=upper", want: true},
		{name: "else the key that sorts first wins, however it is typed", record: map[string]any{"rx_bytes": "under", "rxBytes": "camel"}, expression: "RXBYTES=camel", want: true},
		{name: "dashes and underscores are ignored", record: map[string]any{"rx-bytes_total": "x"}, expression: "rxbytestotal=x", want: true},
		{name: "a longer key does not match", record: map[string]any{"rxBytesTotal": "x"}, expression: "rxBytes=x", want: false},
		{name: "a shorter key does not match", record: map[string]any{"rx": "x"}, expression: "rxBytes=x", want: false},
		{name: "keys beyond ASCII", record: map[string]any{"Größe": "x"}, expression: `"größe"`, want: false},
		{name: "nested keys", record: map[string]any{"Up_Link": map[string]any{"device-name": "core"}}, expression: "uplink.deviceName=core", want: true},
		{name: "text beyond ASCII contains", record: map[string]any{"name": "Büro ÄP"}, expression: "name~äp", want: true},
		{name: "text beyond ASCII prefix", record: map[string]any{"name": "Ärger"}, expression: "name^=är", want: true},
		{name: "text beyond ASCII orders", record: map[string]any{"name": "Zebra"}, expression: "name<ärger", want: true},
		{name: "text orders ignoring case", record: map[string]any{"name": "Apple"}, expression: "name<banana", want: true},
		{name: "a prefix orders first", record: map[string]any{"name": "App"}, expression: "name<apple", want: true},
		{name: "equal text is not less", record: map[string]any{"name": "APPLE"}, expression: "name<apple", want: false},
		{name: "equal text is less or equal", record: map[string]any{"name": "APPLE"}, expression: "name<=apple", want: true},
		{name: "contains ignoring case", record: map[string]any{"name": "Living Room AP"}, expression: "name~ROOM", want: true},
		{name: "a needle longer than the text", record: map[string]any{"name": "ap"}, expression: "name~apple", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			parsed, parseErr := filter.Parse(tc.expression)
			if parseErr != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, parseErr)
			}

			// Map order is random; a hundred rounds would expose a lookup
			// that depends on it.
			for range 100 {
				if got := parsed.Match(tc.record); got != tc.want {
					t.Fatalf("Parse(%q).Match() = %v, want %v", tc.expression, got, tc.want)
				}
			}
		})
	}
}

func TestMatchDoesNotAllocate(t *testing.T) {
	record := unitRecord()
	record["uplink"] = map[string]any{"deviceName": "Living Room AP"}
	record["ports"] = []any{map[string]any{"speed_mb": float64(2500)}, map[string]any{"speed_mb": float64(1000)}}

	cases := []struct {
		name       string
		expression string
	}{
		{name: "text equality", expression: "name=HOST-10"},
		{name: "contains and prefix", expression: "name~OST, name^=host"},
		{name: "numbers with units", expression: "rxBytes>5MB, rx_bytes<1GB, txRateBps>=5m"},
		{name: "durations", expression: "uptime>5min, uptime<1h30m, uptimeText>5m"},
		{name: "addresses", expression: "ip>=192.168.1.1, ip<192.168.1.10, ip6>2001:db8::1"},
		{name: "nested paths and lists", expression: "uplink.device-name^=living, ports.speedMb>=2500, addresses!=10.0.0.9"},
		{name: "text ordering", expression: "name>apple, sizeText>1KB"},
		{name: "missing fields", expression: "missing!=x, missing!~y"},
		{name: "free text", expression: "living"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, parseErr := filter.Parse(tc.expression)
			if parseErr != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, parseErr)
			}

			if !parsed.Match(record) {
				t.Fatalf("Parse(%q).Match() = false, want true", tc.expression)
			}

			if allocations := testing.AllocsPerRun(100, func() { parsed.Match(record) }); allocations != 0 {
				t.Errorf("Parse(%q).Match() allocates %v times per record, want 0", tc.expression, allocations)
			}
		})
	}
}
