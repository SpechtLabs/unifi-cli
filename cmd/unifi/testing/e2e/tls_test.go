//go:build e2e

package e2e_test

import (
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("TLS verification", func() {
	var cli *installation

	BeforeEach(func() {
		cli = newInstallation()
	})

	It("refuses the console's self-signed certificate by default and says what to do", func() {
		login := cli.run("login", "--local", "--address", shared.url, "--api-key", shared.apiKey, "--name", contextName)

		Expect(login).To(exitWith(1))
		Expect(login.stderr).To(ContainSubstring("not trusted"))
		Expect(login.stderr).To(ContainSubstring("self-signed certificate"))
		Expect(login.stderr).To(ContainSubstring("--insecure-skip-"))
		Expect(login.stderr).To(ContainSubstring("--ca-file"))
		Expect(cli.configFile).NotTo(BeAnExistingFile(), "a failed sign-in creates no context")
	})

	It("trusts the console when given its certificate with --ca-file", func() {
		By("exporting the certificate the console presents")
		caFile := filepath.Join(cli.home, "console.pem")
		writeFile(caFile, string(shared.certificatePEM))

		By("signing in with verification on")
		login := cli.run("login", "--local", "--address", shared.url, "--ca-file", caFile,
			"--api-key", shared.apiKey, "--name", contextName)
		Expect(login).To(succeed())

		By("recording the certificate, not an exemption, in the configuration")
		config := readFile(cli.configFile)
		Expect(config).To(ContainSubstring("caFile: " + caFile))
		Expect(config).NotTo(ContainSubstring("insecureSkipTlsVerify"))

		By("verifying every later connection against it")
		Expect(cli.run("sites", "get")).To(succeed())

		describe := cli.run("ctx", "describe")
		Expect(describe).To(succeed())
		Expect(describe.stdout).To(ContainSubstring(caFile))
	})

	It("rejects a certificate file that does not match the console", func() {
		caFile := filepath.Join(cli.home, "bogus.pem")
		writeFile(caFile, "not a certificate\n")

		login := cli.run("login", "--local", "--address", shared.url, "--ca-file", caFile,
			"--api-key", shared.apiKey, "--name", contextName)

		Expect(login).To(exitWith(1))
		Expect(login.stderr).To(ContainSubstring(caFile))
	})

	It("records the exemption when verification is skipped on purpose", func() {
		cli.login(contextName, shared.apiKey)

		Expect(readFile(cli.configFile)).To(ContainSubstring("insecureSkipTlsVerify: true"))

		describe := cli.run("ctx", "describe")
		Expect(describe).To(succeed())
		Expect(describe.stdout).To(ContainSubstring("not verified"))
	})
})
