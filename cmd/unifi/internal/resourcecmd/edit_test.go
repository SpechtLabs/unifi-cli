package resourcecmd_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// subject builds a `networks` subject whose `edit` runs the given editor.
func subject(kind string, editor resourcecmd.Editor) clitest.Build {
	return func(application *app.App) []*cobra.Command {
		descriptor, _ := resource.Builtin().Lookup(kind)

		cmd := support.Structural(&cobra.Command{Use: descriptor.Command})
		cmd.AddCommand(resourcecmd.Verbs(application, descriptor,
			resourcecmd.WithEditor(editor),
			resourcecmd.WithEnable("enabled"),
			resourcecmd.WithFlag(resourcecmd.Flag{Name: "vlan", Path: "vlanId", Type: resourcecmd.Int, Usage: "VLAN ID"}),
		)...)

		return []*cobra.Command{cmd}
	}
}

// rewriting returns an editor that passes the draft through rewrite.
func rewriting(t *testing.T, rewrite func(draft string) string) resourcecmd.Editor {
	t.Helper()

	return func(_ *cobra.Command, path string) humane.Error {
		draft, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Errorf("the editor could not read the draft: %v", readErr)
			return nil
		}

		if writeErr := os.WriteFile(path, []byte(rewrite(string(draft))), 0o600); writeErr != nil {
			t.Errorf("the editor could not write the draft: %v", writeErr)
		}

		return nil
	}
}

// keptDraft extracts the path of the kept draft from an error message.
func keptDraft(stderr string) string {
	match := regexp.MustCompile(`(\S+unifi_edit_\S+\.yaml)`).FindStringSubmatch(stderr)
	if match == nil {
		return ""
	}

	return match[1]
}

func TestEdit(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		rewrite    func(draft string) string
		wantCode   int
		wantStdout []string
		wantStderr []string
		wantKept   bool
		wantVLAN   string
	}{
		{
			name:       "applies a changed field and shows the diff",
			rewrite:    func(draft string) string { return strings.Replace(draft, "vlanId: 20", "vlanId: 25", 1) },
			wantStdout: []string{`Updated the network "IoT".`, "vlanId: 20", "25"},
			wantVLAN:   `"vlanId": 25`,
		},
		{
			name: "removing a line removes the field",
			rewrite: func(draft string) string {
				return strings.Replace(draft, "  mdnsForwardingEnabled: false\n", "", 1)
			},
			wantStdout: []string{`Updated the network "IoT".`, "- mdnsForwardingEnabled: false"},
			wantVLAN:   `"vlanId": 20`,
		},
		{
			name:       "an untouched file cancels",
			rewrite:    func(draft string) string { return draft },
			wantStdout: []string{"Edit canceled: the file was not changed."},
			wantVLAN:   `"vlanId": 20`,
		},
		{
			name:       "an emptied file cancels",
			rewrite:    func(string) string { return "# nothing left\n" },
			wantStdout: []string{"Edit canceled: the file was emptied."},
			wantVLAN:   `"vlanId": 20`,
		},
		{
			name:       "a reformatted but equal manifest cancels",
			rewrite:    func(draft string) string { return draft + "\n# a trailing comment\n" },
			wantStdout: []string{"Edit canceled: the saved manifest equals the current object."},
			wantVLAN:   `"vlanId": 20`,
		},
		{
			name:       "broken YAML is rejected and the draft kept",
			rewrite:    func(draft string) string { return draft + "\n  : [unclosed\n" },
			wantCode:   support.ExitError,
			wantStderr: []string{"The edited network is not a valid manifest.", "Your edits are kept in", "unifi apply -f <file>"},
			wantKept:   true,
			wantVLAN:   `"vlanId": 20`,
		},
		{
			name:       "a changed kind is rejected and the draft kept",
			rewrite:    func(draft string) string { return strings.Replace(draft, "kind: Network", "kind: WifiBroadcast", 1) },
			wantCode:   support.ExitError,
			wantStderr: []string{"The edited network is not a valid manifest.", "kind was changed from Network to WifiBroadcast", "Your edits are kept in"},
			wantKept:   true,
			wantVLAN:   `"vlanId": 20`,
		},
		{
			name: "an edit the controller rejects keeps the draft",
			rewrite: func(draft string) string {
				return strings.Replace(draft, "name: IoT", "name: Guest", 1)
			},
			wantCode:   support.ExitError,
			wantStderr: []string{`The edited network "IoT" could not be applied.`, "Your edits are kept in"},
			wantKept:   true,
			wantVLAN:   `"vlanId": 20`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			build := subject("Network", rewriting(t, tc.rewrite))

			result := env.RunCommands(t, build, "networks", "edit", "IoT")
			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d\nstdout: %s\nstderr: %s", result.Code, tc.wantCode, result.Stdout, result.Stderr)
			}

			for _, want := range tc.wantStdout {
				if !strings.Contains(result.Stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}

			for _, want := range tc.wantStderr {
				if !strings.Contains(result.Stderr, want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}

			kept := keptDraft(result.Stderr)
			if tc.wantKept {
				if _, statErr := os.Stat(kept); statErr != nil {
					t.Errorf("the draft %q was not kept: %v", kept, statErr)
				}

				t.Cleanup(func() { _ = os.Remove(kept) })
			}

			after := env.RunCommands(t, build, "networks", "get", "IoT", "--output", "json")
			if !strings.Contains(after.Stdout, tc.wantVLAN) {
				t.Errorf("after the edit the network lacks %s:\n%s", tc.wantVLAN, after.Stdout)
			}
		})
	}
}

func TestEditRename(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	build := subject("Network", rewriting(t, func(draft string) string {
		return strings.Replace(draft, "name: IoT", "name: Smart Home", 1)
	}))

	result := env.RunCommands(t, build, "networks", "edit", "IoT")
	if result.Code != support.ExitOK || !strings.Contains(result.Stdout, "name: IoT") {
		t.Fatalf("exit code %d\nstdout: %s\nstderr: %s", result.Code, result.Stdout, result.Stderr)
	}

	if renamed := env.RunCommands(t, build, "networks", "get", "Smart Home"); renamed.Code != support.ExitOK {
		t.Errorf("the renamed network cannot be found: %s", renamed.Stderr)
	}
}

func TestEditorFailure(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	build := subject("Network", func(*cobra.Command, string) humane.Error {
		return humane.New("The editor crashed.", "Set EDITOR to another editor.")
	})

	result := env.RunCommands(t, build, "networks", "edit", "IoT")
	if result.Code != support.ExitError || !strings.Contains(result.Stderr, "The editor crashed.") {
		t.Errorf("exit code %d, stderr: %s", result.Code, result.Stderr)
	}
}

func TestEditSingletonCannotBeRenamed(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	build := subject("Setting", rewriting(t, func(draft string) string {
		return strings.Replace(draft, "name: mgmt", "name: other", 1)
	}))

	result := env.RunCommands(t, build, "settings", "edit", "mgmt")
	if result.Code != support.ExitError || !strings.Contains(result.Stderr, "cannot be renamed") {
		t.Errorf("exit code %d, stderr: %s", result.Code, result.Stderr)
	}

	if kept := keptDraft(result.Stderr); kept != "" {
		_ = os.Remove(kept)
	}
}

func TestVerbsByKind(t *testing.T) {
	t.Parallel()

	names := func(verbs []*cobra.Command) string {
		joined := make([]string, 0, len(verbs))
		for _, verb := range verbs {
			joined = append(joined, verb.Name())
		}

		return strings.Join(joined, " ")
	}

	network, _ := resource.Builtin().Lookup("Network")
	setting, _ := resource.Builtin().Lookup("Setting")
	readOnly := network
	readOnly.ReadOnly = true

	cases := []struct {
		name       string
		descriptor resource.Descriptor
		options    []resourcecmd.Option
		want       string
	}{
		{name: "regular kind", descriptor: network, want: "get describe create set edit delete"},
		{name: "kind with a switch", descriptor: network, options: []resourcecmd.Option{resourcecmd.WithEnable("enabled")}, want: "get describe create set edit enable disable delete"},
		{name: "singleton kind", descriptor: setting, want: "get describe set edit"},
		{name: "read-only kind", descriptor: readOnly, want: "get describe"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			application := clitest.New(t).App()

			verbs := resourcecmd.Verbs(application, tc.descriptor, tc.options...)
			if got := names(verbs); got != tc.want {
				t.Errorf("verbs = %q, want %q", got, tc.want)
			}

			if len(tc.options) == 0 {
				if got := strings.Join(resourcecmd.StandardVerbs(tc.descriptor), " "); got != tc.want {
					t.Errorf("StandardVerbs = %q, want %q", got, tc.want)
				}
			}

			for _, verb := range verbs {
				if verb.Args == nil || verb.Example == "" || verb.Short == "" || verb.Long == "" {
					t.Errorf("verb %q lacks Args, Example, Short or Long", verb.Name())
				}
			}
		})
	}
}

func TestEditKeepsSecretsOutOfTheDraft(t *testing.T) {
	t.Parallel()

	const secret = "s3cr3t-do-not-print"

	cases := []struct {
		name       string
		rewrite    func(draft string) string
		wantStdout string
		wantAfter  []string
	}{
		{
			name:       "a redacted secret is kept when another field changes",
			rewrite:    func(draft string) string { return strings.Replace(draft, "port: 1812", "port: 1645", 1) },
			wantStdout: `Updated the RADIUS profile "Office".`,
			wantAfter:  []string{"port: 1645", "x_secret: " + secret},
		},
		{
			name: "typing over the redaction changes the secret",
			rewrite: func(draft string) string {
				return strings.Replace(draft, "x_secret: <redacted>", "x_secret: brand-new", 1)
			},
			wantStdout: "(changed)",
			wantAfter:  []string{"port: 1812", "x_secret: brand-new"},
		},
		{
			name:       "saving the draft as it is cancels",
			rewrite:    func(draft string) string { return draft + "# reviewed\n" },
			wantStdout: "Edit canceled",
			wantAfter:  []string{"x_secret: " + secret},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			draftSeen := ""

			build := subject("RadiusProfile", rewriting(t, func(draft string) string {
				draftSeen = draft
				return tc.rewrite(draft)
			}))

			env.Stdin = "auth_servers:\n  - ip: 192.168.40.5\n    port: 1812\n    x_secret: " + secret + "\n"

			created := env.RunCommands(t, build, "radius", "create", "Office", "-f", "-")
			if created.Code != support.ExitOK {
				t.Fatalf("create failed: %s", created.Stderr)
			}

			result := env.RunCommands(t, build, "radius", "edit", "Office")
			if result.Code != support.ExitOK || !strings.Contains(result.Stdout, tc.wantStdout) {
				t.Fatalf("exit code %d, stdout lacks %q:\n%s\n%s", result.Code, tc.wantStdout, result.Stdout, result.Stderr)
			}

			if strings.Contains(draftSeen, secret) || !strings.Contains(draftSeen, "x_secret: <redacted>") {
				t.Errorf("the draft must show the secret redacted:\n%s", draftSeen)
			}

			if strings.Contains(result.Stdout+result.Stderr, secret) || strings.Contains(result.Stdout, "brand-new") {
				t.Errorf("a secret was printed:\n%s%s", result.Stdout, result.Stderr)
			}

			after := env.RunCommands(t, build, "radius", "get", "Office", "--output", "yaml", "--show-secrets")
			for _, want := range tc.wantAfter {
				if !strings.Contains(after.Stdout, want) {
					t.Errorf("after the edit the profile lacks %q:\n%s", want, after.Stdout)
				}
			}
		})
	}
}
