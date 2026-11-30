package unifi_test

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
)

// logCapture keeps what reaches the application log at its default level.
type logCapture struct {
	mutex sync.Mutex
	lines []logLine
}

type logLine struct {
	level slog.Level
	text  string
}

func (capture *logCapture) Enabled(_ context.Context, level slog.Level) bool {
	return level >= slog.LevelInfo
}

func (capture *logCapture) Handle(_ context.Context, record slog.Record) error {
	text := record.Message

	record.Attrs(func(attribute slog.Attr) bool {
		text += " " + attribute.Key + "=" + attribute.Value.String()

		return true
	})

	capture.mutex.Lock()
	defer capture.mutex.Unlock()

	capture.lines = append(capture.lines, logLine{level: record.Level, text: text})

	return nil
}

func (capture *logCapture) WithAttrs([]slog.Attr) slog.Handler { return capture }

func (capture *logCapture) WithGroup(string) slog.Handler { return capture }

// count returns how many lines of at least the given level contain text.
func (capture *logCapture) count(level slog.Level, text string) int {
	capture.mutex.Lock()
	defer capture.mutex.Unlock()

	matches := 0

	for _, line := range capture.lines {
		if line.level >= level && strings.Contains(line.text, text) {
			matches++
		}
	}

	return matches
}

func (capture *logCapture) dump() string {
	capture.mutex.Lock()
	defer capture.mutex.Unlock()

	var text strings.Builder
	for _, line := range capture.lines {
		text.WriteString(line.level.String() + " " + line.text + "\n")
	}

	return text.String()
}

// refresh does what one dashboard refresh and one port action do.
func refresh(t *testing.T, client *unifi.Client, site api.Site) {
	t.Helper()

	if _, err := client.Devices(t.Context(), site); err != nil {
		t.Fatalf("Devices() error = %v", err)
	}

	if _, err := client.Clients(t.Context(), site); err != nil {
		t.Fatalf("Clients() error = %v", err)
	}

	if _, err := client.Events(t.Context(), site, api.EventQuery{}); err != nil {
		t.Fatalf("Events() error = %v", err)
	}
}

func TestMissingEndpointsDoNotFillTheLog(t *testing.T) {
	t.Parallel()

	t.Run("an official-only controller is announced once per endpoint", func(t *testing.T) {
		t.Parallel()

		// No v2 system log, and of the internal API only the legacy event
		// list: every enrichment misses on every call.
		fixture := newFixture(t,
			mockcontroller.WithFailure("/v2/", http.StatusNotFound),
			mockcontroller.WithFailure("/api/s/default/stat/device", http.StatusNotFound),
			mockcontroller.WithFailure("/api/s/default/stat/sta", http.StatusNotFound),
			mockcontroller.WithFailure("/api/s/default/rest/", http.StatusMethodNotAllowed),
		)

		logs := &logCapture{}
		client := fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithCacheTTL(0), unifi.WithLogger(slog.New(logs)))

		for range 4 {
			refresh(t, client, fixture.site)
		}

		if warnings := logs.count(slog.LevelWarn, ""); warnings != 0 {
			t.Errorf("%d warnings or errors for endpoints the controller simply lacks:\n%s", warnings, logs.dump())
		}

		announced := []string{
			"the controller does not serve the internal device API; using the official API",
			"the controller does not serve the internal client API; using the official API",
			"the controller does not serve the known-clients list; using the connected clients only",
			"the controller does not serve the system log; using the legacy event list",
		}

		for _, line := range announced {
			if got := logs.count(slog.LevelInfo, line); got != 1 {
				t.Errorf("%q logged %d times in four refreshes, want once:\n%s", line, got, logs.dump())
			}
		}

		if logs.count(slog.LevelInfo, "request failed") != 0 {
			t.Errorf("an expected miss was logged as a failed request:\n%s", logs.dump())
		}
	})

	t.Run("a second client announces again, a healthy controller never", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		logs := &logCapture{}

		refresh(t, fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithLogger(slog.New(logs))), fixture.site)

		if logs.count(slog.LevelInfo, "") != 0 {
			t.Errorf("a healthy controller left lines at info:\n%s", logs.dump())
		}

		fixture.mock.InjectFailure("/v2/", http.StatusNotFound)

		for range 2 {
			client := fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithLogger(slog.New(logs)))

			for range 2 {
				if _, err := client.Events(t.Context(), fixture.site, api.EventQuery{}); err != nil {
					t.Fatal(err)
				}
			}
		}

		if got := logs.count(slog.LevelInfo, "does not serve the system log"); got != 2 {
			t.Errorf("announced %d times for two clients, want once each:\n%s", got, logs.dump())
		}
	})

	t.Run("a failing endpoint is still a warning every time", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t, mockcontroller.WithFailure("/api/s/default/stat/device", http.StatusInternalServerError))
		logs := &logCapture{}
		client := fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithCacheTTL(0), unifi.WithLogger(slog.New(logs)))

		for range 3 {
			if _, err := client.Devices(t.Context(), fixture.site); err != nil {
				t.Fatal(err)
			}
		}

		if got := logs.count(slog.LevelWarn, "the internal device API is unavailable; using the official API"); got != 3 {
			t.Errorf("%d warnings for 3 failing calls:\n%s", got, logs.dump())
		}

		if got := logs.count(slog.LevelError, "request failed"); got != 3 || logs.count(slog.LevelError, "status=500") != 3 {
			t.Errorf("%d failed-request errors for 3 failing calls:\n%s", got, logs.dump())
		}

		if logs.count(slog.LevelInfo, "does not serve") != 0 {
			t.Errorf("a server error was announced as a missing endpoint:\n%s", logs.dump())
		}
	})

	t.Run("a miss without a fallback is still a failure", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		fixture.mock.InjectFailure("/integration/v1/sites/"+fixture.site.ID+"/devices", http.StatusNotFound)

		logs := &logCapture{}
		client := fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithLogger(slog.New(logs)))

		if _, err := client.Devices(t.Context(), fixture.site); err == nil {
			t.Fatal("Devices() succeeded without the official device list")
		}

		if got := logs.count(slog.LevelWarn, "request failed"); got != 1 || logs.count(slog.LevelWarn, "status=404") != 1 {
			t.Errorf("%d failure lines for a required endpoint that is missing:\n%s", got, logs.dump())
		}
	})

	t.Run("actions fall back quietly", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		core := fixture.device("Core Switch")
		fixture.mock.InjectFailure("/integration/v1/sites/"+fixture.site.ID+"/devices/", http.StatusNotFound)

		logs := &logCapture{}
		client := fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithLogger(slog.New(logs)))

		for range 2 {
			if err := client.CyclePort(t.Context(), fixture.site, core, 9); err != nil {
				t.Fatalf("CyclePort() error = %v", err)
			}

			if err := client.DeviceAction(t.Context(), fixture.site, core, api.DeviceActionRestart); err != nil {
				t.Fatalf("DeviceAction() error = %v", err)
			}
		}

		if logs.count(slog.LevelWarn, "") != 0 || logs.count(slog.LevelInfo, "does not serve the official port action; using the internal API") != 1 ||
			logs.count(slog.LevelInfo, "does not serve the official restart action; using the internal API") != 1 {
			t.Errorf("log after two port cycles and two restarts:\n%s", logs.dump())
		}
	})
}
