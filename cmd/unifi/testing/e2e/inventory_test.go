//go:build e2e

package e2e_test

import (
	"encoding/json"
	"sort"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.yaml.in/yaml/v4"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// decodeJSON decodes a command's JSON output into target and fails the spec
// when the output is not what the API types describe.
func decodeJSON(outcome result, target any) {
	GinkgoHelper()

	Expect(outcome).To(succeed())
	Expect(outcome.stderr).To(BeEmpty(), "machine-readable output comes without diagnostics")

	decoder := json.NewDecoder(strings.NewReader(outcome.stdout))
	decoder.DisallowUnknownFields()
	Expect(decoder.Decode(target)).To(Succeed(), "standard output must decode into the API type:\n%s", outcome.stdout)
}

// column returns the first column of a table printed by a `get` command,
// without the header.
func column(table string) []string {
	names := []string{}

	for index, line := range strings.Split(strings.TrimRight(table, "\n"), "\n") {
		if index == 0 || strings.TrimSpace(line) == "" {
			continue
		}

		names = append(names, strings.TrimSpace(strings.SplitN(line, "  ", 2)[0]))
	}

	return names
}

var _ = Describe("Clients", func() {
	var cli *installation

	BeforeEach(func() {
		cli = signedIn()
	})

	It("lists the connected clients as a table", func() {
		clients := cli.run("clients", "get")

		Expect(clients).To(succeed())
		Expect(clients.stderr).To(BeEmpty())
		Expect(strings.Fields(strings.SplitN(clients.stdout, "\n", 2)[0])).To(
			Equal([]string{"NAME", "IP", "CONNECTION", "NETWORK", "UPLINK", "EXPERIENCE", "DOWN", "UP"}))
		Expect(clients.stdout).To(ContainSubstring("NAS"))
		Expect(clients.stdout).To(ContainSubstring("Galaxy S25"))
	})

	It("adds columns with --output wide", func() {
		wide := cli.run("clients", "get", "--output", "wide")

		Expect(wide).To(succeed())
		Expect(strings.SplitN(wide.stdout, "\n", 2)[0]).To(ContainSubstring("MAC"))
		Expect(strings.SplitN(wide.stdout, "\n", 2)[0]).To(ContainSubstring("VENDOR"))
	})

	It("narrows the list with the shortcut flags", func() {
		By("--wireless")
		var wireless []api.Client
		decodeJSON(cli.run("clients", "get", "--wireless", "-o", "json"), &wireless)
		Expect(wireless).NotTo(BeEmpty())

		for _, client := range wireless {
			Expect(client.Type).To(Equal(api.ClientType("WIRELESS")), client.Name)
		}

		By("--wired")
		var wired []api.Client
		decodeJSON(cli.run("clients", "get", "--wired", "-o", "json"), &wired)
		Expect(wired).NotTo(BeEmpty())

		for _, client := range wired {
			Expect(client.Type).To(Equal(api.ClientType("WIRED")), client.Name)
		}

		By("--network")
		var iot []api.Client
		decodeJSON(cli.run("clients", "get", "--network", "IoT", "-o", "json"), &iot)
		Expect(iot).NotTo(BeEmpty())

		for _, client := range iot {
			Expect(client.Network).To(Equal("IoT"), client.Name)
		}

		By("--guests")
		var guests []api.Client
		decodeJSON(cli.run("clients", "get", "--guests", "-o", "json"), &guests)
		Expect(guests).NotTo(BeEmpty())

		for _, client := range guests {
			Expect(client.Guest).To(BeTrue(), client.Name)
		}

		By("--limit")
		var limited []api.Client
		decodeJSON(cli.run("clients", "get", "--limit", "4", "-o", "json"), &limited)
		Expect(limited).To(HaveLen(4))
	})

	It("filters with expressions", func() {
		By("comparing a number")
		var weak []api.Client
		decodeJSON(cli.run("clients", "get", "--filter", `type == "WIRELESS" && signalDbm < 0 - 70`, "-o", "json"), &weak)
		Expect(weak).NotTo(BeEmpty())

		for _, client := range weak {
			Expect(client.SignalDBm).To(BeNumerically("<", -70), client.Name)
		}

		By("searching a text field")
		cameras := cli.run("clients", "get", "--filter", `name contains "camera"`)
		Expect(cameras).To(succeed())
		Expect(column(cameras.stdout)).To(ConsistOf("Camera Backyard", "Camera Driveway", "Camera Front Door", "Camera Garage"))

		By("saying so when nothing matches")
		none := cli.run("clients", "get", "--filter", `name == "Nobody"`)
		Expect(none).To(succeed())
		Expect(none.stdout).To(ContainSubstring("No clients match."))

		By("rejecting a field that does not exist, with the fields that do")
		unknown := cli.run("clients", "get", "--filter", `shape == "round"`)
		Expect(unknown).To(exitWith(1))
		Expect(unknown.stderr).To(ContainSubstring(`unknown field "shape"`))
		Expect(unknown.stderr).To(ContainSubstring("signalDbm"))
	})

	It("sorts", func() {
		By("by name, ascending by default")
		names := column(cli.run("clients", "get", "--sort", "name").stdout)
		Expect(names).NotTo(BeEmpty())
		Expect(sort.SliceIsSorted(names, func(left, right int) bool {
			return strings.ToLower(names[left]) < strings.ToLower(names[right])
		})).To(BeTrue(), "%v", names)

		By("reversed")
		reversed := column(cli.run("clients", "get", "--sort", "name", "--reverse").stdout)
		Expect(reversed[0]).To(Equal(names[len(names)-1]))
		Expect(reversed[len(reversed)-1]).To(Equal(names[0]))

		By("by usage, heaviest first")
		var heavy []api.Client
		decodeJSON(cli.run("clients", "get", "--sort", "usage", "--limit", "5", "-o", "json"), &heavy)
		Expect(heavy).To(HaveLen(5))

		for index := 1; index < len(heavy); index++ {
			Expect(heavy[index-1].TxBytes + heavy[index-1].RxBytes).To(
				BeNumerically(">=", heavy[index].TxBytes+heavy[index].RxBytes))
		}

		By("rejecting an unknown key with the valid ones")
		bogus := cli.run("clients", "get", "--sort", "shoe-size")
		Expect(bogus).To(exitWith(1))
		Expect(bogus.stderr).To(ContainSubstring("name, ip, network"))
	})

	It("describes one client, found by name, IP or MAC address", func() {
		byName := cli.run("clients", "describe", "NAS")
		Expect(byName).To(succeed())
		Expect(byName.stdout).To(ContainSubstring("Synology"))
		Expect(byName.stdout).To(ContainSubstring(coreSwitch))

		var nas api.Client
		decodeJSON(cli.run("clients", "describe", "NAS", "-o", "json"), &nas)
		Expect(nas.Name).To(Equal("NAS"))
		Expect(nas.MAC).NotTo(BeEmpty())

		By("finding the same client by IP address")
		var byIP api.Client
		decodeJSON(cli.run("clients", "describe", nas.IP, "-o", "json"), &byIP)
		Expect(byIP).To(Equal(nas))

		By("finding the same client by MAC address")
		var byMAC api.Client
		decodeJSON(cli.run("clients", "describe", nas.MAC, "-o", "json"), &byMAC)
		Expect(byMAC).To(Equal(nas))

		By("matching the name without regard to case")
		Expect(cli.run("clients", "describe", "nas")).To(succeed())
	})

	It("asks to be more specific when a name matches several clients", func() {
		ambiguous := cli.run("clients", "describe", "Camera")

		Expect(ambiguous).To(exitWith(1))
		Expect(ambiguous.stderr).To(ContainSubstring(`"Camera" matches 4 clients.`))
		Expect(ambiguous.stderr).To(ContainSubstring("Camera Driveway"))
	})

	It("round-trips through JSON and YAML into the API types", func() {
		var fromJSON []api.Client
		decodeJSON(cli.run("clients", "get", "-o", "json"), &fromJSON)
		Expect(len(fromJSON)).To(BeNumerically(">", 40))

		asYAML := cli.run("clients", "get", "-o", "yaml")
		Expect(asYAML).To(succeed())

		var fromYAML []api.Client
		Expect(yaml.Unmarshal([]byte(asYAML.stdout), &fromYAML)).To(Succeed())
		Expect(fromYAML).To(Equal(fromJSON), "both formats describe the same clients")

		By("printing one client as an object, not a list")
		var one api.Client
		decodeJSON(cli.run("clients", "get", "NAS", "-o", "json"), &one)
		Expect(one.Name).To(Equal("NAS"))
	})

	It("blocks and unblocks a client", func() {
		const client = "Kindle"

		DeferCleanup(func() { cli.run("clients", "unblock", client) })

		By("asking for confirmation when no terminal is attached")
		unconfirmed := cli.run("clients", "block", client)
		Expect(unconfirmed).To(exitWith(1))
		Expect(unconfirmed.stderr).To(ContainSubstring("--yes"))

		By("blocking with --yes")
		block := cli.run("clients", "block", client, "--yes")
		Expect(block).To(succeed())
		Expect(block.stdout).To(ContainSubstring("Blocked Kindle."))

		By("listing it among the blocked clients")
		Expect(column(cli.run("clients", "get", "--blocked").stdout)).To(ContainElement(client))

		var blocked api.Client
		decodeJSON(cli.run("clients", "describe", client, "-o", "json"), &blocked)
		Expect(blocked.Blocked).To(BeTrue())

		By("unblocking")
		unblock := cli.run("clients", "unblock", client)
		Expect(unblock).To(succeed())
		Expect(column(cli.run("clients", "get", "--blocked").stdout)).NotTo(ContainElement(client))
	})

	It("asks a client to reconnect", func() {
		reconnect := cli.run("clients", "reconnect", "Galaxy S25")

		Expect(reconnect).To(succeed())
		Expect(reconnect.stdout).To(ContainSubstring("Asked Galaxy S25 to reconnect."))
	})
})

var _ = Describe("Devices", func() {
	var cli *installation

	BeforeEach(func() {
		cli = signedIn()
	})

	It("lists gateways, switches and access points with their state", func() {
		devices := cli.run("devices", "get")

		Expect(devices).To(succeed())
		Expect(devices.stdout).To(MatchRegexp(`Dream Machine Pro Max\s+Gateway`))
		Expect(devices.stdout).To(MatchRegexp(`Core Switch\s+Switch`))
		Expect(devices.stdout).To(MatchRegexp(`AP Living Room\s+AP`))
		Expect(devices.stdout).To(MatchRegexp(`AP Garden\s+AP\s+.*Offline`))
		Expect(devices.stdout).To(MatchRegexp(`USW Flex Mini\s+Switch\s+.*Pending`))
	})

	It("narrows the list by type, state and firmware", func() {
		By("--type switch")
		var switches []api.Device
		decodeJSON(cli.run("devices", "get", "--type", "switch", "-o", "json"), &switches)
		Expect(switches).NotTo(BeEmpty())

		for _, device := range switches {
			Expect(device.Type).To(Equal(api.DeviceType("switch")), device.Name)
		}

		By("--offline")
		Expect(column2(cli.run("devices", "get", "--offline").stdout)).To(Equal([]string{"AP Garden"}))

		By("--pending")
		Expect(column2(cli.run("devices", "get", "--pending").stdout)).To(Equal([]string{"USW Flex Mini"}))

		By("--upgradable, with the version the update installs in wide output")
		upgradable := cli.run("devices", "get", "--upgradable", "-o", "wide")
		Expect(upgradable).To(succeed())
		Expect(column2(upgradable.stdout)).To(Equal([]string{"Office Switch"}))
		Expect(upgradable.stdout).To(ContainSubstring("2.1.8"))

		By("a filter expression")
		var busy []api.Device
		decodeJSON(cli.run("devices", "get", "--filter", "clients > 5", "-o", "json"), &busy)
		Expect(busy).NotTo(BeEmpty())

		for _, device := range busy {
			Expect(device.Clients).To(BeNumerically(">", 5), device.Name)
		}
	})

	It("sorts by load", func() {
		var byCPU []api.Device
		decodeJSON(cli.run("devices", "get", "--sort", "cpu", "--limit", "3", "-o", "json"), &byCPU)
		Expect(byCPU).To(HaveLen(3))
		Expect(byCPU[0].CPUPercent).To(BeNumerically(">=", byCPU[1].CPUPercent))
		Expect(byCPU[1].CPUPercent).To(BeNumerically(">=", byCPU[2].CPUPercent))
	})

	It("describes a switch with its faceplate and an access point with its radios", func() {
		core := cli.run("devices", "describe", coreSwitch)
		Expect(core).To(succeed())
		Expect(core.stdout).To(ContainSubstring("USW Pro Max 24 PoE"))
		Expect(core.stdout).To(ContainSubstring("Ports"))
		Expect(core.stdout).To(ContainSubstring("PoE"))

		accessPoint := cli.run("devices", "describe", "AP Living Room")
		Expect(accessPoint).To(succeed())
		Expect(accessPoint.stdout).To(ContainSubstring("Radios"))
		Expect(accessPoint.stdout).To(ContainSubstring("6 GHz"))
	})

	It("round-trips a device through JSON into the API type", func() {
		var core api.Device
		decodeJSON(cli.run("devices", "describe", coreSwitch, "-o", "json"), &core)

		Expect(core.Name).To(Equal(coreSwitch))
		Expect(core.MAC).NotTo(BeEmpty())
		Expect(core.Ports).To(HaveLen(26))
		Expect(core.Uplink).NotTo(BeNil())

		By("finding the same device by IP and MAC address")
		var byIP, byMAC api.Device
		decodeJSON(cli.run("devices", "describe", core.IP, "-o", "json"), &byIP)
		decodeJSON(cli.run("devices", "describe", core.MAC, "-o", "json"), &byMAC)
		Expect(byIP.ID).To(Equal(core.ID))
		Expect(byMAC.ID).To(Equal(core.ID))
	})

	It("restarts a device after confirmation", func() {
		By("refusing without confirmation")
		unconfirmed := cli.run("devices", "restart", "AP Office")
		Expect(unconfirmed).To(exitWith(1))
		Expect(unconfirmed.stderr).To(ContainSubstring("--yes"))

		By("restarting with --yes")
		restart := cli.run("devices", "restart", "AP Office", "--yes")
		Expect(restart).To(succeed())
		Expect(restart.stdout).To(ContainSubstring("Restarting AP Office."))
	})

	It("blinks a device's LED and stops it again", func() {
		DeferCleanup(func() { cli.run("devices", "locate", "Office Switch", "--off") })

		on := cli.run("devices", "locate", "Office Switch")
		Expect(on).To(succeed())
		Expect(on.stdout).To(ContainSubstring("is blinking"))

		off := cli.run("devices", "locate", "Office Switch", "--off")
		Expect(off).To(succeed())
		Expect(off.stdout).To(ContainSubstring("stopped blinking"))
	})

	It("says so, without failing, when a device is already up to date", func() {
		upgrade := cli.run("devices", "upgrade", "AP Office", "--yes")

		Expect(upgrade).To(succeed())
		Expect(upgrade.stdout).To(ContainSubstring("AP Office already runs its latest firmware"))
		Expect(upgrade.stdout).NotTo(ContainSubstring("✓"), "nothing was started")
		Expect(upgrade.stderr).To(BeEmpty())
	})
})

// column2 returns the device names of a table whose first column is the
// state mark.
func column2(table string) []string {
	names := []string{}

	for index, line := range strings.Split(strings.TrimRight(table, "\n"), "\n") {
		if index == 0 || len([]rune(line)) < 3 {
			continue
		}

		rest := strings.TrimSpace(string([]rune(line)[1:]))
		names = append(names, strings.TrimSpace(strings.SplitN(rest, "  ", 2)[0]))
	}

	return names
}
