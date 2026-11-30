package ports_test

import (
	"strings"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
)

// port reads one port back from the controller.
func port(t *testing.T, env *clitest.Env, device, reference string) api.Port {
	t.Helper()

	var found api.Port

	decode(t, run(t, env, "ports", "get", device, reference, "-o", "json"), &found)

	return found
}

func TestSet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     []string
		wantCode int
		wants    []string
		check    func(t *testing.T, after api.Port)
		readBack string
		rejects  []string
	}{
		{
			name:     "rename by number",
			args:     []string{"ports", "set", "Core Switch", "5", "--name", "Printer Hallway"},
			wants:    []string{`Renamed port 5 on Core Switch to "Printer Hallway".`},
			readBack: "5",
			check: func(t *testing.T, after api.Port) {
				t.Helper()

				if after.Name != "Printer Hallway" {
					t.Errorf("port 5 is named %q", after.Name)
				}
			},
		},
		{
			name:     "poe off by name",
			args:     []string{"ports", "set", "Core Switch", "Camera Driveway", "--poe", "off", "--yes"},
			wants:    []string{"Set PoE of port 10 on Core Switch to off."},
			readBack: "10",
			check: func(t *testing.T, after api.Port) {
				t.Helper()

				if after.PoEMode != api.PoEOff || after.PoEActive {
					t.Errorf("port 10 has PoE mode %q, active %t", after.PoEMode, after.PoEActive)
				}
			},
		},
		{
			name: "several settings at once",
			args: []string{"ports", "set", "Core Switch", "8", "--name", "Camera Porch", "--profile", "IoT", "--network", "IoT", "--poe", "auto"},
			wants: []string{
				`Renamed port 8 on Core Switch to "Camera Porch".`,
				`Assigned the port profile "IoT" to port 8 on Core Switch.`, `Set the native network of port 8 on Core Switch to "IoT".`,
			},
			readBack: "8",
			check: func(t *testing.T, after api.Port) {
				t.Helper()

				if after.Name != "Camera Porch" || after.Profile != "IoT" || after.NativeNetwork != "IoT" {
					t.Errorf("port 8 = name %q, profile %q, network %q", after.Name, after.Profile, after.NativeNetwork)
				}
			},
		},
		{
			name:     "enable",
			args:     []string{"ports", "set", "Garage Switch", "Old Printer", "--enable"},
			wants:    []string{"Enabled port 7 on Garage Switch."},
			readBack: "7",
			check: func(t *testing.T, after api.Port) {
				t.Helper()

				if !after.Enabled {
					t.Errorf("port 7 is still disabled")
				}
			},
		},
		{
			name:     "disable with --yes",
			args:     []string{"ports", "set", "Core Switch", "Printer", "--disable", "--yes"},
			wants:    []string{"Disabled port 4 on Core Switch."},
			readBack: "4",
			check: func(t *testing.T, after api.Port) {
				t.Helper()

				if after.Enabled {
					t.Errorf("port 4 is still enabled")
				}
			},
		},
		{
			name:     "turning off PoE that something runs on asks first",
			args:     []string{"ports", "set", "Core Switch", "Camera Driveway", "--poe", "off"},
			wantCode: 1,
			wants:    []string{"This action needs confirmation"},
			readBack: "10",
			check: func(t *testing.T, after api.Port) {
				t.Helper()

				if after.PoEMode == api.PoEOff {
					t.Errorf("PoE was turned off without confirmation")
				}
			},
		},
		{
			name:     "disabling a port without link needs no question",
			args:     []string{"ports", "set", "Core Switch", "8", "--disable"},
			wants:    []string{"Disabled port 8 on Core Switch."},
			readBack: "8",
			check: func(t *testing.T, after api.Port) {
				t.Helper()

				if after.Enabled {
					t.Errorf("port 8 is still enabled")
				}
			},
		},
		{
			name:  "what already is the case is left alone",
			args:  []string{"ports", "set", "Core Switch", "NAS", "--name", "NAS", "--network", "Servers"},
			wants: []string{`Port 26 "NAS" of Core Switch already is configured that way.`},
		},
		{
			name:     "disable asks first",
			args:     []string{"ports", "set", "Core Switch", "Printer", "--disable"},
			wantCode: 1,
			wants:    []string{"This action needs confirmation"},
			readBack: "4",
			check: func(t *testing.T, after api.Port) {
				t.Helper()

				if !after.Enabled {
					t.Errorf("port 4 was disabled without confirmation")
				}
			},
		},
		{
			name:     "disabling the uplink is refused",
			args:     []string{"ports", "set", "Core Switch", "25", "--disable", "--yes"},
			wantCode: 1,
			wants:    []string{`Port 25 "Uplink UDM" is the uplink of "Core Switch"`, "--force"},
			readBack: "25",
			check: func(t *testing.T, after api.Port) {
				t.Helper()

				if !after.Enabled {
					t.Errorf("the uplink was disabled")
				}
			},
		},
		{
			name:     "no setting",
			args:     []string{"ports", "set", "Core Switch", "5"},
			wantCode: 1,
			wants:    []string{"Nothing to change: no setting was given.", "`--name`, `--poe`, `--profile`, `--network`, `--enable` or `--disable`"},
		},
		{
			name:     "poe on a port without poe",
			args:     []string{"ports", "set", "Core Switch", "NAS", "--poe", "auto"},
			wantCode: 1,
			wants:    []string{`Port 26 "NAS" of "Core Switch" does not supply PoE.`, `The PoE ports of "Core Switch" are 1-24.`},
		},
		{
			name:     "unknown poe mode",
			args:     []string{"ports", "set", "Core Switch", "5", "--poe", "turbo"},
			wantCode: 1,
			wants:    []string{`"turbo" is not a PoE mode.`, "auto, off, passthrough, 24v"},
		},
		{
			name:     "unknown profile",
			args:     []string{"ports", "set", "Core Switch", "5", "--profile", "Nope"},
			wantCode: 1,
			wants:    []string{`Port 5 "Hue Bridge" of "Core Switch" could not be changed.`, `There is no port profile named "Nope".`, `"IoT"`},
			rejects:  []string{"API key"},
		},
		{
			name:     "unknown network",
			args:     []string{"ports", "set", "Core Switch", "5", "--network", "Nope"},
			wantCode: 1,
			wants:    []string{`There is no network named "Nope".`},
		},
		{
			name:     "empty name",
			args:     []string{"ports", "set", "Core Switch", "5", "--name", "  "},
			wantCode: 1,
			wants:    []string{"A port name cannot be empty."},
		},
		{
			name:     "enable and disable exclude each other",
			args:     []string{"ports", "set", "Core Switch", "5", "--enable", "--disable"},
			wantCode: 1,
			wants:    []string{"enable", "disable"},
		},
		{
			name:     "missing port",
			args:     []string{"ports", "set", "Core Switch", "--name", "x"},
			wantCode: 1,
			wants:    []string{"`unifi ports set` takes two arguments: <device> <port>."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			result := run(t, env, tc.args...)
			expect(t, result, tc.wantCode, tc.wants...)

			for _, reject := range tc.rejects {
				if strings.Contains(result.Stderr, reject) {
					t.Errorf("the error holds %q, which it should not:\n%s", reject, result.Stderr)
				}
			}

			if tc.check != nil {
				tc.check(t, port(t, env, tc.args[2], tc.readBack))
			}
		})
	}
}

func TestSetStructured(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	var change support.ActionResult

	decode(t, run(t, env, "ports", "set", "Core Switch", "5", "--name", "Lamp", "--poe", "off", "-o", "json"), &change)

	if change.Status != support.StatusOK || change.Action != "set" || change.Target.Kind != support.TargetPort ||
		change.Target.Name != "Core Switch" || len(change.Target.Ports) != 1 || change.Target.Ports[0] != 5 || len(change.Changes) != 2 {
		t.Errorf("change = %+v", change)
	}

	// Asking for what already is the case changes nothing and says so.
	var again support.ActionResult

	decode(t, run(t, env, "ports", "set", "Core Switch", "5", "--name", "Lamp", "--poe", "off", "-o", "json"), &again)

	if again.Status != support.StatusUnchanged || again.Changes == nil || len(again.Changes) != 0 {
		t.Errorf("the same request again = %+v, want an unchanged result", again)
	}

	// Only what differs is changed and reported.
	var partly support.ActionResult

	decode(t, run(t, env, "ports", "set", "Core Switch", "5", "--name", "Lamp", "--profile", "Trusted", "-o", "json"), &partly)

	if partly.Status != support.StatusOK || len(partly.Changes) != 1 || !strings.Contains(partly.Changes[0], "port profile") {
		t.Errorf("a request that is half done already = %+v, want only the profile change", partly)
	}
}

func TestRename(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	expect(t, run(t, env, "ports", "rename", "Core Switch", "5", "Lamp"), 0, `Renamed port 5 on Core Switch to "Lamp".`)

	if after := port(t, env, "Core Switch", "5"); after.Name != "Lamp" {
		t.Errorf("port 5 is named %q, want Lamp", after.Name)
	}

	// The new name reaches the port right away.
	if after := port(t, env, "Core Switch", "lamp"); after.Idx != 5 {
		t.Errorf("the name Lamp leads to port %d, want 5", after.Idx)
	}

	expect(t, run(t, env, "ports", "rename", "Core Switch", "NAS", "Storage"), 0, `Renamed port 26 on Core Switch to "Storage".`)

	var listed []api.Port

	decode(t, run(t, env, "ports", "get", "Core Switch", "-o", "json"), &listed)

	if listed[25].Name != "Storage" {
		t.Errorf("port 26 is named %q, want Storage", listed[25].Name)
	}

	expect(t, run(t, env, "ports", "rename", "Core Switch", "Storage"), 1, "`unifi ports rename` takes three arguments: <device> <port> <new name>.")
	expect(t, run(t, env, "ports", "rename", "Core Switch", "Storage", " "), 1, "A port name cannot be empty.")
	expect(t, run(t, env, "ports", "rename", "Core Switch", "99", "x"), 1, "has no port 99")
}

func TestNamesStayUnique(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     []string
		wantCode int
		wants    []string
		port     string
		wantName string
	}{
		{
			name:     "rename to the name of another port",
			args:     []string{"ports", "rename", "Core Switch", "8", "NAS"},
			wantCode: 1,
			wants:    []string{`Port 26 of "Core Switch" is already named "NAS".`, "a name has to identify one port", "`unifi ports rename \"Core Switch\" 26 <other name>`"},
			port:     "8", wantName: "Port 8",
		},
		{
			name:     "the comparison ignores case",
			args:     []string{"ports", "rename", "Core Switch", "8", "nas"},
			wantCode: 1,
			wants:    []string{`Port 26 of "Core Switch" is already named "NAS".`},
			port:     "8", wantName: "Port 8",
		},
		{
			name:     "set --name to the name of another port",
			args:     []string{"ports", "set", "Core Switch", "8", "--name", "Printer", "--profile", "IoT"},
			wantCode: 1,
			wants:    []string{`Port 4 of "Core Switch" is already named "Printer".`},
			port:     "8", wantName: "Port 8",
		},
		{
			name:     "the default name of another port",
			args:     []string{"ports", "rename", "Core Switch", "NAS", "Port 8"},
			wantCode: 1,
			wants:    []string{`Port 8 of "Core Switch" is already named "Port 8".`},
			port:     "26", wantName: "NAS",
		},
		{
			name:     "a name that is another port's number",
			args:     []string{"ports", "rename", "Core Switch", "NAS", "5"},
			wantCode: 1,
			wants:    []string{`The name "5" reads as the number of port 5 of "Core Switch".`, "port 5 could no longer be reached by its number"},
			port:     "26", wantName: "NAS",
		},
		{
			name:     "a name that reads as another port's number",
			args:     []string{"ports", "set", "Core Switch", "NAS", "--name", "port 5"},
			wantCode: 1,
			wants:    []string{`The name "port 5" reads as the number of port 5 of "Core Switch".`},
			port:     "26", wantName: "NAS",
		},
		{
			name:  "the same name on another switch is fine",
			args:  []string{"ports", "rename", "Garage Switch", "3", "NAS"},
			wants: []string{`Renamed port 3 on Garage Switch to "NAS".`},
			port:  "26", wantName: "NAS",
		},
		{
			name:  "a port may keep its name in another case",
			args:  []string{"ports", "rename", "Core Switch", "NAS", "nas"},
			wants: []string{`Renamed port 26 on Core Switch to "nas".`},
			port:  "26", wantName: "nas",
		},
		{
			name:  "a port may be named after its own number",
			args:  []string{"ports", "rename", "Core Switch", "8", "8"},
			wants: []string{`Renamed port 8 on Core Switch to "8".`},
			port:  "8", wantName: "8",
		},
		{
			name:  "a number no port has is just a name",
			args:  []string{"ports", "rename", "Core Switch", "8", "2026"},
			wants: []string{`Renamed port 8 on Core Switch to "2026".`},
			port:  "8", wantName: "2026",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			expect(t, run(t, env, tc.args...), tc.wantCode, tc.wants...)

			if after := port(t, env, "Core Switch", tc.port); after.Name != tc.wantName {
				t.Errorf("port %s of the Core Switch is named %q, want %q", tc.port, after.Name, tc.wantName)
			}
		})
	}
}

func TestAReadOnlyKeyIsAdvisedOnlyWhenItIsTheCause(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	env.Credentials.Seed("local", credential.Secret{APIKey: mockcontroller.DefaultReadOnlyAPIKey})

	expect(t, run(t, env, "ports", "rename", "Core Switch", "8", "Lamp"), 1,
		`Port 8 of "Core Switch" could not be changed.`, "read-only keys cannot")
}
