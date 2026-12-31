package export_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/export"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/networks"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{
		export.NewCommand(export.WithApp(application)),
		networks.NewCommand(networks.WithApp(application)),
	}
}

func TestExport(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "prints a YAML stream led by a header",
			steps: []resourcetest.Step{
				{
					Args: []string{"export", "networks"},
					WantStdout: []string{
						"# unifi-cli export\n# Site:       Default\n# Controller: udm (UniFi Network ", "# Objects:    6\n",
						"---\napiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Network\nmetadata:\n  name: Default\nspec:\n", "vlanId: 20",
					},
					NotStdout: []string{"WifiBroadcast", "  id:", "  site:", "\n  name: IoT\n  ", "Exported:"},
				},
			},
		},
		{
			name: "accepts kinds by kind, plural and singular",
			steps: []resourcetest.Step{
				{Args: []string{"export", "Network", "wifi-broadcasts", "firewall zone"}, WantStdout: []string{"kind: Network", "kind: WifiBroadcast", "kind: FirewallZone"}, NotStdout: []string{"kind: FirewallPolicy", "kind: Setting"}},
				{Args: []string{"export", "bogus"}, WantCode: support.ExitError, WantStderr: []string{`"bogus" is not a known kind.`, "Use one of: networks, wifi"}},
			},
		},
		{
			name: "accepts a kind by its command, too",
			steps: []resourcetest.Step{
				{Args: []string{"export", "wifi", "firewall policies", "traffic-lists", "WIFIBROADCAST"}, WantStdout: []string{"kind: WifiBroadcast", "kind: FirewallPolicy", "kind: TrafficMatchingList"}, NotStdout: []string{"kind: Network"}},
				{Args: []string{"export", "port forwards", "Port-Profiles", "vpn site-to-site", "known clients"}, WantStdout: []string{"kind: PortForward", "kind: PortProfile", "kind: SiteToSiteVPN", "kind: KnownClient"}},
				{Args: []string{"export", "wan", "ssids", "pf", "vlans", "fw policy", "vpn-s2s"}, WantStdout: []string{"kind: Internet", "kind: WifiBroadcast", "kind: PortForward", "kind: Network", "kind: FirewallPolicy", "kind: SiteToSiteVPN"}},
				{Args: []string{"export", "port forward rules"}, WantCode: support.ExitError, WantStderr: []string{`"port forward rules" is not a known kind.`, "port-forwards", "firewall-policies", "wifi"}},
				{Args: []string{"export", "--help"}, WantStdout: []string{"not portable to another site"}, NotStdout: []string{"Lake House"}},
			},
		},
		{
			name: "exports everything by default",
			steps: []resourcetest.Step{
				{Args: []string{"export"}, WantStdout: []string{"kind: Network", "kind: WifiBroadcast", "kind: FirewallPolicy", "kind: PortProfile", "kind: TrafficRule", "kind: Setting", "kind: VPNServer"}},
			},
		},
		{
			name: "keeps IDs and sites on request",
			steps: []resourcetest.Step{
				{Args: []string{"export", "networks", "--keep-ids"}, WantStdout: []string{"  id: "}},
				{Args: []string{"export", "networks", "--all-sites"}, WantStdout: []string{"# Sites:      Default, Lake House", "  site: Default", "  site: Lake House"}},
			},
		},
		{
			name: "refuses a file and a directory together",
			steps: []resourcetest.Step{
				{Args: []string{"export", "--file", "a.yaml", "--dir", "b"}, WantCode: support.ExitError, WantStderr: []string{"file", "dir"}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			resourcetest.Run(t, clitest.New(t), build, tc.steps...)
		})
	}
}

func TestExportJSON(t *testing.T) {
	t.Parallel()

	result := clitest.New(t).RunCommands(t, build, "export", "networks", "wifi-broadcasts", "--output", "json")
	if result.Code != support.ExitOK {
		t.Fatalf("export failed: %s", result.Stderr)
	}

	var manifests []api.Manifest
	if decodeErr := json.Unmarshal([]byte(result.Stdout), &manifests); decodeErr != nil {
		t.Fatalf("the JSON export is not a bare array of manifests: %v\n%s", decodeErr, result.Stdout)
	}

	names := make([]string, 0, len(manifests))
	for _, manifest := range manifests {
		names = append(names, string(manifest.Kind)+"/"+manifest.Metadata.Name)
	}

	want := []string{
		"Network/Default", "Network/Guest", "Network/IoT", "Network/Management", "Network/Servers", "Network/Trusted",
		"WifiBroadcast/Nordlicht", "WifiBroadcast/Nordlicht Guest", "WifiBroadcast/Nordlicht IoT",
	}
	if !slices.Equal(names, want) {
		t.Errorf("exported %v, want %v", names, want)
	}
}

func TestExportToFile(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	path := filepath.Join(t.TempDir(), "backup", "site.yaml")

	result := env.RunCommands(t, build, "export", "networks", "--file", path)
	// The notice is a diagnostic: stdout stays empty for whoever pipes it.
	if result.Code != support.ExitOK || !strings.Contains(result.Stderr, "Exported 6 objects to "+path) || result.Stdout != "" {
		t.Fatalf("exit code %d\nstdout: %s\nstderr: %s", result.Code, result.Stdout, result.Stderr)
	}

	content, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}

	if stdout := env.RunCommands(t, build, "export", "networks"); string(content) != stdout.Stdout {
		t.Errorf("the file differs from what the export prints:\n%s", content)
	}

	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("the export is readable by others: %v", info.Mode().Perm())
	}
}

func TestExportToDirectory(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	directory := t.TempDir()

	tree := func() map[string]string {
		files := map[string]string{}

		walkErr := filepath.WalkDir(directory, func(path string, entry os.DirEntry, entryErr error) error {
			if entryErr != nil || entry.IsDir() {
				return entryErr
			}

			content, readErr := os.ReadFile(path)
			relative, _ := filepath.Rel(directory, path)
			files[filepath.ToSlash(relative)] = string(content)

			return readErr
		})
		if walkErr != nil {
			t.Fatal(walkErr)
		}

		return files
	}

	result := env.RunCommands(t, build, "export", "networks", "wifi-broadcasts", "settings", "--dir", directory, "--all-sites")
	if result.Code != support.ExitOK || !strings.Contains(result.Stderr, "files below "+directory) || result.Stdout != "" {
		t.Fatalf("exit code %d\nstdout: %s\nstderr: %s", result.Code, result.Stdout, result.Stderr)
	}

	first := tree()

	for _, want := range []string{
		"default/networks/iot.yaml", "default/wifi/nordlicht-guest.yaml", "default/settings/mgmt.yaml",
		"default/settings/super-mgmt.yaml", "lake-house/networks/default.yaml",
	} {
		if _, written := first[want]; !written {
			t.Errorf("the tree lacks %s; it holds %v", want, slices.Sorted(mapKeys(first)))
		}
	}

	iot := first["default/networks/iot.yaml"]
	if !strings.HasPrefix(iot, "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Network\nmetadata:\n  name: IoT\n  site: Default\nspec:\n") {
		t.Errorf("a file of the tree is not a bare manifest:\n%s", iot)
	}

	// A second export writes byte-identical files: a clean diff in git.
	env.RunCommands(t, build, "export", "networks", "wifi-broadcasts", "settings", "--dir", directory, "--all-sites")

	second := tree()
	if len(second) != len(first) {
		t.Fatalf("the second export wrote %d files, the first %d", len(second), len(first))
	}

	for path, content := range first {
		if second[path] != content {
			t.Errorf("%s changed between two exports", path)
		}
	}
}

func mapKeys(files map[string]string) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for path := range files {
			if !yield(path) {
				return
			}
		}
	}
}

func TestExportSkipsUnavailableKinds(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	env.Controller.InjectFailure("/v2/", 404)

	failed := env.RunCommands(t, build, "export")
	if failed.Code != support.ExitError || !strings.Contains(failed.Stderr, "The traffic rules could not be exported.") || !strings.Contains(failed.Stderr, "--skip-unavailable") {
		t.Fatalf("exit code %d\nstderr: %s", failed.Code, failed.Stderr)
	}

	skipped := env.RunCommands(t, build, "export", "--skip-unavailable")
	if skipped.Code != support.ExitOK {
		t.Fatalf("exit code %d\nstderr: %s", skipped.Code, skipped.Stderr)
	}

	if !strings.Contains(skipped.Stderr, "Skipped 4 kinds the controller could not list: TrafficRule, TrafficRoute, ContentFilter, QoSRule.") {
		t.Errorf("stderr does not name the skipped kinds:\n%s", skipped.Stderr)
	}

	if strings.Contains(skipped.Stdout, "Skipped") || strings.Contains(skipped.Stdout, "kind: TrafficRule") || !strings.Contains(skipped.Stdout, "kind: Network") {
		t.Errorf("stdout is not the clean export of the remaining kinds")
	}
}

func TestExportKeepsStdoutForDocuments(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
	}{
		{name: "json to a file", args: []string{"export", "networks", "--output", "json", "--file"}},
		{name: "yaml to a file with secrets", args: []string{"export", "radius-profiles", "--show-secrets", "--file"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "my export.out")

			// A file that others could read before must not stay that way.
			if writeErr := os.WriteFile(path, []byte("old"), 0o644); writeErr != nil {
				t.Fatal(writeErr)
			}

			result := clitest.New(t).RunCommands(t, build, append(tc.args, path)...)
			if result.Code != support.ExitOK || result.Stdout != "" {
				t.Fatalf("exit code %d, stdout %q, stderr %s", result.Code, result.Stdout, result.Stderr)
			}

			if !strings.Contains(result.Stderr, "Exported") || !strings.Contains(result.Stderr, "unifi diff -f '"+path+"'") {
				t.Errorf("stderr lacks the notice with a quoted path:\n%s", result.Stderr)
			}

			info, _ := os.Stat(path)
			if info.Mode().Perm() != 0o600 {
				t.Errorf("the export has the mode %v, want 0600", info.Mode().Perm())
			}
		})
	}
}

func TestExportSkipsOneKindInTheSingular(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	env.Controller.InjectFailure("/v2/api/site/default/trafficroutes", 404)

	result := env.RunCommands(t, build, "export", "--skip-unavailable")
	if result.Code != support.ExitOK || !strings.Contains(result.Stderr, "Skipped 1 kind the controller could not list: TrafficRoute.") {
		t.Errorf("exit code %d, stderr: %s", result.Code, result.Stderr)
	}
}
