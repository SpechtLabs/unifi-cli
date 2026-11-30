package settings_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/settings"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{settings.NewCommand(settings.WithApp(application))}
}

func TestSettings(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "lists the keys with what they are about",
			steps: []resourcetest.Step{
				{Args: []string{"settings", "get"}, WantStdout: []string{
					"KEY", "DESCRIPTION", "mgmt", "Device management, SSH, auto-updates",
					"ips", "CyberSecure: intrusion detection and prevention", "shadow_mode", "High availability (shadow mode)",
					"super_mgmt", "Controller management and backups",
				}},
				{Args: []string{"settings", "get", "ntp", "--output", "yaml"}, WantStdout: []string{"kind: Setting", "name: ntp", "ntp_server_1: ptbtime1.ptb.de"}},
			},
		},
		{
			name: "singleton round trip: read, update, read",
			steps: []resourcetest.Step{
				{Args: []string{"settings", "describe", "mgmt"}, WantStdout: []string{"mgmt", "Setting", "internal API", "led_enabled", "x_ssh_username", "ubnt"}},
				{Args: []string{"settings", "set", "mgmt", "--set", "led_enabled=false", "--set", "auto_upgrade_hour=4"}, WantStdout: []string{`Updated the setting "mgmt".`, "led_enabled: true", "false", "auto_upgrade_hour: 3", "4"}},
				{Args: []string{"settings", "get", "mgmt", "--output", "json"}, WantStdout: []string{`"led_enabled": false`, `"auto_upgrade_hour": 4`, `"x_ssh_username": "ubnt"`}},
				{Args: []string{"settings", "set", "mgmt", "--set", "led_enabled=false"}, WantStdout: []string{"Nothing to change"}},
			},
		},
		{
			name: "unsetting a field empties it on the controller",
			steps: []resourcetest.Step{
				{Args: []string{"settings", "set", "ntp", "--unset", "ntp_server_2"}, WantStdout: []string{`Updated the setting "ntp".`, `~ ntp_server_2: pool.ntp.org → ""`}},
				{Args: []string{"settings", "get", "ntp", "--output", "json"}, WantStdout: []string{`"ntp_server_2": ""`, `"ntp_server_1": "ptbtime1.ptb.de"`}},
				{Args: []string{"settings", "set", "ntp", "--unset", "ntp_server_2"}, WantStdout: []string{"Nothing to change"}},
				{Args: []string{"settings", "set", "mgmt", "--unset", "led_enabled", "--unset", "auto_upgrade_hour"}, WantStdout: []string{"led_enabled: true → false", "auto_upgrade_hour: 3 → 0"}},
			},
		},
		{
			name: "shortcut flags validate their values",
			steps: []resourcetest.Step{
				{Args: []string{"settings", "updates", "set", "--hour", "25"}, WantCode: support.ExitError, WantStderr: []string{"`--hour 25` is out of range.", "from 0 to 23"}},
				{Args: []string{"settings", "cybersecure", "set", "--mode", "paranoid"}, WantCode: support.ExitError, WantStderr: []string{"`--mode` does not accept \"paranoid\".", "Use one of: disabled, ids, ips, ipsInline."}},
				{Args: []string{"settings", "cybersecure", "set", "--mode", "IDS"}, WantStdout: []string{"Mode: ips → ids"}},
				{Args: []string{"settings", "updates", "get", "--output", "json"}, WantStdout: []string{`"auto_upgrade_hour": 3`}},
			},
		},
		{
			name: "protected networks read as names",
			steps: []resourcetest.Step{
				{Args: []string{"settings", "cybersecure", "get"}, WantStdout: []string{"Protected networks", "Default, IoT, Guest"}},
			},
		},
		{
			name: "unknown fields are refused, secrets and fields of other keys are not",
			steps: []resourcetest.Step{
				{Args: []string{"settings", "set", "mgmt", "--set", "noSuchField=1"}, WantCode: support.ExitError, WantStderr: []string{`The setting "mgmt" has the field "noSuchField", which no object of its kind on this site has.`}},
				{Args: []string{"settings", "set", "mgmt", "--set", "x_ssh_password=hunter2"}, WantCode: support.ExitError, WantStderr: []string{"does not take the secret", "--set-stdin x_ssh_password"}},
				{Args: []string{"settings", "set", "mgmt", "--set-stdin", "x_ssh_password", "--output", "yaml"}, Stdin: "hunter2\n", WantStdout: []string{"status: ok", "kind: setting", "name: mgmt", "- Changed x_ssh_password."}, NotStdout: []string{"hunter2"}},
				{Args: []string{"settings", "set", "mgmt", "--set", "ntp_server_1=x"}},
				{Args: []string{"settings", "set", "--help"}, WantStdout: []string{"clear a field by its path", "stores an empty value"}},
			},
		},
		{
			name: "get with a key shows that setting's fields",
			steps: []resourcetest.Step{
				{Args: []string{"settings", "get", "ntp"}, WantStdout: []string{"ntp · Setting", "ntp_server_1", "ptbtime1.ptb.de"}, NotStdout: []string{"FIELDS", "DESCRIPTION"}},
				{Args: []string{"settings", "updates", "set", "--hour", "4", "--dry-run", "--output", "json"}, WantStdout: []string{`"status": "ok"`, `"dryRun": true`, `"Would change Device update hour from 3 to 4."`}},
				{Args: []string{"settings", "updates", "set", "--hour", "4", "--output", "json"}, WantStdout: []string{`"status": "ok"`, `"action": "set"`, `"Changed Device update hour from 3 to 4."`}},
			},
		},
		{
			name: "settings cannot be created or deleted",
			steps: []resourcetest.Step{
				{Args: []string{"settings", "create", "mine"}, WantCode: support.ExitError, WantStderr: []string{`"create" is not a command of`}},
				{Args: []string{"settings", "delete", "mgmt"}, WantCode: support.ExitError, WantStderr: []string{`"delete" is not a command of`}},
				{Args: []string{"settings", "describe", "nope"}, WantCode: support.ExitError, WantStderr: []string{`There is no setting "nope"`, "unifi settings get"}},
			},
		},
		{
			name: "updates spans the device and the controller settings",
			steps: []resourcetest.Step{
				{Args: []string{"settings", "updates", "get"}, WantStdout: []string{"Automatic updates", "Device auto-update", "yes", "Controller auto-update", "no", "Release channel", "release"}},
				{Args: []string{"settings", "updates", "get", "--output", "wide"}, WantStdout: []string{"mgmt.auto_upgrade", "super_mgmt.update_channel"}},
				{Args: []string{"settings", "updates", "set", "--devices=false", "--controller=true", "--hour", "5", "--dry-run"}, WantStdout: []string{"Would update automatic updates (dry run):", "Device auto-update: true → false", "Controller auto-update: false → true"}},
				{Args: []string{"settings", "updates", "get", "--output", "json"}, WantStdout: []string{`"auto_upgrade": true`, `"auto_upgrade_hour": 3`}},
				{Args: []string{"settings", "updates", "set", "--devices=false", "--controller=true", "--hour", "5"}, WantStdout: []string{"Updated automatic updates.", "Device auto-update: true → false", "Device update hour: 3 → 5", "Controller auto-update: false → true"}},
				{Args: []string{"settings", "get", "mgmt", "--output", "json"}, WantStdout: []string{`"auto_upgrade": false`, `"auto_upgrade_hour": 5`}},
				{Args: []string{"settings", "get", "super_mgmt", "--output", "json"}, WantStdout: []string{`"auto_upgrade": true`}},
				{Args: []string{"settings", "updates", "set", "--devices=false"}, WantStdout: []string{"Nothing to change"}},
				{Args: []string{"settings", "updates", "set"}, WantCode: support.ExitError, WantStderr: []string{"was given nothing to change"}},
			},
		},
		{
			name: "cybersecure, ha and management are discoverable by name",
			steps: []resourcetest.Step{
				{Args: []string{"settings", "cybersecure", "get"}, WantStdout: []string{"CyberSecure", "Mode", "ips", "Ad blocking", "emerging-malware"}},
				{Args: []string{"settings", "ips", "set", "--mode", "ids", "--categories", "botcc,tor", "--honeypot=true"}, WantStdout: []string{"Updated CyberSecure.", "Mode: ips → ids", "Honeypot: false → true"}},
				{Args: []string{"settings", "get", "ips", "--output", "json"}, WantStdout: []string{`"ips_mode": "ids"`, `"honeypot_enabled": true`}, NotStdout: []string{"emerging-malware"}},
				{Args: []string{"settings", "ha", "get"}, WantStdout: []string{"High availability", "Enabled", "Role", "primary", "Failover delay"}},
				{Args: []string{"settings", "ha", "set", "--enabled=true", "--failover-delay", "20"}, WantStdout: []string{"Enabled: false → true", "Failover delay (s): 15 → 20"}},
				{Args: []string{"settings", "management", "get"}, WantStdout: []string{"Device management", "Status LEDs", "Device SSH", "SSH user", "ubnt"}},
				{Args: []string{"settings", "management", "set", "--led=false", "--ssh-username", "admin"}, WantStdout: []string{"Status LEDs: true → false", "SSH user: ubnt → admin"}},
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
