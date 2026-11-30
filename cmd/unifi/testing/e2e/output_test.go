//go:build e2e

package e2e_test

import (
	"encoding/json"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.yaml.in/yaml/v4"
)

const contextReadOnly = "readonly"

var _ = Describe("Permissions", func() {
	var cli *installation

	BeforeEach(func() {
		cli = newInstallation()
		cli.login(contextReadOnly, shared.readOnlyAPIKey)
	})

	It("reads everything with a read-only API key", func() {
		for _, args := range [][]string{
			{"clients", "get"}, {"devices", "get"}, {"ports", "get", coreSwitch}, {"networks", "get"},
			{"settings", "get"}, {"events", "get", "--limit", "5"}, {"export", "networks"}, {"dashboard", "--once"},
		} {
			Expect(cli.run(args...)).To(succeed(), "unifi %s", strings.Join(args, " "))
		}
	})

	DescribeTable("refuses to write with a read-only API key and says why",
		func(args ...string) {
			write := cli.run(args...)

			Expect(write).To(exitWith(1))
			Expect(write.stdout).NotTo(ContainSubstring("✓"), "nothing may be reported as done")
			Expect(write.stderr).To(ContainSubstring("The API key is not allowed to do this."))
			Expect(write.stderr).To(ContainSubstring("write access"), "the advice names the missing permission")
			Expect(write.stderr).To(ContainSubstring("unifi login"), "the advice says how to switch keys")
			Expect(write.stderr).NotTo(ContainSubstring(shared.readOnlyAPIKey))
		},
		Entry("renaming a port", "ports", "rename", coreSwitch, "14", "Read Only"),
		Entry("turning PoE off", "ports", "poe", coreSwitch, "16", "off"),
		Entry("restarting a device", "devices", "restart", "AP Office", "--yes"),
		Entry("blocking a client", "clients", "block", "Kindle", "--yes"),
		Entry("creating a network", "networks", "create", "E2E Read Only", "--vlan", "254", "--subnet", "192.168.254.1/24"),
		Entry("changing a network", "networks", "set", "IoT", "--vlan", "22"),
		Entry("deleting a port profile", "port-profiles", "delete", "IoT", "--yes"),
		Entry("changing a traffic rule", "traffic", "rules", "enable", "Kids bedtime"),
		Entry("changing a setting", "settings", "set", "mgmt", "--set", "led_enabled=false"),
	)

	It("fails an apply that would change something, after showing the plan", func() {
		manifest := networkManifest("E2E Read Only", "254")

		By("letting diff show the plan: comparing only reads")
		diff := cli.runWithInput(manifest, "diff", "-f", "-")
		Expect(diff).To(exitWith(exitChanges))

		By("failing the apply")
		apply := cli.runWithInput(manifest, "apply", "-f", "-")
		Expect(apply).To(exitWith(1))
		Expect(apply.stdout + apply.stderr).To(ContainSubstring("not allowed"))

		By("leaving the site untouched")
		Expect(cli.run("networks", "get", "E2E Read Only")).To(exitWith(1))
	})
})

var _ = Describe("The output contract", func() {
	var cli *installation

	BeforeEach(func() {
		cli = signedIn()
	})

	readCommands := [][]string{
		{"version"},
		{"sites", "get"},
		{"sites", "get", siteLake},
		{"ctx", "get"},
		{"ctx", "current"},
		{"ctx", "describe"},
		{"config", "get"},
		{"config", "path"},
		{"config", "view"},
		{"theme", "get"},
		{"prompt", "show"},
		{"clients", "get"},
		{"clients", "get", "NAS"},
		{"clients", "describe", "Galaxy S25"},
		{"devices", "get"},
		{"devices", "describe", coreSwitch},
		{"ports", "get"},
		{"ports", "get", coreSwitch},
		{"ports", "get", coreSwitch, "NAS"},
		{"events", "get", "--limit", "5"},
		{"users", "get"},
		{"users", "describe", "admin"},
		{"dashboard"},
		{"topology"},
		{"resources", "get"},
		{"networks", "get"},
		{"networks", "describe", "IoT"},
		{"wifi", "get"},
		{"firewall", "zones", "get"},
		{"firewall", "policies", "get"},
		{"firewall", "groups", "get"},
		{"acls", "get"},
		{"dns", "get"},
		{"ddns", "get"},
		{"internet", "get"},
		{"known-clients", "get"},
		{"port-forwards", "get"},
		{"port-profiles", "get"},
		{"radius", "get"},
		{"routes", "get"},
		{"traffic", "lists", "get"},
		{"traffic", "routes", "get"},
		{"traffic", "rules", "get"},
		{"vouchers", "get"},
		{"vpn", "clients", "get"},
		{"vpn", "servers", "get"},
		{"vpn", "site-to-site", "get"},
		{"settings", "get"},
		{"settings", "describe", "mgmt"},
		{"settings", "management", "get"},
		{"settings", "updates", "get"},
		{"settings", "cybersecure", "get"},
		{"settings", "ha", "get"},
		{"export", "networks"},
	}

	It("prints parseable JSON and nothing else for every read command", func() {
		for _, args := range readCommands {
			outcome := cli.run(append(append([]string{}, args...), "--output", "json")...)
			command := "unifi " + strings.Join(args, " ") + " --output json"

			Expect(outcome).To(succeed(), command)
			Expect(outcome.stderr).To(BeEmpty(), command)
			Expect(json.Valid([]byte(outcome.stdout))).To(BeTrue(), "%s printed:\n%s", command, outcome.stdout)
			Expect(hasANSI(outcome.stdout)).To(BeFalse(), command)
		}
	})

	It("prints parseable YAML and nothing else for every read command", func() {
		for _, args := range readCommands {
			outcome := cli.run(append(append([]string{}, args...), "--output", "yaml")...)
			command := "unifi " + strings.Join(args, " ") + " --output yaml"

			Expect(outcome).To(succeed(), command)
			Expect(outcome.stderr).To(BeEmpty(), command)
			Expect(hasANSI(outcome.stdout)).To(BeFalse(), command)

			decoder := yaml.NewDecoder(strings.NewReader(outcome.stdout))

			documents := 0

			for {
				var document any

				decodeErr := decoder.Decode(&document)
				if decodeErr != nil {
					Expect(decodeErr.Error()).To(Equal("EOF"), "%s printed:\n%s", command, outcome.stdout)

					break
				}

				documents++
			}

			Expect(documents).To(BeNumerically(">", 0), command)
		}
	})

	It("keeps structured output free of styling even when color is forced", func() {
		forced := cli.runWithEnv(map[string]string{"CLICOLOR_FORCE": "1", "COLORTERM": "truecolor"}, "devices", "get", "-o", "json")

		Expect(forced).To(succeed())
		Expect(hasANSI(forced.stdout)).To(BeFalse())
		Expect(json.Valid([]byte(forced.stdout))).To(BeTrue())
	})

	It("rejects an unknown format and lists the valid ones", func() {
		outcome := cli.run("clients", "get", "--output", "xml")

		Expect(outcome).To(exitWith(1))
		Expect(outcome.stdout).To(BeEmpty())
		Expect(outcome.stderr).To(ContainSubstring("text, wide, json, yaml"))
	})

	It("uses the configured default format, which --output overrides", func() {
		Expect(cli.run("config", "set", "output", "json")).To(succeed())

		configured := cli.run("sites", "get")
		Expect(configured).To(succeed())
		Expect(json.Valid([]byte(configured.stdout))).To(BeTrue())

		overridden := cli.run("sites", "get", "--output", "text")
		Expect(overridden).To(succeed())
		Expect(overridden.stdout).To(ContainSubstring("NAME"))
	})

	Describe("styling", func() {
		textCommands := [][]string{
			{"devices", "get"}, {"clients", "get"}, {"ports", "get", coreSwitch}, {"events", "get", "--limit", "5"},
			{"dashboard", "--once"}, {"topology"}, {"networks", "describe", "IoT"}, {"ctx", "describe"},
		}

		It("prints no escape sequences into a pipe", func() {
			for _, args := range textCommands {
				outcome := cli.run(args...)

				Expect(outcome).To(succeed())
				Expect(hasANSI(outcome.stdout)).To(BeFalse(), "unifi %s", strings.Join(args, " "))
			}

			By("including errors on standard error")
			failed := cli.run("clients", "describe", "Toaster")
			Expect(failed).To(exitWith(1))
			Expect(hasANSI(failed.stderr)).To(BeFalse())
		})

		It("styles the output when CLICOLOR_FORCE is set", func() {
			forced := map[string]string{"CLICOLOR_FORCE": "1", "COLORTERM": "truecolor"}

			for _, args := range textCommands {
				outcome := cli.runWithEnv(forced, args...)

				Expect(outcome).To(succeed())
				Expect(hasANSI(outcome.stdout)).To(BeTrue(), "unifi %s", strings.Join(args, " "))
			}

			By("including errors on standard error")
			failed := cli.runWithEnv(forced, "clients", "describe", "Toaster")
			Expect(failed).To(exitWith(1))
			Expect(hasANSI(failed.stderr)).To(BeTrue())
		})

		It("renders the same text with and without styling", func() {
			plain := cli.run("devices", "get")
			styled := cli.runWithEnv(map[string]string{"CLICOLOR_FORCE": "1", "COLORTERM": "truecolor"}, "devices", "get")

			Expect(ansiPattern.ReplaceAllString(styled.stdout, "")).To(Equal(plain.stdout))
		})

		It("uses the theme and color scheme asked for", func() {
			forced := map[string]string{"CLICOLOR_FORCE": "1", "COLORTERM": "truecolor"}

			standard := cli.runWithEnv(forced, "devices", "get")
			nord := cli.runWithEnv(forced, "devices", "get", "--theme", "nord")
			nordLight := cli.runWithEnv(forced, "devices", "get", "--theme", "nord", "--color-scheme", "light")

			Expect(nord).To(succeed())
			Expect(nordLight).To(succeed())
			Expect(nord.stdout).NotTo(Equal(standard.stdout))
			Expect(nordLight.stdout).NotTo(Equal(nord.stdout))

			By("persisting a theme with `theme use`")
			Expect(cli.run("theme", "use", "nord")).To(succeed())
			Expect(cli.runWithEnv(forced, "devices", "get").stdout).To(Equal(nord.stdout))

			By("rejecting a theme that does not exist")
			bogus := cli.run("devices", "get", "--theme", "vaporwave")
			Expect(bogus).To(exitWith(1))
			Expect(bogus.stderr).To(ContainSubstring("unifi theme get"))
		})

		It("respects NO_COLOR", func() {
			outcome := cli.runWithEnv(map[string]string{"NO_COLOR": "1"}, "devices", "get")

			Expect(outcome).To(succeed())
			Expect(hasANSI(outcome.stdout)).To(BeFalse())
		})

		It("lets CLICOLOR_FORCE override NO_COLOR, as the color library documents", func() {
			outcome := cli.runWithEnv(map[string]string{"NO_COLOR": "1", "CLICOLOR_FORCE": "1"}, "devices", "get")

			Expect(outcome).To(succeed())
			Expect(hasANSI(outcome.stdout)).To(BeTrue())
		})
	})
})
