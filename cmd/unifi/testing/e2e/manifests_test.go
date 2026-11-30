//go:build e2e

package e2e_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	// exitChanges is what `unifi diff` exits with when the site differs.
	exitChanges = 2

	manifestAPIVersion = "network.unifi.specht-labs.de/v1alpha1"
)

// networkManifest returns the manifest of a small network.
func networkManifest(name string, vlan string) string {
	return "apiVersion: " + manifestAPIVersion + "\n" +
		"kind: Network\n" +
		"metadata:\n" +
		"  name: " + name + "\n" +
		"spec:\n" +
		"  enabled: true\n" +
		"  management: GATEWAY\n" +
		"  vlanId: " + vlan + "\n" +
		"  ipv4Configuration:\n" +
		"    hostIpAddress: 192.168." + vlan + ".1\n" +
		"    prefixLength: 24\n"
}

var _ = Describe("Configuration as code", func() {
	var cli *installation

	BeforeEach(func() {
		cli = signedIn()
	})

	Describe("a site kept in a directory", Ordered, func() {
		const extra = "E2E Prune"

		var (
			ordered   *installation
			directory string
			iotFile   string
			extraFile string
		)

		BeforeAll(func() {
			ordered = signedIn()
			directory = filepath.Join(ordered.home, "site")
			iotFile = filepath.Join(directory, "default", "networks", "iot.yaml")
			extraFile = filepath.Join(directory, "default", "networks", "e2e-prune.yaml")

			ordered.run("networks", "delete", extra, "--yes")
			DeferCleanup(func() {
				ordered.run("networks", "set", "IoT", "--vlan", "20")
				ordered.run("networks", "delete", extra, "--yes")
			})
		})

		It("exports one file per object", func() {
			export := ordered.run("export", "networks", "port-profiles", "--dir", directory)

			Expect(export).To(succeed())
			Expect(export.stdout).To(BeEmpty(), "standard output is for manifests only")
			Expect(export.stderr).To(ContainSubstring("Exported 11 objects into 11 files"))
			Expect(iotFile).To(BeARegularFile())
			Expect(filepath.Join(directory, "default", "port-profiles", "trunk.yaml")).To(BeARegularFile())

			By("writing files only their owner can read")
			info, statErr := os.Stat(iotFile)
			Expect(statErr).NotTo(HaveOccurred())
			Expect(info.Mode().Perm()).To(Equal(os.FileMode(0o600)))

			By("leaving out the controller's object IDs")
			Expect(readFile(iotFile)).To(ContainSubstring("name: IoT"))
			Expect(readFile(iotFile)).NotTo(MatchRegexp(`(?m)^  id:`))
		})

		It("finds the fresh export in sync with the site", func() {
			diff := ordered.run("diff", "-f", directory, "--recursive")

			Expect(diff).To(succeed())
			Expect(diff.stdout).To(ContainSubstring("No differences: 11 objects in sync."))

			By("asking for --recursive when the directory only has subdirectories")
			flat := ordered.run("diff", "-f", directory)
			Expect(flat).To(exitWith(1))
			Expect(flat.stderr).To(ContainSubstring("--recursive"))
		})

		It("reports an edited file as drift, with exit code 2", func() {
			edited := strings.Replace(readFile(iotFile), "vlanId: 20", "vlanId: 21", 1)
			Expect(edited).NotTo(Equal(readFile(iotFile)), "the export must hold the VLAN of the IoT network")
			writeFile(iotFile, edited)

			diff := ordered.run("diff", "-f", directory, "-R")

			Expect(diff).To(exitWith(exitChanges))
			Expect(diff.stdout).To(ContainSubstring(`update  Network "IoT"`))
			Expect(diff.stdout).To(ContainSubstring("vlanId: 20 → 21"))
			Expect(diff.stdout).To(ContainSubstring("1 to update"))

			By("changing nothing")
			Expect(object(ordered, "networks", "get", "IoT").Spec).To(HaveKeyWithValue("vlanId", BeEquivalentTo(20)))
		})

		It("previews the change with --dry-run", func() {
			preview := ordered.run("apply", "-f", directory, "-R", "--dry-run")

			Expect(preview).To(succeed())
			Expect(preview.stdout).To(ContainSubstring("vlanId: 20 → 21"))
			Expect(preview.stdout).To(ContainSubstring("Dry run: nothing was changed."))
			Expect(object(ordered, "networks", "get", "IoT").Spec).To(HaveKeyWithValue("vlanId", BeEquivalentTo(20)))
		})

		It("applies the change", func() {
			apply := ordered.run("apply", "-f", directory, "-R")

			Expect(apply).To(succeed())
			Expect(apply.stdout).To(ContainSubstring(`updated  Network "IoT"`))
			Expect(apply.stdout).To(ContainSubstring("1 updated"))
			Expect(object(ordered, "networks", "get", "IoT").Spec).To(HaveKeyWithValue("vlanId", BeEquivalentTo(21)))

			By("finding the site in sync afterwards")
			Expect(ordered.run("diff", "-f", directory, "-R")).To(succeed())

			By("changing nothing when applied again")
			again := ordered.run("apply", "-f", directory, "-R")
			Expect(again).To(succeed())
			Expect(again.stdout).To(ContainSubstring("Nothing to change"))
		})

		It("creates an object from a new file", func() {
			writeFile(extraFile, networkManifest(extra, "251"))

			diff := ordered.run("diff", "-f", directory, "-R")
			Expect(diff).To(exitWith(exitChanges))
			Expect(diff.stdout).To(ContainSubstring(`create  Network "E2E Prune"`))

			apply := ordered.run("apply", "-f", directory, "-R")
			Expect(apply).To(succeed())
			Expect(apply.stdout).To(ContainSubstring(`created  Network "E2E Prune"`))
			Expect(ordered.run("networks", "get", extra)).To(succeed())
		})

		It("leaves an object alone whose file is removed, unless told to prune", func() {
			Expect(os.Remove(extraFile)).To(Succeed())

			By("ignoring the missing file without --prune")
			Expect(ordered.run("diff", "-f", directory, "-R")).To(succeed())

			By("showing the deletion with --prune")
			diff := ordered.run("diff", "-f", directory, "-R", "--prune")
			Expect(diff).To(exitWith(exitChanges))
			Expect(diff.stdout).To(ContainSubstring(`delete  Network "E2E Prune"`))
			Expect(diff.stdout).To(ContainSubstring("1 to delete"))

			By("refusing to delete without confirmation")
			unconfirmed := ordered.run("apply", "-f", directory, "-R", "--prune")
			Expect(unconfirmed).To(exitWith(1))
			Expect(unconfirmed.stderr).To(ContainSubstring("--yes"))
			Expect(ordered.run("networks", "get", extra)).To(succeed())
		})

		It("prunes with --yes and is idempotent afterwards", func() {
			prune := ordered.run("apply", "-f", directory, "-R", "--prune", "--yes")

			Expect(prune).To(succeed())
			Expect(prune.stdout).To(ContainSubstring(`deleted  Network "E2E Prune"`))
			Expect(ordered.run("networks", "get", extra)).To(exitWith(1))

			again := ordered.run("apply", "-f", directory, "-R", "--prune", "--yes")
			Expect(again).To(succeed())
			Expect(again.stdout).To(ContainSubstring("Nothing to change"))
			Expect(ordered.run("diff", "-f", directory, "-R", "--prune")).To(succeed())
		})
	})

	It("applies its own export through a pipe without changing anything", func() {
		export := cli.run("export")
		Expect(export).To(succeed())
		Expect(export.stdout).To(HavePrefix("# unifi-cli export\n"))
		Expect(export.stderr).To(BeEmpty())

		By("diffing the export")
		diff := cli.runWithInput(export.stdout, "diff", "-f", "-")
		Expect(diff).To(succeed())
		Expect(diff.stdout).To(ContainSubstring("No differences"))

		By("applying the export")
		apply := cli.runWithInput(export.stdout, "apply", "-f", "-")
		Expect(apply).To(succeed())
		Expect(apply.stdout).To(ContainSubstring("Nothing to change"))

		By("exporting the same manifests again")
		second := cli.run("export")
		Expect(stripComments(second.stdout)).To(Equal(stripComments(export.stdout)), "an export is stable")
	})

	It("exports to a file and as JSON", func() {
		file := filepath.Join(cli.home, "site.yaml")

		toFile := cli.run("export", "networks", "--file", file)
		Expect(toFile).To(succeed())
		Expect(toFile.stderr).To(ContainSubstring("Exported 6 objects"))
		Expect(readFile(file)).To(ContainSubstring("kind: Network"))
		Expect(cli.run("diff", "-f", file)).To(succeed())

		By("printing a JSON array with --output json")
		asJSON := cli.run("export", "networks", "-o", "json")
		Expect(asJSON).To(succeed())
		Expect(strings.TrimSpace(asJSON.stdout)).To(HavePrefix("["))
		Expect(cli.runWithInput(asJSON.stdout, "diff", "-f", "-")).To(succeed())
	})

	It("refuses, before changing anything, to carry one site's object references to another site", func() {
		export := cli.run("export", "networks")
		Expect(export).To(succeed())

		diff := cli.runWithInput(export.stdout, "diff", "-f", "-", "--site", siteLake)

		Expect(diff).To(exitWith(1))
		Expect(diff.stderr).To(ContainSubstring("zoneId"))
		Expect(diff.stderr).To(ContainSubstring(`site "Lake House" does not have`))

		By("refusing the apply as well, before it changes anything")
		lakeBefore := cli.run("networks", "get", "--site", siteLake)

		apply := cli.runWithInput(export.stdout, "apply", "-f", "-", "--site", siteLake)
		Expect(apply).To(exitWith(1))
		Expect(apply.stderr).To(ContainSubstring("zoneId"))
		Expect(apply.stdout).NotTo(ContainSubstring("✓"))
		Expect(cli.run("networks", "get", "--site", siteLake).stdout).To(Equal(lakeBefore.stdout))

		By("applying a manifest without references to the other site instead")
		DeferCleanup(func() { cli.run("networks", "delete", "E2E Portable", "--yes", "--site", siteLake) })

		portable := networkManifest("E2E Portable", "249")
		preview := cli.runWithInput(portable, "diff", "-f", "-", "--site", siteLake)
		Expect(preview).To(exitWith(exitChanges))
		Expect(preview.stdout).To(ContainSubstring("Site Lake House"))

		Expect(cli.runWithInput(portable, "apply", "-f", "-", "--site", siteLake)).To(succeed())
		Expect(cli.run("networks", "get", "E2E Portable", "--site", siteLake)).To(succeed())
		Expect(cli.run("networks", "get", "E2E Portable")).To(exitWith(1), "the default site is untouched")
	})

	It("gives objects that share a name files of their own in an exported directory", func() {
		directory := filepath.Join(cli.home, "dns")

		export := cli.run("export", "dns", "--dir", directory)
		Expect(export).To(succeed())

		By("writing both records of nas.home.arpa")
		Expect(filepath.Join(directory, "default", "dns", "nas-home-arpa.yaml")).To(BeARegularFile())
		Expect(filepath.Join(directory, "default", "dns", "nas-home-arpa-2.yaml")).To(BeARegularFile())

		first := readFile(filepath.Join(directory, "default", "dns", "nas-home-arpa.yaml"))
		second := readFile(filepath.Join(directory, "default", "dns", "nas-home-arpa-2.yaml"))
		Expect(first).NotTo(Equal(second))
		Expect(first + second).To(ContainSubstring("A_RECORD"))
		Expect(first + second).To(ContainSubstring("AAAA_RECORD"))

		By("writing as many files as it reports objects")
		entries, readErr := os.ReadDir(filepath.Join(directory, "default", "dns"))
		Expect(readErr).NotTo(HaveOccurred())
		Expect(export.stderr).To(ContainSubstring(fmt.Sprintf("Exported %d objects into %d files", len(entries), len(entries))))

		By("telling the two apart again when the directory is compared with the site")
		Expect(cli.run("diff", "-f", directory, "--recursive")).To(succeed())

		By("naming the same files on a second export, so that the directory diffs cleanly")
		Expect(cli.run("export", "dns", "--dir", directory)).To(succeed())
		Expect(readFile(filepath.Join(directory, "default", "dns", "nas-home-arpa.yaml"))).To(Equal(first))
		Expect(readFile(filepath.Join(directory, "default", "dns", "nas-home-arpa-2.yaml"))).To(Equal(second))
	})

	It("rejects a manifest that names its kind the way the commands do", func() {
		plural := strings.Replace(networkManifest("E2E Plural", "248"), "kind: Network", "kind: networks", 1)

		apply := cli.runWithInput(plural, "apply", "-f", "-")

		Expect(apply).To(exitWith(1))
		Expect(apply.stderr).To(ContainSubstring("kind: Network"), "the error names the spelling that works")
		Expect(cli.run("networks", "get", "E2E Plural")).To(exitWith(1))
	})

	It("explains manifests it cannot use", func() {
		By("broken YAML")
		broken := cli.runWithInput("kind: Network\nmetadata:\n  name: [not, a, name\n", "apply", "-f", "-")
		Expect(broken).To(exitWith(1))
		Expect(broken.stderr).To(ContainSubstring("not valid YAML"))

		By("an unknown kind, with the kinds that exist")
		unknown := cli.runWithInput("apiVersion: "+manifestAPIVersion+"\nkind: Toaster\nmetadata:\n  name: Breakfast\nspec: {}\n", "apply", "-f", "-")
		Expect(unknown).To(exitWith(1))
		Expect(unknown.stderr).To(ContainSubstring(`unknown kind "Toaster"`))
		Expect(unknown.stderr).To(ContainSubstring("WifiBroadcast"))

		By("a missing name")
		nameless := cli.runWithInput("apiVersion: "+manifestAPIVersion+"\nkind: Network\nspec:\n  vlanId: 50\n", "apply", "-f", "-")
		Expect(nameless).To(exitWith(1))
		Expect(nameless.stderr).To(ContainSubstring("metadata.name"))

		By("a site the controller does not have")
		elsewhere := cli.runWithInput(strings.Replace(networkManifest("E2E Mars", "252"), "  name: E2E Mars\n", "  name: E2E Mars\n  site: Mars Base\n", 1), "diff", "-f", "-")
		Expect(elsewhere).To(exitWith(1))
		Expect(elsewhere.stderr).To(ContainSubstring("Mars Base"))
		Expect(elsewhere.stderr).To(ContainSubstring("Default, Lake House"))

		By("a file that does not exist")
		missing := cli.run("apply", "-f", filepath.Join(cli.home, "missing.yaml"))
		Expect(missing).To(exitWith(1))
		Expect(missing.stderr).To(ContainSubstring("cannot be read"))

		By("no file at all")
		none := cli.run("apply")
		Expect(none).To(exitWith(1))
		Expect(none.stderr).To(ContainSubstring("-f"))

		By("creating nothing along the way")
		Expect(cli.run("networks", "get", "E2E Mars")).To(exitWith(1))
	})

	It("lists the kinds it can manage", func() {
		resources := cli.run("resources", "get")

		Expect(resources).To(succeed())
		Expect(resources.stdout).To(MatchRegexp(`unifi networks\s+Network\s+networks\s+official`))
		Expect(resources.stdout).To(MatchRegexp(`unifi settings\s+Setting\s+settings\s+internal`))
	})

	It("rejects a manifest whose field has the wrong type", func() {
		DeferCleanup(func() { cli.run("networks", "delete", "E2E Typo", "--yes") })

		typo := strings.Replace(networkManifest("E2E Typo", "253"), "vlanId: 253", "vlanId: seventy", 1)

		Expect(cli.runWithInput(typo, "apply", "-f", "-")).To(exitWith(1))
	})
})

// stripComments removes the comment header of an export, which carries the
// time of the export.
func stripComments(export string) string {
	kept := []string{}

	for line := range strings.SplitSeq(export, "\n") {
		if !strings.HasPrefix(line, "#") {
			kept = append(kept, line)
		}
	}

	return strings.Join(kept, "\n")
}
