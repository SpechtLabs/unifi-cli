package devices_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/devices"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/events"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/ports"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/users"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// subjects builds the subjects under test.
func subjects(application *app.App) []*cobra.Command {
	return []*cobra.Command{
		devices.NewCommand(devices.WithApp(application)),
		ports.NewCommand(ports.WithApp(application)),
		events.NewCommand(events.WithApp(application)),
		users.NewCommand(users.WithApp(application)),
	}
}

// run executes `unifi <args>` against the environment's mock controller.
func run(t *testing.T, env *clitest.Env, args ...string) clitest.Result {
	t.Helper()

	return env.RunCommands(t, subjects, args...)
}

// decode parses a command's JSON output.
func decode(t *testing.T, result clitest.Result, into any) {
	t.Helper()

	if result.Code != 0 {
		t.Fatalf("the command failed with exit code %d:\n%s", result.Code, result.Stderr)
	}

	if decodeErr := json.Unmarshal([]byte(result.Stdout), into); decodeErr != nil {
		t.Fatalf("the output is not the expected JSON: %v\n%s", decodeErr, result.Stdout)
	}
}

// expect checks a result's exit code and that its output holds every wanted
// text: stdout on success, stderr on failure.
func expect(t *testing.T, result clitest.Result, wantCode int, wants ...string) {
	t.Helper()

	if result.Code != wantCode {
		t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", result.Code, wantCode, result.Stdout, result.Stderr)
	}

	stream := result.Stdout
	if wantCode != 0 {
		stream = result.Stderr
	}

	// Long messages wrap; compare with whitespace collapsed.
	flat := strings.Join(strings.Fields(stream), " ")

	for _, want := range wants {
		if !strings.Contains(flat, want) {
			t.Errorf("the output lacks %q:\n%s", want, stream)
		}
	}
}

// splitLines splits output into lines without trailing space.
func splitLines(output string) []string {
	lines := strings.Split(output, "\n")
	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " ")
	}

	return lines
}
