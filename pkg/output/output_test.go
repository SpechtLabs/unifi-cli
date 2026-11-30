package output_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/output"
)

// errWriter fails every write.
type errWriter struct{}

func (errWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

type inner struct {
	Label string `json:"label" yaml:"label"`
}

type embedded struct {
	Region string `json:"region" yaml:"region"`
}

type sample struct {
	Name     string            `json:"name" yaml:"displayName"`
	Uptime   time.Duration     `json:"uptime" yaml:"uptime"`
	Optional *time.Duration    `json:"optional,omitempty" yaml:"optional,omitempty"`
	Seen     time.Time         `json:"seen" yaml:"seen"`
	Tags     []string          `json:"tags" yaml:"tags"`
	Empty    []string          `json:"empty,omitempty" yaml:"empty,omitempty"`
	Labels   map[string]string `json:"labels" yaml:"labels"`
	Inner    inner             `json:"inner" yaml:"inner"`
	Pointer  *inner            `json:"pointer" yaml:"pointer"`
	Embedded embedded          `json:"embedded" yaml:",inline"`
	Hidden   string            `json:"-" yaml:"-"`
	Untagged int
	URL      string `json:"url" yaml:"url"`
	private  int
}

func newSample() sample {
	return sample{
		Name:     "true",
		Uptime:   90 * time.Minute,
		Seen:     time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC),
		Tags:     []string{"a", "b"},
		Labels:   map[string]string{"zeta": "1", "alpha": "2"},
		Inner:    inner{Label: "in"},
		Embedded: embedded{Region: "eu"},
		Hidden:   "secret",
		Untagged: 7,
		URL:      "https://example.com/?a=1&b=<2>",
		private:  1,
	}
}

func TestParseFormat(t *testing.T) {
	cases := []struct {
		name    string
		value   string
		want    output.Format
		wantErr bool
	}{
		{name: "text", value: "text", want: output.Text},
		{name: "empty defaults to text", value: "", want: output.Text},
		{name: "table alias", value: "table", want: output.Text},
		{name: "wide", value: "wide", want: output.Wide},
		{name: "json", value: "json", want: output.JSON},
		{name: "yaml", value: "yaml", want: output.YAML},
		{name: "yml alias", value: "yml", want: output.YAML},
		{name: "case and space", value: "  JSON ", want: output.JSON},
		{name: "unknown", value: "xml", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := output.ParseFormat(tc.value)
			if tc.wantErr {
				assertUnknownFormat(t, err, tc.value)

				return
			}

			if err != nil {
				t.Fatalf("ParseFormat(%q) failed: %v", tc.value, err)
			}

			if got != tc.want {
				t.Errorf("ParseFormat(%q) = %q, want %q", tc.value, got, tc.want)
			}
		})
	}
}

func assertUnknownFormat(t *testing.T, err humane.Error, value string) {
	t.Helper()

	if err == nil {
		t.Fatalf("ParseFormat(%q) succeeded, want an error", value)
	}

	var unknown output.UnknownFormatError
	if !errors.As(err, &unknown) || unknown.Value != value {
		t.Errorf("cause = %#v, want UnknownFormatError{%q}", unknown, value)
	}

	advice := strings.Join(err.Advice(), " ")

	if !strings.Contains(advice, "text, wide, json, yaml") {
		t.Errorf("advice %q does not list the valid formats", advice)
	}
}

func TestFormats(t *testing.T) {
	want := []string{"text", "wide", "json", "yaml"}
	if got := output.Formats(); !slices.Equal(got, want) {
		t.Errorf("Formats() = %v, want %v", got, want)
	}

	for _, name := range output.Formats() {
		if _, err := output.ParseFormat(name); err != nil {
			t.Errorf("Formats() lists %q, which ParseFormat rejects: %v", name, err)
		}
	}
}

func TestStructured(t *testing.T) {
	cases := []struct {
		format output.Format
		want   bool
	}{
		{format: output.Text, want: false},
		{format: output.Wide, want: false},
		{format: output.JSON, want: true},
		{format: output.YAML, want: true},
		{format: output.Format("bogus"), want: false},
	}

	for _, tc := range cases {
		t.Run(tc.format.String(), func(t *testing.T) {
			if got := tc.format.Structured(); got != tc.want {
				t.Errorf("Structured() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestWriteJSON(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  string
	}{
		{name: "object", value: map[string]any{"b": 1, "a": "x"}, want: "{\n  \"a\": \"x\",\n  \"b\": 1\n}\n"},
		{name: "no html escaping", value: "a<b>&c", want: "\"a<b>&c\"\n"},
		{name: "nil", value: nil, want: "null\n"},
		{name: "struct tags", value: inner{Label: "x"}, want: "{\n  \"label\": \"x\"\n}\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buffer := &bytes.Buffer{}
			if err := output.WriteJSON(buffer, tc.value); err != nil {
				t.Fatalf("WriteJSON failed: %v", err)
			}

			if got := buffer.String(); got != tc.want {
				t.Errorf("WriteJSON wrote %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWriteYAML(t *testing.T) {
	duration := 2 * time.Second
	withOptional := newSample()
	withOptional.Optional = &duration
	withOptional.Pointer = &inner{Label: "ptr"}

	cases := []struct {
		name  string
		value any
		want  string
	}{
		{
			name:  "struct with tags and durations",
			value: newSample(),
			want: strings.Join([]string{
				`displayName: "true"`,
				`uptime: 1h30m0s`,
				`seen: 2026-11-30T12:00:00Z`,
				`tags:`,
				`  - a`,
				`  - b`,
				`labels:`,
				`  alpha: "2"`,
				`  zeta: "1"`,
				`inner:`,
				`  label: in`,
				`pointer: null`,
				`region: eu`,
				`untagged: 7`,
				`url: https://example.com/?a=1&b=<2>`,
				``,
			}, "\n"),
		},
		{
			name:  "pointer to struct with optional duration",
			value: &withOptional,
			want: strings.Join([]string{
				`displayName: "true"`,
				`uptime: 1h30m0s`,
				`optional: 2s`,
				`seen: 2026-11-30T12:00:00Z`,
				`tags:`,
				`  - a`,
				`  - b`,
				`labels:`,
				`  alpha: "2"`,
				`  zeta: "1"`,
				`inner:`,
				`  label: in`,
				`pointer:`,
				`  label: ptr`,
				`region: eu`,
				`untagged: 7`,
				`url: https://example.com/?a=1&b=<2>`,
				``,
			}, "\n"),
		},
		{name: "bare duration", value: 5 * time.Minute, want: "5m0s\n"},
		{name: "durations in a map of slices", value: map[string][]time.Duration{"d": {time.Second}}, want: "d:\n  - 1s\n"},
		{name: "nil", value: nil, want: "null\n"},
		{name: "empty slice", value: []string{}, want: "[]\n"},
		{name: "generic map", value: map[string]any{"n": 1, "ok": true, "list": []any{"x", 2.5}}, want: "list:\n  - x\n  - 2.5\n\"n\": 1\nok: true\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buffer := &bytes.Buffer{}
			if err := output.WriteYAML(buffer, tc.value); err != nil {
				t.Fatalf("WriteYAML failed: %v", err)
			}

			if got := buffer.String(); got != tc.want {
				t.Errorf("WriteYAML wrote:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

func TestWriteDocuments(t *testing.T) {
	values := []any{inner{Label: "one"}, inner{Label: "two"}}

	cases := []struct {
		name   string
		format output.Format
		values []any
		want   string
	}{
		{name: "yaml stream", format: output.YAML, values: values, want: "label: one\n---\nlabel: two\n"},
		{name: "yaml single", format: output.YAML, values: values[:1], want: "label: one\n"},
		{name: "yaml none", format: output.YAML, values: nil, want: ""},
		{name: "json array", format: output.JSON, values: values, want: "[\n  {\n    \"label\": \"one\"\n  },\n  {\n    \"label\": \"two\"\n  }\n]\n"},
		{name: "json none", format: output.JSON, values: nil, want: "[]\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buffer := &bytes.Buffer{}
			if err := output.WriteDocuments(buffer, tc.format, tc.values); err != nil {
				t.Fatalf("WriteDocuments failed: %v", err)
			}

			if got := buffer.String(); got != tc.want {
				t.Errorf("WriteDocuments wrote %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWriteDocumentsUnstructured(t *testing.T) {
	for _, format := range []output.Format{output.Text, output.Wide} {
		t.Run(format.String(), func(t *testing.T) {
			err := output.WriteDocuments(&bytes.Buffer{}, format, []any{1})
			if err == nil {
				t.Fatal("WriteDocuments succeeded, want an error")
			}

			var unstructured output.UnstructuredFormatError
			if !errors.As(err, &unstructured) || unstructured.Format != format {
				t.Errorf("cause = %#v, want UnstructuredFormatError{%q}", unstructured, format)
			}

			if advice := strings.Join(err.Advice(), " "); !strings.Contains(advice, "--output json") {
				t.Errorf("advice %q does not name a structured format", advice)
			}
		})
	}
}

func TestWriteErrors(t *testing.T) {
	cases := []struct {
		name  string
		write func() humane.Error
	}{
		{name: "json writer fails", write: func() humane.Error { return output.WriteJSON(errWriter{}, 1) }},
		{name: "json value unsupported", write: func() humane.Error { return output.WriteJSON(&bytes.Buffer{}, make(chan int)) }},
		{name: "yaml writer fails", write: func() humane.Error { return output.WriteYAML(errWriter{}, 1) }},
		{name: "yaml stream writer fails", write: func() humane.Error {
			return output.WriteDocuments(errWriter{}, output.YAML, []any{1})
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.write()
			if err == nil {
				t.Fatal("write succeeded, want an error")
			}

			if len(err.Advice()) == 0 {
				t.Error("error carries no advice")
			}
		})
	}
}
