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
		Args: []string{"radius", "create", "Office", "--set", "auth_servers=[{ip: 192.168.40.5, port: 1812, x_secret: " + secret + "}]", "--set", "x_passphrase=" + secret},
	})

	return env
}

func TestSecretsAreNeverPrintedByDefault(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
		want []string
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
		{name: "set another field", args: []string{"radius", "set", "Office", "--vlan=true", "--output", "yaml"}, want: []string{"x_secret: <redacted>"}},
		{
			name: "set the secret", args: []string{"radius", "set", "Office", "--set", "x_passphrase=another-" + secret},
			want: []string{"~ x_passphrase: <redacted> → <redacted> (changed)"},
		},
		{
			name: "set a secret inside a list", args: []string{"radius", "set", "Office", "--set", "auth_servers=[{ip: 192.168.40.5, port: 1812, x_secret: other}]"},
			want: []string{"auth_servers: [192.168.40.5:1812] → [192.168.40.5:1812] (changed)"},
		},
		{name: "dry run", args: []string{"radius", "set", "Office", "--set", "x_passphrase=x", "--dry-run", "--output", "json"}, want: []string{`"secret": true`, `"new": "<redacted>"`}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := withSecret(t).RunCommands(t, buildReal, tc.args...)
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
			name: "records of different types share a domain",
			steps: []resourcetest.Step{
				{Args: []string{"dns", "get", "nas.home.arpa"}, WantCode: support.ExitError, WantStderr: []string{`2 DNS policies on site "Default" are named "nas.home.arpa".`, "type=A_RECORD", "type=AAAA_RECORD"}},
				{Args: []string{"dns", "create", "printer.home.arpa", "--type", "AAAA_RECORD", "--value", "fd00:10::40"}, WantStdout: []string{`Created the DNS policy "printer.home.arpa".`}},
				{Args: []string{"dns", "create", "printer.home.arpa", "--type", "AAAA_RECORD", "--value", "fd00:10::41"}, WantCode: support.ExitError, WantStderr: []string{"already exists"}},
				{Args: []string{"dns", "get", "--filter", "name=printer.home.arpa"}, WantStdout: []string{"A_RECORD", "192.168.10.40", "AAAA_RECORD", "fd00:10::40"}},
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
		resourcetest.Step{Args: []string{"firewall", "policies", "describe", "--id", id}, WantStdout: []string{"Allow All Traffic", "FirewallPolicy", "configurable", "false"}},
		resourcetest.Step{Args: []string{"firewall", "policies", "get", "Allow All Traffic", "--id", id, "--output", "json"}, WantStdout: []string{`"id": "` + id + `"`}},
		resourcetest.Step{
			Args: []string{"firewall", "policies", "set", "--id", id, "--logging=true"}, WantCode: support.ExitError,
			WantStderr: []string{`The firewall policy "Allow All Traffic" is defined by the system and cannot be changed or deleted.`, "unifi firewall policies create"},
		},
		resourcetest.Step{Args: []string{"firewall", "policies", "disable", "--id", id}, WantCode: support.ExitError, WantStderr: []string{"defined by the system"}},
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
