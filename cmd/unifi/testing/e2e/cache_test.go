//go:build e2e

package e2e_test

import (
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("The on-disk cache", func() {
	var (
		cli     *installation
		counter *requestCounter
	)

	BeforeEach(func() {
		var address string

		address, counter = countingProxy()

		cli = newInstallation()

		signIn := cli.exec(invocation{
			args:  []string{"login", "--local", "--address", address, "--api-key-stdin", "--name", contextName},
			stdin: shared.apiKey + "\n",
		})
		Expect(signIn).To(succeed())

		counter.Reset()
	})

	It("tells where the cache lives", func() {
		paths := cli.run("config", "path")

		Expect(paths).To(succeed())
		Expect(paths.stdout).To(MatchRegexp(`Cache\s+` + filepath.Join(cli.home, "state", "unifi-cli", "cache")))
	})

	It("asks the controller for less on the second run of a list command", func() {
		first := cli.run("networks", "get")
		Expect(first).To(succeed())

		cold := counter.Count()
		Expect(cold).To(BeNumerically(">", 0))

		counter.Reset()

		second := cli.run("networks", "get")
		Expect(second).To(succeed())
		Expect(second.stdout).To(Equal(first.stdout), "the cache changes how the answer is obtained, not the answer")

		warm := counter.Count()
		Expect(warm).To(BeNumerically("<", cold), "cold: %v\nwarm: %v", cold, counter.Paths())
	})

	It("asks for everything again with --no-cache", func() {
		Expect(cli.run("networks", "get")).To(succeed())
		cold := counter.Count()

		counter.Reset()
		Expect(cli.run("networks", "get")).To(succeed())
		warm := counter.Count()

		counter.Reset()
		Expect(cli.run("networks", "get", "--no-cache")).To(succeed())
		uncached := counter.Count()

		Expect(warm).To(BeNumerically("<", cold))
		Expect(uncached).To(Equal(cold), "--no-cache behaves like the very first run: %v", counter.Paths())
	})

	It("shows a change made through the CLI right away, cache or not", func() {
		DeferCleanup(func() { cli.run("ports", "rename", coreSwitch, "16", "Port 16") })

		By("warming the cache with the port list")
		Expect(cli.run("ports", "get", coreSwitch)).To(succeed())

		By("renaming a port")
		Expect(cli.run("ports", "rename", coreSwitch, "16", "Cached Name")).To(succeed())

		By("listing the ports again")
		after := cli.run("ports", "get", coreSwitch)
		Expect(after).To(succeed())
		Expect(after.stdout).To(ContainSubstring("Cached Name"), "a write must not leave a stale list behind")
	})

	It("completes names from a warm cache without asking the controller at all", func() {
		By("completing once, which fills the cache")
		cold := candidates(cli, "networks", "describe", "")
		Expect(cold).To(ContainElements("IoT", "Trusted"))
		Expect(counter.Count()).To(BeNumerically(">", 0))

		counter.Reset()

		By("completing again")
		warm := candidates(cli, "networks", "describe", "")
		Expect(warm).To(Equal(cold))
		Expect(counter.Paths()).To(BeEmpty(), "pressing tab twice must not cost a round trip")
	})
})
