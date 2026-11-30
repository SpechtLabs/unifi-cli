package dashboard_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/dashboard"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
)

// build returns the commands under test.
func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{dashboard.NewCommand(dashboard.WithApp(application))}
}

func TestDashboardOnce(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		columns    string
		wantStdout []string
		notStdout  []string
		wantCode   int
		wantStderr []string
	}{
		{
			name:       "a pipe draws one frame",
			args:       []string{"dashboard"},
			columns:    "140",
			wantStdout: []string{"UniFi Network", "home · Default", "Health", "Internet", "Traffic", "Top Clients", "Air View", "Devices", "Events", "Nordlicht Fiber", "Dream Machine Pro Max"},
			notStdout:  []string{"\x1b[?1049h", "q quit"},
		},
		{name: "alias and once", args: []string{"dash", "--once"}, wantStdout: []string{"Traffic", "Devices"}},
		{
			name:       "only the named widgets",
			args:       []string{"dashboard", "--once", "--widget", "traffic", "--widget", "wans"},
			wantStdout: []string{"Traffic", "Download", "WANs", "Polarnetz"},
			notStdout:  []string{"Health", "Devices"},
		},
		{name: "narrow terminal", args: []string{"dashboard"}, columns: "50", wantStdout: []string{"Health", "Events"}},
		{name: "another site", args: []string{"dashboard", "--site", "Lake House"}, wantStdout: []string{"home · Lake House"}},
		{name: "cloud account has ISP metrics", args: []string{"dashboard", "--context", clitest.ContextCloud, "--widget", "isp"}, wantStdout: []string{"Site Manager"}},
		{name: "local account says so", args: []string{"dashboard", "--widget", "isp"}, wantStdout: []string{"ISP"}, notStdout: []string{"Site Manager · 24h"}},
		{name: "widget catalog", args: []string{"dashboard", "--list-widgets"}, wantStdout: []string{"TYPE", "DESCRIPTION", "OPTIONS", "traffic", "top-clients", "air-view", "limit"}},
		{
			name:       "unknown widget",
			args:       []string{"dashboard", "--widget", "trafffic"},
			wantCode:   1,
			wantStderr: []string{`"trafffic" is not a widget type.`, "traffic", "--list-widgets"},
		},
		{
			name:       "invalid refresh",
			args:       []string{"dashboard", "--refresh", "soon"},
			wantCode:   1,
			wantStderr: []string{`"soon" is not a valid refresh interval`, "5s"},
		},
		{
			name:       "watch needs a terminal",
			args:       []string{"dashboard", "--watch"},
			wantCode:   1,
			wantStderr: []string{"needs a terminal", "without `--watch`"},
		},
		{name: "arguments are rejected", args: []string{"dashboard", "now"}, wantCode: 1, wantStderr: []string{"now"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			if tc.columns != "" {
				env.Environment["COLUMNS"] = tc.columns
			}

			result := env.RunCommands(t, build, tc.args...)

			if result.Code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", result.Code, tc.wantCode, result.Stdout, result.Stderr)
			}

			for _, want := range tc.wantStdout {
				if !strings.Contains(result.Stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}

			for _, unwanted := range tc.notStdout {
				if strings.Contains(result.Stdout, unwanted) {
					t.Errorf("stdout contains %q:\n%s", unwanted, result.Stdout)
				}
			}

			for _, want := range tc.wantStderr {
				if !strings.Contains(result.Stderr, want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}

			if tc.columns == "50" {
				componenttest.AssertFits(t, strings.TrimRight(result.Stdout, "\n"), 50)
			}
		})
	}
}

func TestDashboardStructuredOutput(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	result := env.RunCommands(t, build, "dashboard", "--output", "json")
	if result.Code != 0 {
		t.Fatalf("exit code = %d\n%s", result.Code, result.Stderr)
	}

	var snapshot struct {
		Context string `json:"context"`
		Site    struct {
			Name string `json:"name"`
		} `json:"site"`
		Controller struct {
			ApplicationVersion string `json:"applicationVersion"`
		} `json:"controller"`
		Stats struct {
			WANs     []map[string]any `json:"wans"`
			Download []map[string]any `json:"download"`
		} `json:"stats"`
		Devices []map[string]any `json:"devices"`
		Clients []map[string]any `json:"clients"`
		Events  []map[string]any `json:"events"`
		Cloud   bool             `json:"cloud"`
	}

	if decodeErr := json.Unmarshal([]byte(result.Stdout), &snapshot); decodeErr != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", decodeErr, result.Stdout)
	}

	if snapshot.Context != clitest.ContextHome || snapshot.Site.Name != "Default" || snapshot.Controller.ApplicationVersion == "" || snapshot.Cloud {
		t.Errorf("unexpected identity: %+v", snapshot)
	}

	if len(snapshot.Devices) == 0 || len(snapshot.Clients) == 0 || len(snapshot.Events) == 0 || len(snapshot.Stats.WANs) == 0 || len(snapshot.Stats.Download) == 0 {
		t.Errorf("the snapshot lacks data: %d devices, %d clients, %d events, %d wans", len(snapshot.Devices), len(snapshot.Clients), len(snapshot.Events), len(snapshot.Stats.WANs))
	}

	yaml := env.RunCommands(t, build, "dashboard", "-o", "yaml")
	if yaml.Code != 0 || !strings.Contains(yaml.Stdout, "context: home") || strings.Contains(yaml.Stdout, "╭") {
		t.Errorf("yaml output is wrong (code %d):\n%.400s", yaml.Code, yaml.Stdout)
	}

	catalog := env.RunCommands(t, build, "dashboard", "--list-widgets", "-o", "json")

	var entries []struct {
		Type    string           `json:"type"`
		Options []map[string]any `json:"options"`
	}

	if decodeErr := json.Unmarshal([]byte(catalog.Stdout), &entries); decodeErr != nil || len(entries) < 15 || entries[0].Type != "health" {
		t.Errorf("the widget catalog is not the expected JSON (%v): %.300s", decodeErr, catalog.Stdout)
	}
}

func TestDashboardUnknownContext(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	result := env.RunCommands(t, build, "dashboard", "--context", "missing")
	if result.Code != 1 || !strings.Contains(result.Stderr, "missing") {
		t.Errorf("an unknown context must fail with advice (code %d):\n%s", result.Code, result.Stderr)
	}
}

func TestDashboardWidgetNarrowsStructuredOutput(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	full := env.RunCommands(t, build, "dashboard", "--output", "json")
	result := env.RunCommands(t, build, "dashboard", "--widget", "wans", "--widget", "events", "--output", "json")

	if result.Code != 0 {
		t.Fatalf("exit code = %d\n%s", result.Code, result.Stderr)
	}

	var extract map[string]json.RawMessage
	if decodeErr := json.Unmarshal([]byte(result.Stdout), &extract); decodeErr != nil {
		t.Fatalf("stdout is not JSON: %v", decodeErr)
	}

	for _, want := range []string{"context", "site", "fetchedAt", "stats", "events"} {
		if _, present := extract[want]; !present {
			t.Errorf("the extract lacks %q", want)
		}
	}

	for _, unwanted := range []string{"devices", "clients", "isp", "controller"} {
		if _, present := extract[unwanted]; present {
			t.Errorf("the extract carries %q, which no requested widget uses", unwanted)
		}
	}

	if len(result.Stdout) >= len(full.Stdout) {
		t.Errorf("the extract (%d bytes) is not smaller than the full snapshot (%d bytes)", len(result.Stdout), len(full.Stdout))
	}

	text := env.RunCommands(t, build, "dashboard", "--widget", "text", "-o", "yaml")
	if text.Code != 0 || !strings.Contains(text.Stdout, "site:") || strings.Contains(text.Stdout, "devices:") {
		t.Errorf("a widget without sources must emit only the envelope (code %d):\n%.300s", text.Code, text.Stdout)
	}
}

func TestDashboardAdHocWidgetsWrap(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	env.Environment["COLUMNS"] = "120"

	result := env.RunCommands(t, build, "dashboard", "--once",
		"--widget", "wans", "--widget", "poe", "--widget", "networks", "--widget", "wifi-experience", "--widget", "top-apps", "--widget", "ports")
	if result.Code != 0 {
		t.Fatalf("exit code = %d\n%s", result.Code, result.Stderr)
	}

	for _, title := range []string{"─ WANs ", "─ PoE ", "─ Networks ", "─ WiFi Experience ", "─ Top Applications ", "─ Ports "} {
		if !strings.Contains(result.Stdout, title) {
			t.Errorf("the title %q is missing or truncated:\n%s", title, result.Stdout)
		}
	}

	componenttest.AssertFits(t, strings.TrimRight(result.Stdout, "\n"), 120)
}
