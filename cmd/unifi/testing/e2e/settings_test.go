//go:build e2e

package e2e_test

import (
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// manifest is the part of a manifest the specs look at.
type manifest struct {
	Kind     string `json:"kind"`
	Metadata struct {
		Name string `json:"name"`
		Site string `json:"site"`
		ID   string `json:"id"`
	} `json:"metadata"`
	Spec map[string]any `json:"spec"`
}

// object reads one configuration object as a manifest.
func object(cli *installation, args ...string) manifest {
	GinkgoHelper()

	outcome := cli.run(append(args, "-o", "json")...)
	Expect(outcome).To(succeed())
	Expect(outcome.stderr).To(BeEmpty())

	var found manifest
	Expect(json.Unmarshal([]byte(outcome.stdout), &found)).To(Succeed(), outcome.stdout)

	return found
}

// The specs create objects with names of their own and delete them again,
// before and after, so that a run that was interrupted does not break the
// next one.
var _ = Describe("Settings", func() {
	var cli *installation

	BeforeEach(func() {
		cli = signedIn()
	})

	Describe("networks, served by the official API", Ordered, func() {
		const network = "E2E Lab"

		var ordered *installation

		BeforeAll(func() {
			ordered = signedIn()
			ordered.run("networks", "delete", network, "--yes")
			DeferCleanup(func() { ordered.run("networks", "delete", network, "--yes") })
		})

		It("creates a network from flags", func() {
			create := ordered.run("networks", "create", network, "--vlan", "250", "--subnet", "192.168.250.1/24",
				"--management", "GATEWAY", "--enabled")

			Expect(create).To(succeed())
			Expect(create.stdout).To(ContainSubstring(`Created the network "E2E Lab".`))

			By("listing it")
			Expect(ordered.run("networks", "get").stdout).To(MatchRegexp(`E2E Lab\s+250\s+Gateway\s+192\.168\.250\.1/24\s+yes`))

			By("refusing to create it twice")
			again := ordered.run("networks", "create", network, "--vlan", "251", "--subnet", "192.168.251.1/24")
			Expect(again).To(exitWith(1))
			Expect(again.stderr).To(ContainSubstring("already exists"))
		})

		It("changes fields with typed flags, --set and --unset", func() {
			By("previewing with --dry-run, which changes nothing")
			preview := ordered.run("networks", "set", network, "--vlan", "251", "--dry-run")
			Expect(preview).To(succeed())
			Expect(preview.stdout).To(ContainSubstring("vlanId: 250 → 251"))
			Expect(object(ordered, "networks", "get", network).Spec).To(HaveKeyWithValue("vlanId", BeEquivalentTo(250)))

			By("changing a typed flag and a field path in one call")
			set := ordered.run("networks", "set", network, "--vlan", "251", "--set", "isolationEnabled=true")
			Expect(set).To(succeed())
			Expect(set.stdout).To(ContainSubstring("vlanId: 250 → 251"))

			spec := object(ordered, "networks", "get", network).Spec
			Expect(spec).To(HaveKeyWithValue("vlanId", BeEquivalentTo(251)))
			Expect(spec).To(HaveKeyWithValue("isolationEnabled", true))

			By("saying so when nothing would change")
			same := ordered.run("networks", "set", network, "--vlan", "251")
			Expect(same).To(succeed())
			Expect(same.stdout).To(ContainSubstring("Nothing to change"))

			By("removing a field")
			Expect(ordered.run("networks", "set", network, "--unset", "isolationEnabled")).To(succeed())
			Expect(object(ordered, "networks", "get", network).Spec).NotTo(HaveKey("isolationEnabled"))

			By("rejecting an assignment without a value")
			malformed := ordered.run("networks", "set", network, "--set", "vlanId")
			Expect(malformed).To(exitWith(1))
			Expect(malformed.stderr).To(ContainSubstring("--set path=value"))
		})

		It("disables and enables it", func() {
			By("asking before taking a network down")
			unconfirmed := ordered.run("networks", "disable", network)
			Expect(unconfirmed).To(exitWith(1))
			Expect(unconfirmed.stderr).To(ContainSubstring("--yes"))

			Expect(ordered.run("networks", "disable", network, "--yes")).To(succeed())
			Expect(object(ordered, "networks", "get", network).Spec).To(HaveKeyWithValue("enabled", false))

			Expect(ordered.run("networks", "enable", network)).To(succeed())
			Expect(object(ordered, "networks", "get", network).Spec).To(HaveKeyWithValue("enabled", true))
		})

		It("deletes it after confirmation", func() {
			unconfirmed := ordered.run("networks", "delete", network)
			Expect(unconfirmed).To(exitWith(1))
			Expect(unconfirmed.stderr).To(ContainSubstring("--yes"))

			Expect(ordered.run("networks", "delete", network, "--yes")).To(succeed())

			gone := ordered.run("networks", "describe", network)
			Expect(gone).To(exitWith(1))
			Expect(gone.stderr).To(ContainSubstring(`There is no network "E2E Lab"`))
		})
	})

	It("manages port profiles, served by the internal REST API", func() {
		const profile = "E2E Cameras"

		cli.run("port-profiles", "delete", profile, "--yes")
		DeferCleanup(func() { cli.run("port-profiles", "delete", profile, "--yes") })

		By("creating")
		Expect(cli.run("port-profiles", "create", profile, "--set", "forward=native", "--set", "poe_mode=auto")).To(succeed())
		Expect(cli.run("port-profiles", "get").stdout).To(MatchRegexp(`E2E Cameras\s+Native\s+auto`))

		By("changing")
		set := cli.run("port-profiles", "set", profile, "--set", "poe_mode=off")
		Expect(set).To(succeed())
		Expect(set.stdout).To(ContainSubstring("poe_mode: auto → off"))
		Expect(object(cli, "port-profiles", "describe", profile).Spec).To(HaveKeyWithValue("poe_mode", "off"))

		By("assigning it to a port, by name")
		DeferCleanup(func() { cli.run("ports", "set", coreSwitch, "16", "--profile", "All") })
		Expect(cli.run("ports", "set", coreSwitch, "16", "--profile", profile)).To(succeed())
		Expect(port(cli, "16").Profile).To(Equal(profile))
		Expect(cli.run("ports", "set", coreSwitch, "16", "--profile", "All")).To(succeed())

		By("deleting")
		Expect(cli.run("port-profiles", "delete", profile, "--yes")).To(succeed())
		Expect(cli.run("port-profiles", "get").stdout).NotTo(ContainSubstring(profile))
	})

	It("manages content filters, served by the internal v2 API", func() {
		const filter = "E2E content filter"

		cli.run("content-filters", "delete", filter, "--yes")
		DeferCleanup(func() { cli.run("content-filters", "delete", filter, "--yes") })

		Expect(cli.run("content-filters", "create", filter, "--set", "categories=[ADVERTISEMENT]")).To(succeed())
		Expect(cli.run("content-filters", "disable", filter, "--yes")).To(succeed())
		Expect(object(cli, "content-filters", "get", filter).Spec).To(HaveKeyWithValue("enabled", false))
		Expect(cli.run("content-filters", "delete", filter, "--yes")).To(succeed())
	})

	It("changes one port of a device and keeps the others", func() {
		const device = "Office Switch"

		DeferCleanup(func() { cli.run("devices", "set", device, "--unset", "port_overrides.3", "--yes") })

		before := cli.run("ports", "get", device, "--output", "json").stdout
		Expect(cli.run("devices", "set", device, "--set", "port_overrides.3.name=E2E port", "--dry-run")).To(succeed())
		Expect(cli.run("ports", "get", device, "--output", "json").stdout).To(Equal(before))

		Expect(cli.run("devices", "set", device, "--set", "port_overrides.3.name=E2E port", "--yes")).To(succeed())
		Expect(cli.run("ports", "get", device).stdout).To(ContainSubstring("E2E port"))
	})

	It("manages traffic rules, served by the internal v2 API", func() {
		const rule = "E2E block gaming at night"

		cli.run("traffic", "rules", "delete", rule, "--yes")
		DeferCleanup(func() { cli.run("traffic", "rules", "delete", rule, "--yes") })

		By("creating")
		create := cli.run("traffic", "rules", "create", rule,
			"--set", "action=BLOCK", "--set", "matching_target=INTERNET", "--set", "enabled=true")
		Expect(create).To(succeed())
		Expect(cli.run("traffic", "rules", "get").stdout).To(MatchRegexp(`E2E block gaming at night\s+Block\s+Internet\s+yes`))

		By("disabling and enabling")
		Expect(cli.run("traffic", "rules", "disable", rule, "--yes")).To(succeed())
		Expect(object(cli, "traffic", "rules", "get", rule).Spec).To(HaveKeyWithValue("enabled", false))
		Expect(cli.run("traffic", "rules", "enable", rule)).To(succeed())
		Expect(object(cli, "traffic", "rules", "get", rule).Spec).To(HaveKeyWithValue("enabled", true))

		By("deleting")
		Expect(cli.run("traffic", "rules", "delete", rule, "--yes")).To(succeed())
		Expect(cli.run("traffic", "rules", "describe", rule)).To(exitWith(1))
	})

	It("changes a singleton setting by key and by its typed shortcut", func() {
		DeferCleanup(func() { cli.run("settings", "set", "mgmt", "--set", "led_enabled=true") })

		By("listing the settings")
		Expect(cli.run("settings", "get").stdout).To(MatchRegexp(`mgmt\s+\d+\s+Device management`))

		By("changing a field by its path")
		set := cli.run("settings", "set", "mgmt", "--set", "led_enabled=false")
		Expect(set).To(succeed())
		Expect(set.stdout).To(ContainSubstring("led_enabled: true → false"))
		Expect(object(cli, "settings", "get", "mgmt").Spec).To(HaveKeyWithValue("led_enabled", false))

		By("seeing the change through the shortcut")
		Expect(cli.run("settings", "management", "get").stdout).To(MatchRegexp(`Status LEDs\s+no`))

		By("changing it back through the shortcut's typed flag")
		back := cli.run("settings", "management", "set", "--led=true")
		Expect(back).To(succeed())
		Expect(back.stdout).To(ContainSubstring("Status LEDs: false → true"))
		Expect(object(cli, "settings", "get", "mgmt").Spec).To(HaveKeyWithValue("led_enabled", true))

		By("having no create or delete: settings always exist")
		Expect(cli.run("settings", "delete", "mgmt")).To(exitWith(1))
	})

	It("redacts secrets unless asked to show them", func() {
		const (
			wifi       = "E2E Secret Net"
			passphrase = "correct-horse-battery-staple"
		)

		cli.run("wifi", "delete", wifi, "--yes")
		DeferCleanup(func() { cli.run("wifi", "delete", wifi, "--yes") })

		create := cli.runWithInput(passphrase+"\n", "wifi", "create", wifi,
			"--security", "WPA2_PERSONAL", "--network", "IoT", "--passphrase-stdin")
		Expect(create).To(succeed())
		Expect(create.stdout).NotTo(ContainSubstring(passphrase))

		By("redacting in YAML and JSON by default")
		for _, format := range []string{"yaml", "json"} {
			redacted := cli.run("wifi", "get", wifi, "-o", format)
			Expect(redacted).To(succeed())
			Expect(redacted.stdout).To(ContainSubstring("<redacted>"), format)
			Expect(redacted.stdout).NotTo(ContainSubstring(passphrase), format)
		}

		By("redacting in an export")
		export := cli.run("export", "wifi-broadcasts")
		Expect(export).To(succeed())
		Expect(export.stdout).NotTo(ContainSubstring(passphrase))

		By("showing the secret with --show-secrets in structured output")
		shown := cli.run("wifi", "get", wifi, "-o", "yaml", "--show-secrets")
		Expect(shown).To(succeed())
		Expect(shown.stdout).To(ContainSubstring("passphrase: " + passphrase))

		By("never showing it in the text view, not even with --show-secrets")
		text := cli.run("wifi", "describe", wifi, "--show-secrets")
		Expect(text).To(succeed())
		Expect(text.stdout).To(ContainSubstring("<redacted>"))
		Expect(text.stdout).NotTo(ContainSubstring(passphrase))

		By("keeping the secret when a redacted manifest is applied")
		reapply := cli.runWithInput(cli.run("wifi", "get", wifi, "-o", "yaml").stdout, "apply", "-f", "-")
		Expect(reapply).To(succeed())
		Expect(reapply.stdout).To(ContainSubstring("Nothing to change"))
		Expect(cli.run("wifi", "get", wifi, "-o", "yaml", "--show-secrets").stdout).To(ContainSubstring(passphrase))
	})

	Describe("WiFi passphrases", func() {
		const (
			wifi       = "E2E Passphrase Net"
			passphrase = "correct-horse-battery-staple"
		)

		BeforeEach(func() {
			cli.run("wifi", "delete", wifi, "--yes")
			DeferCleanup(func() { cli.run("wifi", "delete", wifi, "--yes") })
		})

		It("refuses to create a protected network without a passphrase", func() {
			create := cli.run("wifi", "create", wifi, "--security", "WPA2_PERSONAL", "--network", "IoT")

			Expect(create).To(exitWith(1))
			Expect(create.stderr).To(ContainSubstring("--passphrase-stdin"))
			Expect(cli.run("wifi", "get", wifi)).To(exitWith(1), "nothing was created")
		})

		It("refuses a passphrase that is too short", func() {
			create := cli.runWithInput("short\n", "wifi", "create", wifi,
				"--security", "WPA2_PERSONAL", "--network", "IoT", "--passphrase-stdin")

			Expect(create).To(exitWith(1))
			Expect(create.stderr).To(ContainSubstring("8"))
			Expect(create.stderr).NotTo(ContainSubstring("short\n"))
			Expect(cli.run("wifi", "get", wifi)).To(exitWith(1))
		})

		It("reads the passphrase from standard input, at creation and on a change", func() {
			By("creating")
			create := cli.runWithInput(passphrase+"\n", "wifi", "create", wifi,
				"--security", "WPA2_PERSONAL", "--network", "IoT", "--passphrase-stdin")
			Expect(create).To(succeed())
			Expect(create.stdout + create.stderr).NotTo(ContainSubstring(passphrase))
			Expect(cli.run("wifi", "get", wifi, "-o", "yaml", "--show-secrets").stdout).To(ContainSubstring("passphrase: " + passphrase))

			By("changing")
			change := cli.runWithInput("another-long-passphrase\n", "wifi", "set", wifi, "--passphrase-stdin")
			Expect(change).To(succeed())
			Expect(change.stdout).To(ContainSubstring("<redacted>"))
			Expect(change.stdout + change.stderr).NotTo(ContainSubstring("another-long-passphrase"))
			Expect(cli.run("wifi", "get", wifi, "-o", "yaml", "--show-secrets").stdout).To(ContainSubstring("passphrase: another-long-passphrase"))
		})

		It("takes the passphrase of a new network through --set-stdin as well", func() {
			create := cli.runWithInput(passphrase+"\n", "wifi", "create", wifi,
				"--security", "WPA2_PERSONAL", "--network", "IoT", "--set-stdin", "securityConfiguration.passphrase")

			Expect(create).To(succeed())
			Expect(create.stdout + create.stderr).NotTo(ContainSubstring(passphrase))

			By("storing what arrived on standard input, without the trailing newline")
			Expect(cli.run("wifi", "get", wifi, "-o", "json", "--show-secrets").stdout).To(
				ContainSubstring(`"passphrase": "` + passphrase + `"`))

			By("redacting it everywhere else")
			Expect(cli.run("wifi", "get", wifi, "-o", "yaml").stdout).To(ContainSubstring("passphrase: <redacted>"))
		})

		It("creates an open network without one", func() {
			create := cli.run("wifi", "create", wifi, "--security", "OPEN", "--network", "Guest")

			Expect(create).To(succeed())
			Expect(cli.run("wifi", "get").stdout).To(MatchRegexp(`E2E Passphrase Net\s+Standard\s+Open\s+Guest`))
		})

		It("refuses to apply a manifest of a protected network without a passphrase", func() {
			manifest := "apiVersion: " + manifestAPIVersion + "\nkind: WifiBroadcast\nmetadata:\n  name: " + wifi + "\nspec:\n" +
				"  type: STANDARD\n  enabled: true\n  network:\n    type: NATIVE\n  securityConfiguration:\n    type: WPA2_PERSONAL\n"

			refused := cli.runWithInput(manifest, "apply", "-f", "-")
			Expect(refused).To(exitWith(1))
			Expect(refused.stderr).To(ContainSubstring("passphrase"))
			Expect(cli.run("wifi", "get", wifi)).To(exitWith(1))

			By("applying it with the passphrase")
			Expect(cli.runWithInput(manifest+"    passphrase: "+passphrase+"\n", "apply", "-f", "-")).To(succeed())

			By("keeping the passphrase when the redacted export is applied again")
			exported := cli.run("wifi", "get", wifi, "-o", "yaml")
			Expect(exported.stdout).To(ContainSubstring("passphrase: <redacted>"))
			Expect(cli.runWithInput(exported.stdout, "apply", "-f", "-")).To(succeed())
			Expect(cli.run("wifi", "get", wifi, "-o", "yaml", "--show-secrets").stdout).To(ContainSubstring("passphrase: " + passphrase))
		})
	})

	It("rejects a field no object of the kind has, unless forced", func() {
		DeferCleanup(func() { cli.run("networks", "set", "Guest", "--unset", "e2eFutureField", "--force") })

		typo := cli.run("networks", "set", "Guest", "--set", "isolationEnabld=true")
		Expect(typo).To(exitWith(1))
		Expect(typo.stderr).To(ContainSubstring(`Did you mean "isolationEnabled"`))
		Expect(typo.stderr).To(ContainSubstring("--force"))
		Expect(object(cli, "networks", "get", "Guest").Spec).NotTo(HaveKey("isolationEnabld"))

		forced := cli.run("networks", "set", "Guest", "--set", "e2eFutureField=1", "--force")
		Expect(forced).To(succeed())
		Expect(object(cli, "networks", "get", "Guest").Spec).To(HaveKey("e2eFutureField"))
	})

	It("asks which object is meant when two share a name", func() {
		ambiguous := cli.run("dns", "describe", "nas.home.arpa")
		Expect(ambiguous).To(exitWith(1))
		Expect(ambiguous.stderr).To(ContainSubstring("--id"))
		Expect(ambiguous.stderr).To(ContainSubstring("AAAA_RECORD"))

		By("picking one with --id")
		records := cli.run("dns", "get", "--filter", `name == "nas.home.arpa"`, "-o", "json")
		Expect(records).To(succeed())

		var found []manifest
		Expect(json.Unmarshal([]byte(records.stdout), &found)).To(Succeed(), records.stdout)
		Expect(found).To(HaveLen(2))

		picked := cli.run("dns", "describe", "--id", found[0].Metadata.ID)
		Expect(picked).To(succeed())
		Expect(picked.stdout).To(ContainSubstring("nas.home.arpa"))
	})

	It("removes a field of a setting with --unset", func() {
		DeferCleanup(func() { cli.run("settings", "set", "ntp", "--set", "ntp_server_4=") })

		Expect(cli.run("settings", "set", "ntp", "--set", "ntp_server_4=time.example.net")).To(succeed())
		Expect(cli.run("settings", "set", "ntp", "--unset", "ntp_server_4")).To(succeed())
		Expect(object(cli, "settings", "get", "ntp").Spec).NotTo(HaveKeyWithValue("ntp_server_4", "time.example.net"))
	})

	It("checks the range of typed flags before sending them", func() {
		DeferCleanup(func() { cli.run("networks", "delete", "E2E Too Big", "--yes") })

		vlan := cli.run("networks", "create", "E2E Too Big", "--vlan", "5000", "--subnet", "192.168.77.1/24")
		Expect(vlan).To(exitWith(1))
		Expect(vlan.stderr).To(ContainSubstring("1 to 4094"))
		Expect(cli.run("networks", "get", "E2E Too Big")).To(exitWith(1), "nothing was created")

		hour := cli.run("settings", "updates", "set", "--hour", "25")
		Expect(hour).To(exitWith(1))
		Expect(hour.stderr).To(ContainSubstring("0 to 23"))

		mode := cli.run("settings", "cybersecure", "set", "--mode", "paranoid")
		Expect(mode).To(exitWith(1))
		Expect(mode.stderr).To(ContainSubstring("ids"))
	})
})
