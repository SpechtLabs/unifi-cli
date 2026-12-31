package devices_test

import (
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

func TestSetChangesOnePort(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	expect(t, run(t, env, "devices", "set", "Core Switch", "--set", "port_overrides.1.name=Renamed", "--dry-run"), 0, "port_overrides.1.name", "Renamed")
	expect(t, run(t, env, "devices", "set", "Core Switch", "--set", "port_overrides.1.name=Renamed", "--yes"), 0, "Renamed")
	expect(t, run(t, env, "ports", "get", "Core Switch"), 0, "Renamed")
}

func TestUnsetReturnsAPortToItsDefaults(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	expect(t, run(t, env, "devices", "set", "Core Switch", "--set", "port_overrides.1.name=Renamed", "--yes"), 0, "Renamed")
	expect(t, run(t, env, "devices", "set", "Core Switch", "--unset", "port_overrides.1", "--yes"), 0, "port_overrides.1")

	if result := run(t, env, "ports", "get", "Core Switch"); strings.Contains(result.Stdout, "Renamed") {
		t.Errorf("the port still has its override:\n%s", result.Stdout)
	}
}

func TestSetTreatsTheCellularPasswordAsASecret(t *testing.T) {
	t.Parallel()

	// The APN password of a cellular gateway sits deep in a field that only
	// this kind has.
	result := run(t, clitest.New(t), "devices", "set", "Core Switch",
		"--set", "mbb_overrides.sim.current_apn.password=hunter2", "--dry-run")

	expect(t, result, 1, "does not take the secret")

	if strings.Contains(result.Stdout+result.Stderr, "hunter2") {
		t.Errorf("the output shows the password:\n%s%s", result.Stdout, result.Stderr)
	}
}
