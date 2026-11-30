package filter_test

import (
	"errors"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/filter"
)

// sampled is a record type with one field of every kind Check tells apart.
type sampled struct {
	Name      string  `json:"name"`
	SignalDBm int     `json:"signalDbm"`
	Usage     float64 `json:"usage"`
	Online    bool    `json:"online"`
	Note      string  `json:"note,omitempty"`
	Uplink    struct {
		PortIdx int `json:"portIdx"`
	} `json:"uplink"`
}

func TestCheck(t *testing.T) {
	t.Parallel()

	sample, recordErr := filter.Record(sampled{})
	if recordErr != nil {
		t.Fatalf("Record failed: %v", recordErr)
	}

	// A field that is not part of the JSON form can be added by hand.
	sample["uptime"] = time.Duration(0)

	cases := []struct {
		name       string
		expression string
		wantErr    bool
	}{
		{name: "number against a numeric field", expression: "signalDbm<-70"},
		{name: "size against a numeric field", expression: "usage>10MB"},
		{name: "duration against a duration", expression: "uptime>1d"},
		{name: "nested numeric field", expression: "uplink.portIdx>=3"},
		{name: "text ordering against a text field", expression: "name<m"},
		{name: "text equality against a numeric field", expression: "signalDbm=unknown"},
		{name: "contains against a numeric field", expression: "signalDbm~7"},
		{name: "quoted empty value", expression: `name=""`},
		{name: "quoted empty value with single quotes", expression: "name!=''"},
		{name: "free text", expression: "loud"},
		{name: "field the sample does not hold", expression: "note<abc"},
		{name: "empty filter", expression: ""},

		{name: "word against a numeric field", expression: "signalDbm<loud", wantErr: true},
		{name: "word against a float field", expression: "usage>=lots", wantErr: true},
		{name: "word against a nested numeric field", expression: "uplink.portIdx>three", wantErr: true},
		{name: "word against a duration", expression: "uptime>long", wantErr: true},
		{name: "unknown unit", expression: "usage>10parsecs", wantErr: true},
		{name: "bare empty value", expression: "name=", wantErr: true},
		{name: "bare empty value with not equal", expression: "name!=", wantErr: true},
		{name: "bare empty value among other terms", expression: "signalDbm<-70,name=", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			parsed, parseErr := filter.Parse(tc.expression)
			if parseErr != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expression, parseErr)
			}

			checkErr := filter.Check(parsed, sample)
			if !tc.wantErr {
				if checkErr != nil {
					t.Fatalf("Check(%q) failed: %v", tc.expression, checkErr)
				}

				return
			}

			if checkErr == nil {
				t.Fatalf("Check(%q) succeeded, want an error", tc.expression)
			}

			if len(checkErr.Advice()) == 0 {
				t.Errorf("the error carries no advice")
			}

			if _, isValueError := errors.AsType[filter.ValueError](checkErr); !isValueError {
				t.Errorf("the cause of %v is not a ValueError", checkErr)
			}
		})
	}
}
