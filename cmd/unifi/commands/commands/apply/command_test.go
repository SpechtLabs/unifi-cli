package apply_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/apply"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/export"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/networks"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/settings"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
)

const header = "apiVersion: network.unifi.specht-labs.de/v1alpha1\n"

// The manifests the scenarios apply.
const (
	cameras = header + "kind: Network\nmetadata:\n  name: Cameras\nspec:\n  vlanId: 50\n  management: GATEWAY\n  enabled: true\n"
	iot     = header + "kind: Network\nmetadata:\n  name: IoT\nspec:\n  vlanId: 21\n  ipv4Configuration:\n    dhcpConfiguration:\n      leaseTimeSeconds: 3600\n"
	guest   = header + "kind: Network\nmetadata:\n  name: Guest\nspec:\n  vlanId: 30\n"
	lake    = header + "kind: Network\nmetadata:\n  name: Boathouse\n  site: Lake House\nspec:\n  vlanId: 60\n  management: GATEWAY\n  enabled: true\n"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{
		apply.NewCommand(apply.WithApp(application)),
		export.NewCommand(export.WithApp(application)),
		networks.NewCommand(networks.WithApp(application)),
		settings.NewCommand(settings.WithApp(application)),
	}
}

func documents(manifests ...string) string {
	return strings.Join(manifests, "---\n")
}

func TestApply(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "creates and updates, then is idempotent",
			steps: []resourcetest.Step{
				{
					Args: []string{"apply", "-f", "-"}, Stdin: documents(cameras, iot, guest),
					WantStdout: []string{"Site Default", `created  Network "Cameras"`, `updated  Network "IoT"`, "1 created, 1 updated, 1 unchanged"},
					NotStdout:  []string{`"Guest"`},
				},
				{Args: []string{"networks", "get", "Cameras", "--output", "json"}, WantStdout: []string{`"vlanId": 50`}},
				{Args: []string{"networks", "get", "IoT", "--output", "json"}, WantStdout: []string{`"vlanId": 21`, `"leaseTimeSeconds": 3600`, `"domainName": "iot.home.arpa"`}},
				{
					Args: []string{"apply", "-f", "-"}, Stdin: documents(cameras, iot, guest),
					WantStdout: []string{"Nothing to change: 3 objects unchanged."}, NotStdout: []string{"Site Default"},
				},
				{
					Args: []string{"apply", "-f", "-", "--output", "wide"}, Stdin: documents(cameras, iot, guest),
					WantStdout: []string{`unchanged  Network "Cameras"`, `unchanged  Network "Guest"`},
				},
			},
		},
		{
			name: "a dry run shows the plan and changes nothing",
			steps: []resourcetest.Step{
				{
					Args: []string{"apply", "-f", "-", "--dry-run"}, Stdin: documents(cameras, iot),
					WantStdout: []string{`+ create  Network "Cameras"`, `~ update  Network "IoT"`, "vlanId: 20", "21", "1 to create, 1 to update", "Dry run: nothing was changed."},
				},
				{Args: []string{"networks", "get", "Cameras"}, WantCode: support.ExitError},
				{Args: []string{"networks", "get", "IoT", "--output", "json"}, WantStdout: []string{`"vlanId": 20`}},
			},
		},
		{
			name: "prune deletes what no manifest names, after confirmation",
			steps: []resourcetest.Step{
				{
					Args: []string{"apply", "-f", "-", "--prune"}, Stdin: documents(iot, guest), WantCode: support.ExitError,
					WantStderr: []string{`- delete  Network "Servers"`, `- delete  Network "Trusted"`, "3 to delete", "needs confirmation", "--yes"},
				},
				{Args: []string{"networks", "get", "Servers"}, WantStdout: []string{"Servers"}},
				{Args: []string{"networks", "get", "IoT", "--output", "json"}, WantStdout: []string{`"vlanId": 20`}},
				{
					Args: []string{"apply", "-f", "-", "--prune", "--yes"}, Stdin: documents(iot, guest),
					WantStdout: []string{`updated  Network "IoT"`, `deleted  Network "Servers"`, "1 updated, 3 deleted, 1 unchanged"},
				},
				{Args: []string{"apply", "-f", "-", "--prune", "--yes"}, Stdin: documents(iot, guest), WantStdout: []string{"Nothing to change: 2 objects unchanged."}, NotStdout: []string{"Site Default"}},
				{Args: []string{"networks", "get"}, WantStdout: []string{"IoT", "Guest", "Default"}, NotStdout: []string{"Servers", "Trusted", "Management"}},
			},
		},
		{
			name: "prune without anything to delete needs no confirmation",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "delete", "Trusted", "Servers", "Management", "--yes"}},
				{Args: []string{"apply", "-f", "-", "--prune"}, Stdin: documents(iot, guest), WantStdout: []string{`updated  Network "IoT"`, "1 updated, 1 unchanged"}},
			},
		},
		{
			name: "manifests choose their site",
			steps: []resourcetest.Step{
				{
					Args: []string{"apply", "-f", "-"}, Stdin: documents(cameras, lake),
					WantStdout: []string{"Site Default", `created  Network "Cameras"`, "Site Lake House", `created  Network "Boathouse"`, "2 created"},
				},
				{Args: []string{"networks", "get", "Boathouse", "--site", "Lake House", "--output", "json"}, WantStdout: []string{`"vlanId": 60`, `"site": "Lake House"`}},
				{Args: []string{"networks", "get", "Boathouse"}, WantCode: support.ExitError},
				{Args: []string{"networks", "get", "Cameras", "--site", "Lake House"}, WantCode: support.ExitError},
			},
		},
		{
			name: "manifests without a site follow --site",
			steps: []resourcetest.Step{
				{Args: []string{"apply", "-f", "-", "--site", "Lake House"}, Stdin: cameras, WantStdout: []string{"Site Lake House", `created  Network "Cameras"`}},
				{Args: []string{"networks", "get", "Cameras"}, WantCode: support.ExitError},
			},
		},
		{
			name: "an unknown site is refused before anything changes",
			steps: []resourcetest.Step{
				{
					Args: []string{"apply", "-f", "-"}, Stdin: documents(cameras, strings.Replace(lake, "Lake House", "Mountain Hut", 1)), WantCode: support.ExitError,
					WantStderr: []string{`targets the site "Mountain Hut", which the controller does not have.`, "Default, Lake House"},
				},
				{Args: []string{"networks", "get", "Cameras"}, WantCode: support.ExitError},
			},
		},
		{
			name: "settings are updated, never created",
			steps: []resourcetest.Step{
				{
					Args: []string{"apply", "-f", "-"}, Stdin: header + "kind: Setting\nmetadata:\n  name: mgmt\nspec:\n  led_enabled: false\n",
					WantStdout: []string{`updated  Setting "mgmt"`, "1 updated"},
				},
				{Args: []string{"settings", "get", "mgmt", "--output", "json"}, WantStdout: []string{`"led_enabled": false`, `"x_ssh_username": "ubnt"`}},
				{
					Args: []string{"apply", "-f", "-"}, Stdin: header + "kind: Setting\nmetadata:\n  name: made_up\nspec:\n  on: true\n", WantCode: support.ExitError,
					WantStderr: []string{`The setting "made_up" does not exist on the controller and cannot be created.`, "unifi settings get"},
				},
			},
		},
		{
			name: "values of the wrong type are refused before anything changes",
			steps: []resourcetest.Step{
				{
					Args: []string{"apply", "-f", "-"}, Stdin: documents(cameras, strings.Replace(iot, "vlanId: 21", "vlanId: seventy", 1)), WantCode: support.ExitError,
					WantStderr: []string{`The field "vlanId" of the network "IoT" is text, but the controller keeps a number there.`, `Change "vlanId" to a number.`},
				},
				{
					Args: []string{"apply", "-f", "-"}, Stdin: strings.Replace(cameras, "vlanId: 50", "vlanId: seventy", 1), WantCode: support.ExitError,
					WantStderr: []string{`The field "vlanId" of the new network "Cameras" is text`},
				},
				{Args: []string{"apply", "-f", "-"}, Stdin: strings.Replace(cameras, "enabled: true", "enabled: \"yes\"", 1), WantCode: support.ExitError, WantStderr: []string{`"enabled"`, "true or false"}},
				{Args: []string{"networks", "get", "Cameras"}, WantCode: support.ExitError},
			},
		},
		{
			name: "a personal WiFi security mode needs a passphrase",
			steps: []resourcetest.Step{
				{
					Args: []string{"apply", "-f", "-"}, Stdin: wifiManifest("Workshop", "WPA2_PERSONAL", ""), WantCode: support.ExitError,
					WantStderr: []string{`The new WiFi network "Workshop" uses WPA2_PERSONAL but has no WiFi passphrase.`, `"securityConfiguration.passphrase"`},
				},
				{
					Args: []string{"apply", "-f", "-"}, Stdin: wifiManifest("Workshop", "WPA2_PERSONAL", "short"), WantCode: support.ExitError,
					WantStderr: []string{"has 5 characters; it needs 8 to 63."},
				},
				{Args: []string{"apply", "-f", "-"}, Stdin: wifiManifest("Workshop", "WPA2_PERSONAL", "correct horse battery"), WantStdout: []string{`created  WifiBroadcast "Workshop"`}, NotStdout: []string{"correct horse"}},
				{Args: []string{"apply", "-f", "-"}, Stdin: wifiManifest("Workshop", "WPA3_PERSONAL", "<redacted>"), WantStdout: []string{`updated  WifiBroadcast "Workshop"`}},
				{Args: []string{"apply", "-f", "-"}, Stdin: wifiManifest("Nordlicht Guest", "WPA2_PERSONAL", ""), WantCode: support.ExitError, WantStderr: []string{`The WiFi network "Nordlicht Guest" uses WPA2_PERSONAL but has no WiFi passphrase.`}},
				{Args: []string{"apply", "-f", "-"}, Stdin: wifiManifest("Open Air", "OPEN", ""), WantStdout: []string{`created  WifiBroadcast "Open Air"`}},
			},
		},
		{
			name: "real fields are not refused for want of an object that uses them",
			steps: []resourcetest.Step{
				// No network on the site uses ipv6Configuration or dhcpGuarding;
				// the kind's own table knows them.
				{Args: []string{"apply", "-f", "-", "--dry-run"}, Stdin: cameras + "  dhcpGuarding:\n    trustedDhcpServerIpAddresses: []\n", WantStdout: []string{`+ create  Network "Cameras"`}},
				// A kind the site has no object of cannot be checked at all.
				{Args: []string{"apply", "-f", "-", "--site", "Lake House", "--dry-run"}, Stdin: header + "kind: StaticRoute\nmetadata:\n  name: First\nspec:\n  anythingGoes: true\n", WantStdout: []string{`+ create  StaticRoute "First"`}},
				// A typo is still refused, and the error says how to insist.
				{Args: []string{"apply", "-f", "-"}, Stdin: cameras + "  dhcpGaurding: {}\n", WantCode: support.ExitError, WantStderr: []string{`Did you mean "dhcpGuarding" instead of "dhcpGaurding"?`, "Pass `--force` to send the field anyway"}},
			},
		},
		{
			name: "structured output carries the results",
			steps: []resourcetest.Step{
				{
					Args: []string{"apply", "-f", "-", "--output", "json"}, Stdin: documents(cameras, guest),
					WantStdout: []string{`"name": "Default"`, `"internalReference": "default"`, `"action": "create"`, `"path": "vlanId"`, `"name": "Cameras"`, `"action": "unchanged"`, `"created": 1`, `"unchanged": 1`, `"failed": 0`},
					NotStdout:  []string{"Site Default"},
				},
				{
					Args: []string{"apply", "-f", "-", "--dry-run", "--output", "yaml"}, Stdin: iot,
					WantStdout: []string{"action: update", "path: vlanId", "old: 20", "new: 21"},
				},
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

func TestApplyInvalidInput(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		stdin      string
		wantStderr []string
	}{
		{name: "no source", args: []string{"apply"}, wantStderr: []string{"No manifests were given.", "-f <path>", "-f -"}},
		{name: "missing file", args: []string{"apply", "-f", "/nonexistent/site.yaml"}, wantStderr: []string{`The manifest source "/nonexistent/site.yaml" cannot be read.`, "Check the path"}},
		{name: "empty input", args: []string{"apply", "-f", "-"}, stdin: "# nothing here\n", wantStderr: []string{"No manifests were found in standard input.", "unifi export"}},
		{
			name: "broken YAML", args: []string{"apply", "-f", "-"}, stdin: "kind: [Network\n",
			wantStderr: []string{"Document 1 of standard input is not valid YAML.", "Fix the syntax at the reported line."},
		},
		{
			name: "unknown kind", args: []string{"apply", "-f", "-"}, stdin: header + "kind: Netwrk\nmetadata:\n  name: X\nspec: {}\n",
			wantStderr: []string{`Document 1 of standard input has the unknown kind "Netwrk".`, "Use one of: Network, WifiBroadcast"},
		},
		{
			name: "wrong apiVersion", args: []string{"apply", "-f", "-"}, stdin: "apiVersion: v1\nkind: Network\nmetadata:\n  name: X\nspec: {}\n",
			wantStderr: []string{`has the apiVersion "v1".`, `Set apiVersion to "network.unifi.specht-labs.de/v1alpha1".`},
		},
		{
			name: "missing name", args: []string{"apply", "-f", "-"}, stdin: header + "kind: Network\nmetadata: {}\nspec: {}\n",
			wantStderr: []string{"has no metadata.name.", "Set metadata.name"},
		},
		{
			name: "second document is invalid", args: []string{"apply", "-f", "-"}, stdin: documents(cameras, header+"kind: Network\nmetadata:\n  name: Y\n"),
			wantStderr: []string{`Document 2 of standard input (Network "Y") has no spec.`},
		},
		{
			name: "the same object twice", args: []string{"apply", "-f", "-"}, stdin: documents(cameras, cameras),
			wantStderr: []string{`The manifests define the network "Cameras" more than once.`, "Remove the duplicate"},
		},
		{name: "positional argument", args: []string{"apply", "site.yaml"}, wantStderr: []string{"takes no arguments"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			env.Stdin = tc.stdin

			result := env.RunCommands(t, build, tc.args...)
			if result.Code != support.ExitError {
				t.Fatalf("exit code %d, want %d\nstdout: %s\nstderr: %s", result.Code, support.ExitError, result.Stdout, result.Stderr)
			}

			for _, want := range tc.wantStderr {
				if !strings.Contains(result.Stderr, want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}

			if created := env.RunCommands(t, build, "networks", "get", "Cameras"); created.Code == support.ExitOK {
				t.Errorf("an invalid input still created an object:\n%s", created.Stdout)
			}
		})
	}
}

func TestApplyExportIsNoOp(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
	}{
		{name: "one site", args: []string{"export"}},
		{name: "all sites", args: []string{"export", "--all-sites"}},
		{name: "as JSON", args: []string{"export", "--output", "json"}},
		{name: "with IDs", args: []string{"export", "--keep-ids"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)

			before := env.RunCommands(t, build, tc.args...)
			if before.Code != support.ExitOK || !strings.Contains(before.Stdout, "Network") {
				t.Fatalf("export failed with %d: %s", before.Code, before.Stderr)
			}

			env.Stdin = before.Stdout

			applied := env.RunCommands(t, build, "apply", "-f", "-")
			if applied.Code != support.ExitOK {
				t.Fatalf("applying the export failed with %d:\n%s\n%s", applied.Code, applied.Stdout, applied.Stderr)
			}

			for _, want := range []string{"Nothing to change", "unchanged"} {
				if !strings.Contains(applied.Stdout, want) {
					t.Errorf("applying the export does not report %q:\n%s", want, applied.Stdout)
				}
			}

			for _, unwanted := range []string{"created", "updated", "deleted", "failed"} {
				if strings.Contains(applied.Stdout, unwanted) {
					t.Errorf("applying the export reports %q:\n%s", unwanted, applied.Stdout)
				}
			}

			// The controller holds exactly what it held before.
			if after := env.RunCommands(t, build, tc.args...); after.Stdout != before.Stdout {
				t.Errorf("the export changed after applying it")
			}
		})
	}
}

func TestApplyReportsFailures(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	env.Credentials.Seed("local", credential.Secret{APIKey: mockcontroller.DefaultReadOnlyAPIKey})
	env.Stdin = documents(cameras, iot, guest)

	result := env.RunCommands(t, build, "apply", "-f", "-")
	if result.Code != support.ExitError {
		t.Fatalf("exit code %d, want %d\nstdout: %s\nstderr: %s", result.Code, support.ExitError, result.Stdout, result.Stderr)
	}

	for _, want := range []string{
		`failed  Network "Cameras"  (create)`, `The network "Cameras" cannot be created.`,
		`failed  Network "IoT"  (update)`, "write access", "1 unchanged, 2 failed",
	} {
		if !strings.Contains(result.Stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
		}
	}

	if !strings.Contains(result.Stderr, "2 of 2 changes could not be applied.") {
		t.Errorf("stderr lacks the summary of the failure:\n%s", result.Stderr)
	}
}

func TestApplyFilesAndDirectories(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	files := map[string]string{
		"10-cameras.yaml":    cameras,
		"20-iot.yml":         iot,
		"notes.txt":          "not a manifest",
		"nested/guest.yaml":  guest,
		"nested/extra.json":  `{"apiVersion": "network.unifi.specht-labs.de/v1alpha1", "kind": "Network", "metadata": {"name": "Lab"}, "spec": {"vlanId": 70, "management": "GATEWAY", "enabled": true}}`,
		"nested/deep/x.yaml": strings.Replace(cameras, "Cameras", "Deep", 1),
	}

	for name, content := range files {
		path := filepath.Join(directory, name)
		if mkdirErr := os.MkdirAll(filepath.Dir(path), 0o750); mkdirErr != nil {
			t.Fatal(mkdirErr)
		}

		if writeErr := os.WriteFile(path, []byte(content), 0o600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}

	cases := []struct {
		name       string
		args       []string
		wantStdout []string
		notStdout  []string
	}{
		{
			name: "one file", args: []string{"apply", "-f", filepath.Join(directory, "10-cameras.yaml")},
			wantStdout: []string{`created  Network "Cameras"`, "1 created"}, notStdout: []string{"IoT"},
		},
		{
			name: "a directory without its subdirectories", args: []string{"apply", "-f", directory},
			wantStdout: []string{`created  Network "Cameras"`, `updated  Network "IoT"`, "1 created, 1 updated"}, notStdout: []string{"Lab", "Deep"},
		},
		{
			name: "a directory with its subdirectories", args: []string{"apply", "-f", directory, "--recursive"},
			wantStdout: []string{`"Cameras"`, `"IoT"`, `created  Network "Lab"`, `created  Network "Deep"`, "3 created, 1 updated, 1 unchanged"},
		},
		{
			name: "several sources", args: []string{"apply", "-f", filepath.Join(directory, "10-cameras.yaml"), "-f", filepath.Join(directory, "nested")},
			wantStdout: []string{`created  Network "Cameras"`, `created  Network "Lab"`, "2 created, 1 unchanged"}, notStdout: []string{"Deep"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			resourcetest.Run(t, clitest.New(t), build, resourcetest.Step{Args: tc.args, WantStdout: tc.wantStdout, NotStdout: tc.notStdout})
		})
	}
}

func TestApplyRefusesReferencesToAnotherSite(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	exported := env.RunCommands(t, build, "export", "networks")
	if exported.Code != support.ExitOK {
		t.Fatalf("export failed: %s", exported.Stderr)
	}

	before := env.RunCommands(t, build, "networks", "get", "--site", "Lake House", "--output", "json").Stdout

	resourcetest.Run(t, env, build,
		resourcetest.Step{
			Args: []string{"apply", "-f", "-", "--site", "Lake House"}, Stdin: exported.Stdout, WantCode: support.ExitError,
			WantStderr: []string{`refers to the firewall zone "`, `"zoneId"`, `which site "Lake House" does not have.`, "not portable across", "unifi firewall zones get --output wide"},
		},
		// On its own site the same export is in sync, references and all.
		resourcetest.Step{Args: []string{"apply", "-f", "-"}, Stdin: exported.Stdout, WantStdout: []string{"Nothing to change"}},
	)

	if after := env.RunCommands(t, build, "networks", "get", "--site", "Lake House", "--output", "json").Stdout; after != before {
		t.Errorf("the refused apply changed the other site")
	}
}

// wifiManifest returns the manifest of a WiFi network with a security mode
// and, when not empty, a passphrase.
func wifiManifest(name, security, passphrase string) string {
	text := header + "kind: WifiBroadcast\nmetadata:\n  name: " + name + "\nspec:\n  type: STANDARD\n  enabled: true\n" +
		"  network:\n    type: NATIVE\n  securityConfiguration:\n    type: " + security + "\n"
	if passphrase != "" {
		text += "    passphrase: \"" + passphrase + "\"\n"
	}

	return text
}
