//go:build e2e

package e2e_test

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// candidates asks the binary for the completions of a command line, the way
// the shell scripts do, and returns the values without their descriptions.
func candidates(cli *installation, words ...string) []string {
	GinkgoHelper()

	outcome := cli.run(append([]string{"__complete"}, words...)...)
	Expect(outcome).To(succeed())

	values := []string{}

	for line := range strings.SplitSeq(outcome.stdout, "\n") {
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}

		values = append(values, strings.SplitN(line, "\t", 2)[0])
	}

	Expect(outcome.stdout).To(MatchRegexp(`(?m)^:4$`), "resource names complete without falling back to files")

	return values
}

var _ = Describe("Shell completion", func() {
	var cli *installation

	BeforeEach(func() {
		cli = signedIn()
	})

	It("prints a completion script for every supported shell", func() {
		for shell, marker := range map[string]string{
			"bash":       "# bash completion",
			"zsh":        "#compdef unifi",
			"fish":       "# fish completion for unifi",
			"powershell": "Register-ArgumentCompleter",
		} {
			script := cli.run("completion", shell)

			Expect(script).To(succeed(), shell)
			Expect(script.stdout).To(ContainSubstring(marker), shell)
			Expect(script.stderr).To(BeEmpty(), shell)
		}

		unknown := cli.run("completion", "tcsh")
		Expect(unknown).To(exitWith(1))
		Expect(unknown.stderr).To(ContainSubstring("bash, zsh, fish, powershell"))
	})

	It("completes client names from the controller", func() {
		names := candidates(cli, "clients", "get", "")

		Expect(names).To(ContainElements("NAS", "Galaxy S25", "Apple TV"))
	})

	It("completes device names, then the port names of that device", func() {
		Expect(candidates(cli, "ports", "set", "")).To(ContainElements(coreSwitch, garageSwitch))

		ports := candidates(cli, "ports", "set", coreSwitch, "")
		Expect(ports).To(ContainElements("NAS", "Uplink UDM", "Intercom"))
		Expect(ports).To(HaveLen(26))
	})

	It("completes the names of configuration objects", func() {
		Expect(candidates(cli, "networks", "describe", "")).To(ContainElements("IoT", "Trusted", "Guest"))
		Expect(candidates(cli, "wifi", "set", "")).To(ContainElement("Nordlicht"))
		Expect(candidates(cli, "settings", "describe", "")).To(ContainElements("mgmt", "ntp"))
		Expect(candidates(cli, "export", "")).To(ContainElements("networks", "wifi", "port-profiles"))
	})

	It("completes the values of the global flags", func() {
		By("--context, from the configuration")
		cli.login("lake", shared.apiKey, "--site", siteLake, "--no-switch")
		Expect(candidates(cli, "--context", "")).To(ConsistOf("demo", "lake"))

		By("--site, from the controller")
		Expect(candidates(cli, "--site", "")).To(ConsistOf(siteDefault, siteLake))

		By("--theme, from the built-in themes")
		Expect(candidates(cli, "--theme", "")).To(ContainElements("unifi", "nord", "dracula"))

		By("--output")
		Expect(candidates(cli, "--output", "")).To(Equal([]string{"text", "wide", "json", "yaml"}))

		By("--color-scheme")
		Expect(candidates(cli, "--color-scheme", "")).To(ConsistOf("auto", "dark", "light"))
	})

	It("completes names of the site selected with --site", func() {
		Expect(candidates(cli, "--site", siteLake, "devices", "describe", "")).To(
			ConsistOf("Lake House Gateway", "Lake House Switch", "AP Lake House"))
	})

	It("completes enumerated flag values and verbs", func() {
		Expect(candidates(cli, "clients", "get", "--sort", "")).To(ContainElements("name", "signal", "usage"))
		Expect(candidates(cli, "devices", "get", "--type", "")).To(ConsistOf("gateway", "switch", "ap"))
		Expect(candidates(cli, "ports", "poe", coreSwitch, "NAS", "")).To(ConsistOf("on", "off", "auto", "cycle"))
	})

	It("stays quiet instead of failing when it cannot reach the controller", func() {
		offline := newInstallation()

		outcome := offline.run("__complete", "clients", "get", "")

		Expect(outcome).To(succeed(), "a completion that fails would break the user's shell")
		Expect(outcome.stdout).NotTo(ContainSubstring("✗"))
	})
})
