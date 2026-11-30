//go:build e2e

package e2e_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Contexts and sites", func() {
	var cli *installation

	BeforeEach(func() {
		cli = signedIn()
	})

	Describe("choosing the site", func() {
		It("acts on the context's default site", func() {
			devices := cli.run("devices", "get")

			Expect(devices).To(succeed())
			Expect(devices.stdout).To(ContainSubstring(coreSwitch))
			Expect(devices.stdout).NotTo(ContainSubstring("Lake House Switch"))
		})

		It("acts on another site for one command with --site", func() {
			By("naming the site by its name")
			devices := cli.run("devices", "get", "--site", siteLake)
			Expect(devices).To(succeed())
			Expect(devices.stdout).To(ContainSubstring("Lake House Switch"))
			Expect(devices.stdout).NotTo(ContainSubstring(coreSwitch))

			By("naming the site by its internal reference")
			byReference := cli.run("devices", "get", "-s", "lakehouse")
			Expect(byReference).To(succeed())
			Expect(byReference.stdout).To(Equal(devices.stdout))

			By("leaving the default untouched")
			Expect(cli.run("devices", "get").stdout).To(ContainSubstring(coreSwitch))
		})

		It("rejects a site the controller does not have and lists the ones it has", func() {
			devices := cli.run("devices", "get", "--site", "Mars Base")

			Expect(devices).To(exitWith(1))
			Expect(devices.stderr).To(ContainSubstring(`The site "Mars Base" does not exist`))
			Expect(devices.stderr).To(ContainSubstring("Default, Lake House"))
		})

		It("lists the sites and marks the default", func() {
			sites := cli.run("sites", "get")

			Expect(sites).To(succeed())
			Expect(sites.stdout).To(MatchRegexp(`→\s+Default\s+default`))
			Expect(sites.stdout).To(MatchRegexp(`\n\s+Lake House\s+lakehouse`))
		})

		It("changes the default site with `sites use`", func() {
			use := cli.run("sites", "use", siteLake)
			Expect(use).To(succeed())
			Expect(use.stdout).To(ContainSubstring(`now uses the site "Lake House"`))

			By("marking the new default")
			Expect(cli.run("sites", "get").stdout).To(MatchRegexp(`→\s+Lake House`))

			By("acting on it from now on")
			Expect(cli.run("devices", "get").stdout).To(ContainSubstring("Lake House Switch"))

			By("persisting it in the configuration")
			Expect(readFile(cli.configFile)).To(ContainSubstring("site: Lake House"))
		})

		It("changes the default site with `ctx set --site`, checked against the controller", func() {
			By("refusing a site that does not exist")
			bogus := cli.run("ctx", "set", "--site", "Mars Base")
			Expect(bogus).To(exitWith(1))
			Expect(readFile(cli.configFile)).To(ContainSubstring("site: Default"))

			By("storing the name the controller reports for a reference")
			Expect(cli.run("ctx", "set", "--site", "lakehouse")).To(succeed())
			Expect(readFile(cli.configFile)).To(ContainSubstring("site: Lake House"))
		})
	})

	Describe("several contexts", func() {
		BeforeEach(func() {
			By("signing in a second time for the lake house, without switching")
			cli.login("lake", shared.apiKey, "--site", siteLake, "--no-switch")
		})

		It("keeps the current context when asked to", func() {
			contexts := cli.run("ctx", "get")

			Expect(contexts).To(succeed())
			Expect(contexts.stdout).To(MatchRegexp(`→\s+demo\s`))
			Expect(contexts.stdout).To(MatchRegexp(`\n\s+lake\s+lake\s+local\s+lake\s+Lake House`))
		})

		It("switches with `ctx use`", func() {
			use := cli.run("ctx", "use", "lake")
			Expect(use).To(succeed())
			Expect(use.stdout).To(ContainSubstring(`Switched to the context "lake"`))

			Expect(cli.run("ctx", "current").stdout).To(Equal("lake\n"))
			Expect(cli.run("devices", "get").stdout).To(ContainSubstring("Lake House Switch"))
		})

		It("overrides the current context for one command with --context", func() {
			lake := cli.run("devices", "get", "--context", "lake")
			Expect(lake).To(succeed())
			Expect(lake.stdout).To(ContainSubstring("Lake House Switch"))

			By("combining --context with --site")
			home := cli.run("devices", "get", "--context", "lake", "--site", siteDefault)
			Expect(home).To(succeed())
			Expect(home.stdout).To(ContainSubstring(coreSwitch))

			By("leaving the current context alone")
			Expect(cli.run("ctx", "current").stdout).To(Equal("demo\n"))
		})

		It("rejects an unknown context and lists the known ones", func() {
			devices := cli.run("devices", "get", "--context", "nowhere")

			Expect(devices).To(exitWith(1))
			Expect(devices.stderr).To(ContainSubstring(`Context "nowhere" does not exist.`))
			Expect(devices.stderr).To(ContainSubstring("demo, lake"))
		})

		It("renames and deletes contexts", func() {
			By("renaming the current context, which stays current")
			Expect(cli.run("ctx", "rename", "demo", "home")).To(succeed())
			Expect(cli.run("ctx", "current").stdout).To(Equal("home\n"))

			By("refusing a name that is taken")
			taken := cli.run("ctx", "rename", "home", "lake")
			Expect(taken).To(exitWith(1))
			Expect(taken.stderr).To(ContainSubstring("already exists"))

			By("asking for confirmation before deleting")
			unconfirmed := cli.run("ctx", "delete", "lake")
			Expect(unconfirmed).To(exitWith(1))
			Expect(unconfirmed.stderr).To(ContainSubstring("--yes"))

			By("deleting with --yes, and the stored key with it")
			Expect(cli.run("ctx", "delete", "lake", "--yes")).To(succeed())
			Expect(cli.run("ctx", "get").stdout).NotTo(ContainSubstring("lake"))
			Expect(readFile(cli.credentialsFile)).NotTo(ContainSubstring("lake:"))
		})

		It("shows the context in the shell prompt segment", func() {
			By("printing the current context")
			Expect(cli.run("prompt").stdout).To(Equal("demo\n"))

			By("following a switch")
			Expect(cli.run("ctx", "use", "lake")).To(succeed())
			Expect(cli.run("prompt").stdout).To(Equal("lake\n"))

			By("filling a custom format")
			formatted := cli.run("prompt", "--format", "{context} · {site} @ {controller}")
			Expect(formatted.stdout).To(Equal("lake · Lake House @ lake\n"))

			By("following --context without changing anything")
			Expect(cli.run("prompt", "show", "--context", "demo").stdout).To(Equal("demo\n"))

			By("using the configured format")
			Expect(cli.run("config", "set", "prompt.format", "[{site}]")).To(succeed())
			Expect(cli.run("prompt").stdout).To(Equal("[Lake House]\n"))

			By("answering the `when` condition of a prompt")
			Expect(cli.run("prompt", "--check")).To(succeed())
		})
	})
})
