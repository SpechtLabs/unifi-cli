//go:build e2e

package e2e_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// port reads one port of the Core Switch as the API type.
func port(cli *installation, name string) api.Port {
	GinkgoHelper()

	var found api.Port
	decodeJSON(cli.run("ports", "get", coreSwitch, name, "-o", "json"), &found)

	return found
}

// The spare ports 14 to 16 of the Core Switch have no link in the demo data
// set, so the specs may rename, disable and unpower them freely. Each spec
// restores what it changes: the mock controller keeps its state between
// specs and between runs of the suite.
var _ = Describe("Ports", func() {
	var cli *installation

	BeforeEach(func() {
		cli = signedIn()
	})

	Describe("reading", func() {
		It("draws every switch and gateway as a faceplate", func() {
			ports := cli.run("ports", "get")

			Expect(ports).To(succeed())
			Expect(ports.stdout).To(ContainSubstring("─ Core Switch ─"))
			Expect(ports.stdout).To(ContainSubstring("─ Garage Switch ─"))
			Expect(ports.stdout).To(ContainSubstring("─ Dream Machine Pro Max ─"))
			Expect(ports.stdout).To(ContainSubstring("PoE"))
		})

		It("lists the ports of one device and narrows them", func() {
			all := cli.run("ports", "get", coreSwitch)
			Expect(all).To(succeed())
			Expect(all.stdout).To(ContainSubstring("Uplink UDM"))
			Expect(all.stdout).To(ContainSubstring("NAS"))

			By("--poe keeps the ports that deliver power")
			var powered []api.Port
			decodeJSON(cli.run("ports", "get", coreSwitch, "--poe", "-o", "json"), &powered)
			Expect(powered).NotTo(BeEmpty())

			for _, entry := range powered {
				Expect(entry.PoEActive).To(BeTrue(), entry.Name)
			}

			By("--down keeps the ports without link")
			var down []api.Port
			decodeJSON(cli.run("ports", "get", coreSwitch, "--down", "-o", "json"), &down)
			Expect(down).NotTo(BeEmpty())

			for _, entry := range down {
				Expect(entry.Up).To(BeFalse(), entry.Name)
			}
		})

		It("shows one port by name and by number", func() {
			byName := port(cli, "NAS")
			byNumber := port(cli, "26")

			Expect(byName.Idx).To(Equal(26))
			Expect(byNumber).To(Equal(byName))

			text := cli.run("ports", "get", coreSwitch, "NAS")
			Expect(text).To(succeed())
			Expect(text.stdout).To(ContainSubstring("port 26 of Core Switch"))
		})

		It("explains a port that does not exist", func() {
			unknown := cli.run("ports", "get", coreSwitch, "Jacuzzi")
			Expect(unknown).To(exitWith(1))
			Expect(unknown.stderr).To(ContainSubstring(`no port named "Jacuzzi"`))

			outOfRange := cli.run("ports", "get", coreSwitch, "99")
			Expect(outOfRange).To(exitWith(1))
			Expect(outOfRange.stderr).To(ContainSubstring("numbered 1 to 26"))

			accessPoint := cli.run("ports", "get", "AP Office")
			Expect(accessPoint).To(exitWith(1))
			Expect(accessPoint.stderr).To(ContainSubstring("has no ports"))
		})
	})

	Describe("renaming", func() {
		It("renames a port by number and finds it by its new name afterwards", func() {
			DeferCleanup(func() { cli.run("ports", "rename", coreSwitch, "14", "Port 14") })

			rename := cli.run("ports", "rename", coreSwitch, "14", "Aquarium")
			Expect(rename).To(succeed())
			Expect(rename.stdout).To(ContainSubstring(`Renamed port 14 on Core Switch to "Aquarium".`))

			By("looking the port up by its new name")
			Expect(port(cli, "Aquarium").Idx).To(Equal(14))

			By("seeing the name from a second installation: it lives on the controller")
			other := signedIn()
			Expect(port(other, "Aquarium").Idx).To(Equal(14))

			By("renaming it again by its name")
			Expect(cli.run("ports", "rename", coreSwitch, "Aquarium", "Reef Tank")).To(succeed())
			Expect(port(cli, "14").Name).To(Equal("Reef Tank"))

			By("no longer knowing the name it had in between")
			Expect(cli.run("ports", "get", coreSwitch, "Aquarium")).To(exitWith(1))
		})

		It("changes several settings at once with `ports set`", func() {
			DeferCleanup(func() {
				cli.run("ports", "set", coreSwitch, "15", "--name", "Port 15", "--profile", "All", "--poe", "auto")
			})

			set := cli.run("ports", "set", coreSwitch, "15", "--name", "Camera Porch", "--profile", "IoT", "--poe", "off")
			Expect(set).To(succeed())

			changed := port(cli, "Camera Porch")
			Expect(changed.Idx).To(Equal(15))
			Expect(changed.Profile).To(Equal("IoT"))
			Expect(changed.PoEMode).To(Equal(api.PoEMode("off")))

			By("refusing a call that changes nothing")
			nothing := cli.run("ports", "set", coreSwitch, "15")
			Expect(nothing).To(exitWith(1))
			Expect(nothing.stderr).To(ContainSubstring("Nothing to change"))

			By("refusing a profile that does not exist, and naming the ones that do")
			bogus := cli.run("ports", "set", coreSwitch, "15", "--profile", "Nonexistent")
			Expect(bogus).To(exitWith(1))
			Expect(bogus.stderr).To(ContainSubstring("Trunk"))
		})
	})

	Describe("power over Ethernet", func() {
		It("turns PoE off and back to auto", func() {
			DeferCleanup(func() { cli.run("ports", "poe", coreSwitch, "16", "auto") })

			By("turning it off on a port that powers nothing, which needs no confirmation")
			off := cli.run("ports", "poe", coreSwitch, "16", "off")
			Expect(off).To(succeed())
			Expect(port(cli, "16").PoEMode).To(Equal(api.PoEMode("off")))

			By("turning it back on")
			auto := cli.run("ports", "poe", coreSwitch, "16", "auto")
			Expect(auto).To(succeed())
			Expect(port(cli, "16").PoEMode).To(Equal(api.PoEMode("auto")))
		})

		It("asks before cutting the power of a device", func() {
			unconfirmed := cli.run("ports", "poe", coreSwitch, "Intercom", "off")

			Expect(unconfirmed).To(exitWith(1))
			Expect(unconfirmed.stderr).To(ContainSubstring("--yes"))
			Expect(port(cli, "Intercom").PoEMode).To(Equal(api.PoEMode("auto")), "nothing changed")
		})

		It("power-cycles a port", func() {
			cycle := cli.run("ports", "cycle", coreSwitch, "Intercom", "--yes")
			Expect(cycle).To(succeed())
			Expect(cycle.stdout).To(ContainSubstring(`Power-cycled port 12 "Intercom" of Core Switch.`))

			By("leaving the port's mode as it was")
			Expect(port(cli, "Intercom").PoEMode).To(Equal(api.PoEMode("auto")))

			By("recording the action in the audit log")
			audit := cli.run("events", "get", "--audit", "--limit", "5")
			Expect(audit).To(succeed())
			Expect(audit.stdout).To(ContainSubstring("power-cycled port 12 of Core Switch"))
		})

		It("refuses PoE on a port that cannot supply it", func() {
			sfp := cli.run("ports", "poe", coreSwitch, "NAS", "off")

			Expect(sfp).To(exitWith(1))
			Expect(sfp.stderr).To(ContainSubstring("does not supply PoE"))
			Expect(sfp.stderr).To(ContainSubstring("1-24"))
		})

		It("rejects an unknown action", func() {
			bogus := cli.run("ports", "poe", coreSwitch, "16", "maybe")

			Expect(bogus).To(exitWith(1))
			Expect(bogus.stderr).To(ContainSubstring(`"maybe" is not a PoE action.`))
		})
	})

	Describe("disabling", func() {
		It("disables and enables a range of ports", func() {
			DeferCleanup(func() { cli.run("ports", "enable", coreSwitch, "14-16") })

			By("asking for confirmation when a port in the range has something connected")
			unconfirmed := cli.run("ports", "disable", coreSwitch, "12-14")
			Expect(unconfirmed).To(exitWith(1))
			Expect(unconfirmed.stderr).To(ContainSubstring("--yes"))
			Expect(port(cli, "12").Enabled).To(BeTrue(), "the port that powers the intercom stays on")
			Expect(port(cli, "14").Enabled).To(BeTrue())

			By("disabling a range of ports without link, which cuts nothing off and needs no confirmation")
			disable := cli.run("ports", "disable", coreSwitch, "14-16")
			Expect(disable).To(succeed())
			Expect(disable.stdout).To(ContainSubstring("Disabled ports 14-16 of Core Switch."))

			for _, number := range []string{"14", "15", "16"} {
				Expect(port(cli, number).Enabled).To(BeFalse(), "port %s", number)
			}

			By("enabling a list that mixes a number, a range and a name")
			enable := cli.run("ports", "enable", coreSwitch, "14,15-16")
			Expect(enable).To(succeed())

			for _, number := range []string{"14", "15", "16"} {
				Expect(port(cli, number).Enabled).To(BeTrue(), "port %s", number)
			}
		})

		It("refuses to disable the uplink of a device", func() {
			By("named directly")
			uplink := cli.run("ports", "disable", coreSwitch, "Uplink UDM", "--yes")
			Expect(uplink).To(exitWith(1))
			Expect(uplink.stderr).To(ContainSubstring("is the uplink"))
			Expect(uplink.stderr).To(ContainSubstring("--force"))

			By("hidden in a range, in which case nothing of the range is disabled")
			inRange := cli.run("ports", "disable", coreSwitch, "24-26", "--yes")
			Expect(inRange).To(exitWith(1))
			Expect(port(cli, "24").Enabled).To(BeTrue())
			Expect(port(cli, "25").Enabled).To(BeTrue())
			Expect(port(cli, "26").Enabled).To(BeTrue())

			By("through `ports set --disable`")
			viaSet := cli.run("ports", "set", coreSwitch, "25", "--disable", "--yes")
			Expect(viaSet).To(exitWith(1))
			Expect(port(cli, "25").Enabled).To(BeTrue())
		})

		It("refuses to give a port the name another port of the device has", func() {
			DeferCleanup(func() { cli.run("ports", "rename", coreSwitch, "14", "Port 14") })

			duplicate := cli.run("ports", "rename", coreSwitch, "14", "NAS")

			Expect(duplicate).To(exitWith(1))
			Expect(port(cli, "NAS").Idx).To(Equal(26))
		})
	})
})
