package apply_test

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/apply"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/diff"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/dns"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/export"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/firewall"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/radius"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/vouchers"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// secret is a value that must never be printed unless asked for.
const secret = "s3cr3t-do-not-print"

func buildReal(application *app.App) []*cobra.Command {
	return []*cobra.Command{
		apply.NewCommand(apply.WithApp(application)),
		diff.NewCommand(diff.WithApp(application)),
		export.NewCommand(export.WithApp(application)),
		radius.NewCommand(radius.WithApp(application)),
		firewall.NewCommand(firewall.WithApp(application)),
		dns.NewCommand(dns.WithApp(application)),
		vouchers.NewCommand(vouchers.WithApp(application)),
	}
}

// withSecret returns an environment whose controller has a RADIUS profile
// with a shared secret nested in a list.
func withSecret(t *testing.T) *clitest.Env {
	t.Helper()

	env := clitest.New(t)

	resourcetest.Run(t, env, buildReal, resourcetest.Step{
		Args:  []string{"radius", "create", "Office", "-f", "-"},
		Stdin: "x_passphrase: " + secret + "\nauth_servers:\n  - ip: 192.168.40.5\n    port: 1812\n    x_secret: " + secret + "\n",
	})

	return env
}

func TestSecretsAreNeverPrintedByDefault(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		args  []string
		stdin string
		want  []string
	}{
		{name: "table", args: []string{"radius", "get"}, want: []string{"Office", "192.168.40.5"}},
		{name: "wide table", args: []string{"radius", "get", "--output", "wide"}, want: []string{"Office"}},
		{name: "one object", args: []string{"radius", "get", "Office"}, want: []string{"Office"}},
		{name: "describe", args: []string{"radius", "describe", "Office"}, want: []string{"x_passphrase", "<redacted>", "192.168.40.5"}},
		{name: "describe with --show-secrets stays redacted as text", args: []string{"radius", "describe", "Office", "--show-secrets"}, want: []string{"<redacted>"}},
		{name: "list as yaml", args: []string{"radius", "get", "--output", "yaml"}, want: []string{"x_secret: <redacted>", "x_passphrase: <redacted>"}},
		{name: "one object as json", args: []string{"radius", "get", "Office", "--output", "json"}, want: []string{`"x_secret": "<redacted>"`}},
		{name: "describe as yaml", args: []string{"radius", "describe", "Office", "--output", "yaml"}, want: []string{"x_secret: <redacted>"}},
		{name: "export", args: []string{"export", "radius-profiles"}, want: []string{"x_secret: <redacted>", "# Secrets read <redacted>"}},
		{name: "export as json", args: []string{"export", "radius-profiles", "--output", "json"}, want: []string{`"x_secret": "<redacted>"`}},
		{name: "set another field", args: []string{"radius", "set", "Office", "--vlan=true", "--output", "yaml"}, want: []string{"status: ok", "kind: RADIUS profile", "- Set vlan_enabled to true."}},
		{
			name: "set the secret", args: []string{"radius", "set", "Office", "--set-stdin", "x_passphrase"}, stdin: "another-" + secret + "\n",
			want: []string{"~ x_passphrase: <redacted> → <redacted> (changed)"},
		},
		{name: "dry run", args: []string{"radius", "set", "Office", "--set-stdin", "x_passphrase", "--dry-run", "--output", "json"}, stdin: "x\n", want: []string{`"status": "ok"`, `"dryRun": true`, `"Would change x_passphrase."`, `"message": "Would update the RADIUS profile \"Office\" (dry run)."`}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := withSecret(t)
			env.Stdin = tc.stdin

			result := env.RunCommands(t, buildReal, tc.args...)
			if result.Code != support.ExitOK {
				t.Fatalf("exit code %d\nstdout: %s\nstderr: %s", result.Code, result.Stdout, result.Stderr)
			}

			if strings.Contains(result.Stdout+result.Stderr, secret) {
				t.Errorf("the secret was printed:\n%s%s", result.Stdout, result.Stderr)
			}

			for _, want := range tc.want {
				if !strings.Contains(result.Stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}
		})
	}
}

func TestSecretsAreNotTakenFromTheCommandLine(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		stdin      string
		wantCode   int
		wantStderr []string
		notStderr  []string
		wantStdout []string
	}{
		{
			name: "a secret field on --set", args: []string{"radius", "set", "Office", "--set", "x_passphrase=hunter2hunter2"}, wantCode: support.ExitError,
			wantStderr: []string{"does not take the secret \"x_passphrase\" from the command line.", "kept in shell history", "--set-stdin x_passphrase", "unifi radius edit"},
		},
		{
			name: "a nested secret field on --set", args: []string{"radius", "create", "New", "--set", "securityConfiguration.passphrase=hunter2hunter2"}, wantCode: support.ExitError,
			wantStderr: []string{"does not take the secret \"securityConfiguration.passphrase\"", "--set-stdin securityConfiguration.passphrase"},
		},
		{
			name: "a secret inside a list value", args: []string{"radius", "set", "Office", "--set", "auth_servers=[{ip: 192.168.40.5, port: 1812, x_secret: hunter2hunter2}]"}, wantCode: support.ExitError,
			wantStderr: []string{"does not take the secret \"auth_servers[0].x_secret\"", "unifi radius edit", "unifi apply"},
		},
		{
			name: "a secret inside an object value", args: []string{"radius", "set", "Office", "--set", "securityConfiguration={type: WPA2, passphrase: hunter2hunter2}"}, wantCode: support.ExitError,
			wantStderr: []string{"does not take the secret \"securityConfiguration.passphrase\"", "--set-stdin securityConfiguration.passphrase"},
		},
		{
			name: "the placeholder and other fields of a list are fine", args: []string{"radius", "set", "Office", "--set", "auth_servers=[{ip: 192.168.40.5, port: 1645, x_secret: <redacted>}]", "--force"},
			wantStdout: []string{"Updated the RADIUS profile"},
		},
		{
			name: "a secret in a list item, by index", args: []string{"radius", "set", "Office", "--set", "auth_servers.0.x_secret=hunter2hunter2"}, wantCode: support.ExitError,
			wantStderr: []string{"does not take the secret \"auth_servers.0.x_secret\"", "unifi radius edit", "unifi apply"}, notStderr: []string{"--set-stdin", "--set auth_servers"},
		},
		{
			name: "--set-stdin through a list, by index", args: []string{"radius", "set", "Office", "--set-stdin", "auth_servers.0.x_secret"}, stdin: "hunter2hunter2\n", wantCode: support.ExitError,
			wantStderr: []string{"`--set-stdin` cannot set \"auth_servers.0.x_secret\": the path goes through a list.", "unifi radius edit", "unifi apply"}, notStderr: []string{"--set auth_servers"},
		},
		{
			name: "--set-stdin through a list, without an index", args: []string{"radius", "set", "Office", "--set-stdin", "auth_servers.x_secret"}, stdin: "hunter2hunter2\n", wantCode: support.ExitError,
			wantStderr: []string{"the path goes through a list."}, notStderr: []string{"--set auth_servers"},
		},
		{
			name: "--set through a list never advises --set for a secret", args: []string{"radius", "set", "Office", "--set", "auth_servers.x_secret.note=x"}, wantCode: support.ExitError,
			wantStderr: []string{"holds a value, not an object", "edit"}, notStderr: []string{"--set auth_servers"},
		},
		{
			name: "from standard input", args: []string{"radius", "set", "Office", "--set-stdin", "x_passphrase"}, stdin: "from-stdin-" + secret + "\n",
			wantStdout: []string{"x_passphrase: <redacted> → <redacted> (changed)"},
		},
		{
			name: "nothing on standard input", args: []string{"radius", "set", "Office", "--set-stdin", "x_passphrase"}, wantCode: support.ExitError,
			wantStderr: []string{"No value for \"x_passphrase\" arrived on standard input."},
		},
		{
			name: "standard input is spoken for", args: []string{"radius", "create", "New", "-f", "-", "--set-stdin", "x_passphrase"}, stdin: "vlan_enabled: true\n", wantCode: support.ExitError,
			wantStderr: []string{"Standard input cannot carry the value of `--set-stdin` and something else."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := withSecret(t)
			env.Stdin = tc.stdin

			result := env.RunCommands(t, buildReal, tc.args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d\nstdout: %s\nstderr: %s", result.Code, tc.wantCode, result.Stdout, result.Stderr)
			}

			if strings.Contains(result.Stdout+result.Stderr, "hunter2") || strings.Contains(result.Stdout+result.Stderr, "from-stdin") {
				t.Errorf("a secret was printed:\n%s%s", result.Stdout, result.Stderr)
			}

			for _, want := range tc.wantStderr {
				if !strings.Contains(result.Stderr, want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}

			for _, want := range tc.wantStdout {
				if !strings.Contains(result.Stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}

			for _, unwanted := range tc.notStderr {
				if strings.Contains(result.Stderr, unwanted) {
					t.Errorf("stderr must not advise %q:\n%s", unwanted, result.Stderr)
				}
			}
		})
	}
}

func TestSecretsOnRequest(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
	}{
		{name: "get", args: []string{"radius", "get", "--output", "yaml", "--show-secrets"}},
		{name: "get one", args: []string{"radius", "get", "Office", "--output", "json", "--show-secrets"}},
		{name: "describe", args: []string{"radius", "describe", "Office", "--output", "yaml", "--show-secrets"}},
		{name: "export", args: []string{"export", "radius-profiles", "--show-secrets"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := withSecret(t).RunCommands(t, buildReal, tc.args...)
			if result.Code != support.ExitOK || !strings.Contains(result.Stdout, secret) || strings.Contains(result.Stdout, "<redacted>") {
				t.Errorf("exit code %d; the output must hold the secret and no redaction:\n%s%s", result.Code, result.Stdout, result.Stderr)
			}
		})
	}
}

func TestRedactedManifestsApplyCleanly(t *testing.T) {
	t.Parallel()

	env := withSecret(t)

	redacted := env.RunCommands(t, buildReal, "radius", "get", "Office", "--output", "yaml").Stdout
	changed := strings.Replace(redacted, "port: 1812", "port: 1645", 1)

	resourcetest.Run(t, env, buildReal,
		// A redacted export is in sync and applies as a no-op.
		resourcetest.Step{Args: []string{"diff", "-f", "-"}, Stdin: redacted, WantStdout: []string{"No differences"}},
		resourcetest.Step{Args: []string{"apply", "-f", "-"}, Stdin: redacted, WantStdout: []string{"Nothing to change"}},
		// Changing a field next to the secret keeps the secret.
		resourcetest.Step{
			Args: []string{"diff", "-f", "-"}, Stdin: changed, WantCode: support.ExitChanges,
			WantStdout: []string{`~ update  RadiusProfile "Office"`, "[192.168.40.5:1812] → [192.168.40.5:1645]"}, NotStdout: []string{secret},
		},
		resourcetest.Step{Args: []string{"apply", "-f", "-"}, Stdin: changed, WantStdout: []string{`updated  RadiusProfile "Office"`}, NotStdout: []string{secret}},
		resourcetest.Step{Args: []string{"radius", "get", "Office", "--output", "yaml", "--show-secrets"}, WantStdout: []string{"port: 1645", "x_secret: " + secret, "x_passphrase: " + secret}},
		// A real value in the manifest changes the secret, without showing either.
		resourcetest.Step{
			Args: []string{"diff", "-f", "-"}, Stdin: strings.Replace(redacted, "x_passphrase: <redacted>", "x_passphrase: brand-new", 1), WantCode: support.ExitChanges,
			WantStdout: []string{"~ x_passphrase: <redacted> → <redacted> (changed)"}, NotStdout: []string{secret, "brand-new"},
		},
		// Without an object to keep the secret of, a redacted manifest cannot create one.
		resourcetest.Step{Args: []string{"radius", "delete", "Office", "--yes"}},
		resourcetest.Step{
			Args: []string{"apply", "-f", "-"}, Stdin: redacted, WantCode: support.ExitError,
			WantStderr: []string{`The new RADIUS profile "Office" leaves`, "x_secret", "redacted", "--show-secrets"},
		},
		resourcetest.Step{
			Args: []string{"radius", "create", "-f", "-"}, Stdin: redacted, WantCode: support.ExitError,
			WantStderr: []string{`The new RADIUS profile "Office" leaves`, "--show-secrets"},
		},
		resourcetest.Step{Args: []string{"radius", "get", "Office"}, WantCode: support.ExitError},
	)
}

func TestObjectsThatShareAName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "an ambiguous name lists the candidates and --id picks one",
			steps: []resourcetest.Step{
				{
					Args: []string{"firewall", "policies", "describe", "Allow All Traffic"}, WantCode: support.ExitError,
					WantStderr: []string{`firewall policies on site "Default" are named "Allow All Traffic".`, "Candidate: source.zoneId=Internal, destination.zoneId=External,", "Pass `--id <id>` to pick one"},
				},
				{Args: []string{"firewall", "policies", "get", "Allow All Traffic"}, WantCode: support.ExitError, WantStderr: []string{"Candidate:"}},
				{Args: []string{"firewall", "policies", "delete", "Allow All Traffic", "--yes"}, WantCode: support.ExitError, WantStderr: []string{"Candidate:"}},
				{Args: []string{"firewall", "policies", "describe", "--id", "nope"}, WantCode: support.ExitError, WantStderr: []string{`There is no firewall policy with the ID "nope"`, "--output wide"}},
				{Args: []string{"firewall", "policies", "describe"}, WantCode: support.ExitError, WantStderr: []string{"<name>", "--id <id>"}},
			},
		},
		{
			name: "key fields pick among objects that share a name",
			steps: []resourcetest.Step{
				{Args: []string{"firewall", "policies", "get", "Allow All Traffic", "--source", "internal", "--destination", "External"}, WantStdout: []string{"Allow All Traffic", "Internal", "External"}, NotStdout: []string{"Gateway"}},
				{Args: []string{"firewall", "policies", "describe", "Allow All Traffic", "--source", "Gateway"}, WantStdout: []string{"Allow All Traffic · FirewallPolicy", "system defined"}},
				{Args: []string{"firewall", "policies", "describe", "Allow All Traffic", "--source", "Internal"}, WantCode: support.ExitError, WantStderr: []string{`2 firewall policies on site "Default" are named "Allow All Traffic".`, "`--source`, `--destination`"}},
				{Args: []string{"firewall", "policies", "get", "Allow All Traffic", "--source", "IoT"}, WantCode: support.ExitError, WantStderr: []string{`There is no firewall policy "Allow All Traffic"`}},
				{Args: []string{"dns", "get", "nas.home.arpa", "--type", "aaaa"}, WantStdout: []string{"AAAA", "fd00:40::10"}, NotStdout: []string{"192.168.40.10"}},
				// On `set`, --type would change the field, so only the ID picks.
				{Args: []string{"dns", "set", "nas.home.arpa", "--ttl", "60"}, WantCode: support.ExitError, WantStderr: []string{"Candidate:", "--id <id>", "id="}},
				{Args: []string{"dns", "describe", "nas.home.arpa"}, WantCode: support.ExitError, WantStderr: []string{"`--type`"}},
				{Args: []string{"dns", "delete", "nas.home.arpa", "--type", "AAAA_RECORD", "--yes"}, WantStdout: []string{`Deleted the DNS policy "nas.home.arpa".`}},
				{Args: []string{"dns", "get", "nas.home.arpa"}, WantStdout: []string{"192.168.40.10"}},
			},
		},
		{
			name: "records of different types share a domain",
			steps: []resourcetest.Step{
				{Args: []string{"dns", "get", "nas.home.arpa"}, WantCode: support.ExitError, WantStderr: []string{`2 DNS policies on site "Default" are named "nas.home.arpa".`, "type=A_RECORD", "type=AAAA_RECORD"}},
				{Args: []string{"dns", "create", "printer.home.arpa", "--type", "AAAA_RECORD", "--value", "fd00:10::40"}, WantStdout: []string{`Created the DNS policy "printer.home.arpa".`}},
				{Args: []string{"dns", "create", "printer.home.arpa", "--type", "AAAA_RECORD", "--value", "fd00:10::41"}, WantCode: support.ExitError, WantStderr: []string{"already exists"}},
				{Args: []string{"dns", "get", "--filter", `name == "printer.home.arpa"`}, WantStdout: []string{"A  ", "192.168.10.40", "AAAA", "fd00:10::40"}},
			},
		},
		{
			name: "system-defined objects are not exported and cannot be changed",
			steps: []resourcetest.Step{
				{Args: []string{"export", "firewall-policies"}, WantStdout: []string{"name: Block IoT to Internal"}, NotStdout: []string{"Allow All Traffic"}},
				{Args: []string{"export", "firewall-policies", "--include-system"}, WantStdout: []string{"name: Allow All Traffic"}},
				{Args: []string{"export"}, NotStdout: []string{"kind: Voucher", "Allow All Traffic"}},
				{Args: []string{"export", "vouchers"}, WantStdout: []string{"kind: Voucher", "name: Babysitter"}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			resourcetest.Run(t, clitest.New(t), buildReal, tc.steps...)
		})
	}
}

// systemPolicyID returns the ID of one of the system-defined policies that
// share the name "Allow All Traffic".
func systemPolicyID(t *testing.T, env *clitest.Env) string {
	t.Helper()

	result := env.RunCommands(t, buildReal, "firewall", "policies", "describe", "Allow All Traffic")

	_, after, found := strings.Cut(result.Stderr, "for example `--id ")
	if !found {
		t.Fatalf("the ambiguity error names no ID:\n%s", result.Stderr)
	}

	id, _, _ := strings.Cut(after, "`")

	return id
}

func TestSystemObjectsByID(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	id := systemPolicyID(t, env)

	resourcetest.Run(t, env, buildReal,
		resourcetest.Step{Args: []string{"firewall", "policies", "describe", "--id", id}, WantStdout: []string{"Allow All Traffic", "FirewallPolicy", "system defined"}, NotStdout: []string{"configurable"}},
		resourcetest.Step{Args: []string{"firewall", "policies", "get", "Allow All Traffic", "--id", id, "--output", "json"}, WantStdout: []string{`"id": "` + id + `"`}},
		resourcetest.Step{
			Args: []string{"firewall", "policies", "set", "--id", id, "--logging=true"}, WantCode: support.ExitError,
			WantStderr: []string{`The firewall policy "Allow All Traffic" is defined by the system and cannot be changed or deleted.`, "unifi firewall policies create"},
		},
		resourcetest.Step{Args: []string{"firewall", "policies", "disable", "--id", id, "--yes"}, WantCode: support.ExitError, WantStderr: []string{"defined by the system"}},
		resourcetest.Step{Args: []string{"firewall", "policies", "delete", "--id", id, "--yes"}, WantCode: support.ExitError, WantStderr: []string{"defined by the system"}},
		resourcetest.Step{Args: []string{"firewall", "policies", "delete", "Block IoT to Internal", "Block IoT to Servers", "--id", id, "--yes"}, WantCode: support.ExitError, WantStderr: []string{"`--id` picks one object"}},
	)
}

func TestExportWithSystemObjectsRoundTrips(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	exported := env.RunCommands(t, buildReal, "export", "firewall-policies", "dns-policies", "vouchers", "--include-system").Stdout
	changed := strings.Replace(exported, "type: ALLOW", "type: BLOCK", 1)

	resourcetest.Run(t, env, buildReal,
		resourcetest.Step{Args: []string{"diff", "-f", "-", "--prune"}, Stdin: exported, WantStdout: []string{"No differences"}},
		resourcetest.Step{Args: []string{"apply", "-f", "-", "--prune"}, Stdin: exported, WantStdout: []string{"Nothing to change"}},
	)

	// The first ALLOW policy of the export is a system-defined one.
	if before, _, _ := strings.Cut(exported, "type: ALLOW"); !strings.Contains(before, "name: Allow All Traffic") {
		t.Skip("the fixture no longer leads with a system-defined ALLOW policy")
	}

	resourcetest.Run(t, env, buildReal, resourcetest.Step{
		Args: []string{"apply", "-f", "-"}, Stdin: changed, WantCode: support.ExitError,
		WantStderr: []string{`The firewall policy "Allow All Traffic" is defined by the system and cannot be changed.`},
	})
}

func TestPruneSparesVouchersAndSystemObjects(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	policies := env.RunCommands(t, buildReal, "export", "firewall-policies").Stdout
	voucher := header + "kind: Voucher\nmetadata:\n  name: Babysitter\nspec: {}\n"

	resourcetest.Run(t, env, buildReal,
		resourcetest.Step{Args: []string{"apply", "-f", "-", "--prune"}, Stdin: policies + "---\n" + voucher, WantStdout: []string{"Nothing to change"}},
		resourcetest.Step{Args: []string{"vouchers", "get"}, WantStdout: []string{"Babysitter", "Craftsman", "Weekend guests 1"}},
		resourcetest.Step{Args: []string{"firewall", "policies", "get"}, WantStdout: []string{"Allow All Traffic"}},
	)
}
