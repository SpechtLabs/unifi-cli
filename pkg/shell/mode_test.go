package shell_test

import (
	"testing"

	unifimocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/shell"
)

func TestModeTransitions(t *testing.T) {
	cases := []struct {
		name   string
		lines  []string
		prompt string
		mode   shell.ModeKind
		quit   bool
	}{
		{name: "the shell starts in exec mode", prompt: "home/Default> ", mode: shell.ModeExec},
		{name: "configure terminal", lines: []string{"configure terminal"}, prompt: "home/Default(config)# ", mode: shell.ModeConfig},
		{name: "conf t", lines: []string{"conf t"}, prompt: "home/Default(config)# ", mode: shell.ModeConfig},
		{name: "configure alone", lines: []string{"configure"}, prompt: "home/Default(config)# ", mode: shell.ModeConfig},
		{name: "configure twice stays", lines: []string{"conf t", "do conf t"}, prompt: "home/Default(config)# ", mode: shell.ModeConfig},
		{
			name: "interface", lines: []string{"conf t", `interface "Core Switch" NAS`},
			prompt: "home/Default(config-if:Core Switch/NAS)# ", mode: shell.ModeInterface,
		},
		{
			name: "interface abbreviated and unquoted", lines: []string{"conf t", "int Core NAS"},
			prompt: "home/Default(config-if:Core Switch/NAS)# ", mode: shell.ModeInterface,
		},
		{
			name: "interface by port number shows the port name", lines: []string{"conf t", "int Core 4"},
			prompt: "home/Default(config-if:Core Switch/Office Desk)# ", mode: shell.ModeInterface,
		},
		{
			name: "interface range", lines: []string{"conf t", "interface range Core Switch 1-3,8"},
			prompt: "home/Default(config-if-range:Core Switch/1-3,8)# ", mode: shell.ModeInterface,
		},
		{
			name: "device", lines: []string{"conf t", "device AP Living Room"},
			prompt: "home/Default(config-device:AP Living Room)# ", mode: shell.ModeDevice,
		},
		{
			name: "client", lines: []string{"conf t", "client Pixel 9"},
			prompt: "home/Default(config-client:Pixel 9)# ", mode: shell.ModeClient,
		},
		{
			name: "network", lines: []string{"conf t", "network IoT"},
			prompt: "home/Default(config-network:IoT)# ", mode: shell.ModeResource,
		},
		{
			name: "network name is canonicalized", lines: []string{"conf t", "network iot"},
			prompt: "home/Default(config-network:IoT)# ", mode: shell.ModeResource,
		},
		{
			name: "staged changes show a star", lines: []string{"conf t", "network IoT", "vlan 30"},
			prompt: "home/Default(config-network:IoT*)# ", mode: shell.ModeResource,
		},
		{
			name: "a new network is staged at once", lines: []string{"conf t", "network Lab"},
			prompt: "home/Default(config-network:Lab*)# ", mode: shell.ModeResource,
		},
		{
			name: "wifi", lines: []string{"conf t", "wifi Nordlicht Guest"},
			prompt: "home/Default(config-wifi:Nordlicht Guest)# ", mode: shell.ModeResource,
		},
		{
			name: "generic resource", lines: []string{"conf t", "resource PortProfile Trusted"},
			prompt: "home/Default(config-portprofile:Trusted)# ", mode: shell.ModeResource,
		},
		{
			name: "generic resource by plural", lines: []string{"conf t", "resource networks Trusted"},
			prompt: "home/Default(config-network:Trusted)# ", mode: shell.ModeResource,
		},
		{name: "exit goes up one mode", lines: []string{"conf t", "int Core NAS", "exit"}, prompt: "home/Default(config)# ", mode: shell.ModeConfig},
		{name: "exit twice reaches exec", lines: []string{"conf t", "int Core NAS", "exit", "exit"}, prompt: "home/Default> ", mode: shell.ModeExec},
		{name: "end returns to exec", lines: []string{"conf t", "int Core NAS", "end"}, prompt: "home/Default> ", mode: shell.ModeExec},
		{name: "end in exec mode is harmless", lines: []string{"end"}, prompt: "home/Default> ", mode: shell.ModeExec},
		{name: "exit in exec mode quits", lines: []string{"exit"}, prompt: "home/Default> ", mode: shell.ModeExec, quit: true},
		{name: "quit", lines: []string{"quit"}, prompt: "home/Default> ", mode: shell.ModeExec, quit: true},
		{name: "logout", lines: []string{"logout"}, prompt: "home/Default> ", mode: shell.ModeExec, quit: true},
		{name: "quit from a sub-mode", lines: []string{"conf t", "int Core NAS", "quit"}, prompt: "home/Default> ", mode: shell.ModeExec, quit: true},
		{
			name: "config commands work from a sub-mode", lines: []string{"conf t", "int Core NAS", "int Core 4"},
			prompt: "home/Default(config-if:Core Switch/Office Desk)# ", mode: shell.ModeInterface,
		},
		{
			name: "changing modes from a resource mode", lines: []string{"conf t", "network IoT", "device Core"},
			prompt: "home/Default(config-device:Core Switch)# ", mode: shell.ModeDevice,
		},
		{
			name: "renaming a port updates the prompt", lines: []string{"conf t", "int Core NAS", "description Storage"},
			prompt: "home/Default(config-if:Core Switch/Storage)# ", mode: shell.ModeInterface,
		},
		{name: "site switches the prompt", lines: []string{"site Lake House"}, prompt: "home/Lake House> ", mode: shell.ModeExec},
		{name: "site by reference", lines: []string{"site lake"}, prompt: "home/Lake House> ", mode: shell.ModeExec},
		{name: "abort leaves the resource mode", lines: []string{"conf t", "network IoT", "vlan 30", "abort"}, prompt: "home/Default(config)# ", mode: shell.ModeConfig},
		{name: "commit stays in the mode", lines: []string{"conf t", "network IoT", "vlan 30", "commit"}, prompt: "home/Default(config-network:IoT)# ", mode: shell.ModeResource},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, _ := newShell(t)
			result := run(t, engine, tc.lines...)

			if got := engine.Prompt().String(); got != tc.prompt {
				t.Errorf("prompt = %q, want %q", got, tc.prompt)
			}

			if engine.Mode() != tc.mode {
				t.Errorf("mode = %s, want %s", engine.Mode(), tc.mode)
			}

			if result.Quit != tc.quit {
				t.Errorf("quit = %v, want %v", result.Quit, tc.quit)
			}
		})
	}
}

func TestPromptParts(t *testing.T) {
	engine, _ := newShell(t)

	exec := engine.Prompt()
	if exec.Context != "home" || exec.Site != "Default" || exec.Mode != "" || exec.Privileged {
		t.Errorf("exec prompt = %+v", exec)
	}

	run(t, engine, "conf t", "int Core NAS")

	port := engine.Prompt()
	if port.Mode != "config-if:Core Switch/NAS" || !port.Privileged {
		t.Errorf("interface prompt = %+v", port)
	}
}

func TestSiteSwitch(t *testing.T) {
	engine, backend := newShell(t)

	result := run(t, engine, "site Lake House")
	assertContains(t, result.Output, `Now on site "Lake House".`)

	if got := backend.UseSiteCalls(); len(got) != 1 || got[0] != "Lake House" {
		t.Errorf("UseSite calls = %v", got)
	}

	run(t, engine, "show devices")

	listed := calls(backend, unifimocks.MethodDevices)
	if last := listed[len(listed)-1]; last.Site.Name != "Lake House" {
		t.Errorf("devices were listed on site %q after the switch", last.Site.Name)
	}

	unknown := engine.Execute(t.Context(), "site Nowhere")
	if unknown.Err == nil {
		t.Fatalf("switching to an unknown site succeeded")
	}

	assertContains(t, unknown.Problem, "Nowhere", "show sites")

	run(t, engine, "conf t")

	refused := engine.Execute(t.Context(), "do site Default")
	if refused.Err == nil {
		t.Fatalf("the site was switched from configuration mode")
	}

	assertContains(t, refused.Problem, "exec mode", "`end`")
}

func TestLeavingAResourceModeCommits(t *testing.T) {
	cases := []struct {
		name  string
		leave string
		mode  shell.ModeKind
	}{
		{name: "exit", leave: "exit", mode: shell.ModeConfig},
		{name: "end", leave: "end", mode: shell.ModeExec},
		{name: "quit", leave: "quit", mode: shell.ModeExec},
		{name: "another config command", leave: "device Core", mode: shell.ModeDevice},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, backend := newShell(t)
			run(t, engine, "conf t", "network IoT", "vlan 30")

			result := run(t, engine, tc.leave)
			assertContains(t, result.Output, "~ vlanId: 20 -> 30", `Network "IoT" updated.`)

			if !result.Changed {
				t.Errorf("the result does not report a change")
			}

			if updates := calls(backend, unifimocks.MethodUpdateResource); len(updates) != 1 {
				t.Fatalf("UpdateResource calls = %d, want 1", len(updates))
			}

			if engine.Mode() != tc.mode {
				t.Errorf("mode after %q = %s, want %s", tc.leave, engine.Mode(), tc.mode)
			}
		})
	}
}

func TestAFailingCommitKeepsTheMode(t *testing.T) {
	engine, backend := newShell(t)
	run(t, engine, "conf t", "network IoT", "vlan 30")

	backend.Controller.Err = failure("The controller rejected the object.")

	result := engine.Execute(t.Context(), "end")
	if result.Err == nil {
		t.Fatalf("leaving succeeded although the update failed")
	}

	assertContains(t, result.Output, "~ vlanId: 20 -> 30")
	assertContains(t, result.Problem, `The network "IoT" could not be updated.`, "`abort`", "The controller rejected the object.")

	if engine.Mode() != shell.ModeResource || !engine.Dirty() {
		t.Errorf("after a failed commit: mode = %s, dirty = %v; the staged changes must survive", engine.Mode(), engine.Dirty())
	}

	backend.Controller.Err = nil

	run(t, engine, "abort")

	if engine.Mode() != shell.ModeConfig {
		t.Errorf("mode after abort = %s", engine.Mode())
	}
}
