package topology_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/topology"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// build returns the commands under test.
func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{topology.NewCommand(topology.WithApp(application))}
}

func TestTopology(t *testing.T) {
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
			name:       "diagram",
			args:       []string{"topology"},
			columns:    "160",
			wantStdout: []string{"Nordlicht Fiber", "Dream Machine Pro Max", "Core Switch", "10 GbE · port 11", "AP Hallway Mesh", "mesh", "╭", "9 devices"},
			notStdout:  []string{"Gaming PC"},
		},
		{name: "alias with clients", args: []string{"topo", "--clients"}, columns: "220", wantStdout: []string{"14 clients", "Gaming PC", "+ 11 more"}},
		{name: "narrow falls back to indented", args: []string{"topology"}, columns: "70", wantStdout: []string{"├──┤", "Core Switch"}},
		{name: "tree layout", args: []string{"topology", "--layout", "tree"}, wantStdout: []string{"└─ Dream Machine Pro Max", "Internet"}, notStdout: []string{"╭"}},
		{name: "another site", args: []string{"topology", "--site", "Lake House"}, wantStdout: []string{"devices"}},
		{name: "unknown layout", args: []string{"topology", "--layout", "radial"}, wantCode: 1, wantStderr: []string{`"radial" is not a topology layout.`, "auto, diagram, tree"}},
		{name: "watch needs a terminal", args: []string{"topology", "--watch"}, wantCode: 1, wantStderr: []string{"needs a terminal"}},
		{name: "arguments are rejected", args: []string{"topology", "now"}, wantCode: 1, wantStderr: []string{"now"}},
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
		})
	}
}

func TestTopologyJSON(t *testing.T) {
	t.Parallel()

	type node struct {
		Device *struct {
			Name string `json:"name"`
		} `json:"device"`
		Client *struct {
			Name string `json:"name"`
		} `json:"client"`
		Children []node `json:"children"`
	}

	var tree struct {
		Roots []node `json:"roots"`
	}

	result := clitest.New(t).RunCommands(t, build, "topology", "--clients", "--output", "json")
	if result.Code != 0 {
		t.Fatalf("exit code = %d\n%s", result.Code, result.Stderr)
	}

	if decodeErr := json.Unmarshal([]byte(result.Stdout), &tree); decodeErr != nil {
		t.Fatalf("stdout is not JSON: %v\n%.300s", decodeErr, result.Stdout)
	}

	if len(tree.Roots) == 0 || tree.Roots[0].Device == nil || tree.Roots[0].Device.Name != "Dream Machine Pro Max" {
		t.Fatalf("the first root is not the gateway: %.300s", result.Stdout)
	}

	core := tree.Roots[0].Children[0]
	if core.Device == nil || core.Device.Name != "Core Switch" {
		t.Fatalf("the gateway's child is not the core switch")
	}

	clients := 0

	for _, child := range core.Children {
		if child.Client != nil {
			clients++
		}
	}

	if clients == 0 {
		t.Error("--clients did not attach the clients to the core switch")
	}
}
