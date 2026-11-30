//go:build e2e

package e2e_test

import (
	"path/filepath"
	"strings"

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

	Describe("pinning the console's certificate", func() {
		BeforeEach(func() {
			login := cli.runWithInput(shared.apiKey+"\n", "login", "--local", "--address", shared.url,
				"--pin-certificate", "--api-key-stdin", "--name", contextName)

			Expect(login).To(succeed())
			Expect(login.stderr).To(ContainSubstring("SHA-256 fingerprint"), "the user can compare it with the console's")
			Expect(login.stdout).To(ContainSubstring(`The context "demo" is ready.`))
		})

		It("saves the certificate next to the configuration and trusts exactly that one", func() {
			pinned := filepath.Join(filepath.Dir(cli.configFile), "certs", contextName+".pem")

			Expect(pinned).To(BeARegularFile())
			Expect(readFile(pinned)).To(Equal(string(shared.certificatePEM)), "the pinned certificate is the one the console presents")

			config := readFile(cli.configFile)
			Expect(config).To(ContainSubstring("caFile: " + pinned))
			Expect(config).NotTo(ContainSubstring("insecureSkipTlsVerify"), "pinning is not skipping verification")
		})

		It("verifies every later connection without any TLS flag", func() {
			sites := cli.run("sites", "get")

			Expect(sites).To(succeed())
			Expect(sites.stdout).To(ContainSubstring(siteLake))
			Expect(sites.stderr).To(BeEmpty())
		})

		It("fails, with advice, once the console presents another certificate", func() {
			By("reaching the same controller through an address that presents a different certificate")
			replaced := otherCertificateProxy()
			writeFile(cli.configFile, strings.Replace(readFile(cli.configFile), "address: "+shared.url, "address: "+replaced, 1))

			sites := cli.run("sites", "get")

			Expect(sites).To(exitWith(1))
			Expect(sites.stdout).To(BeEmpty())
			Expect(sites.stderr).To(ContainSubstring("is not trusted"))
			Expect(sites.stderr).NotTo(ContainSubstring(shared.apiKey))
		})

		It("says that the pinned certificate changed, instead of suggesting to skip verification", func() {
			// A changed pin is the one case in which the usual advice
			// for an untrusted certificate is dangerous: the error says
			// that the certificate differs from the pinned one, warns
			// about interception, shows both fingerprints and names
			// `unifi login --local --pin-certificate` for pinning the
			// new one after comparing its fingerprint.
			replaced := otherCertificateProxy()
			writeFile(cli.configFile, strings.Replace(readFile(cli.configFile), "address: "+shared.url, "address: "+replaced, 1))

			sites := cli.run("sites", "get")

			Expect(sites).To(exitWith(1))
			Expect(sites.stderr).To(ContainSubstring("pinned"))
			Expect(sites.stderr).To(ContainSubstring("--pin-certificate"))
			Expect(sites.stderr).NotTo(ContainSubstring("insecureSkipTlsVerify: true"))
			Expect(sites.stderr).NotTo(ContainSubstring("--insecure-skip-tls-verify"))
			Expect(sites.stderr).To(ContainSubstring("intercepting"))
			Expect(sites.stderr).To(ContainSubstring("Pinned SHA-256 fingerprint"))
			Expect(sites.stderr).To(ContainSubstring("Presented SHA-256 fingerprint"))
		})
	})

	It("records the exemption when verification is skipped on purpose", func() {
		cli.login(contextName, shared.apiKey)

		Expect(readFile(cli.configFile)).To(ContainSubstring("insecureSkipTlsVerify: true"))

		describe := cli.run("ctx", "describe")
		Expect(describe).To(succeed())
		Expect(describe.stdout).To(ContainSubstring("not verified"))
	})
})
