//go:build e2e

package e2e_test

import (
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	// The demo console and UI account of the mock cloud.
	consoleID       = "demo-console-home"
	consoleName     = "Dream Machine Pro Max"
	ssoUsername     = "demo@example.com"
	ssoPassword     = "demo-password"
	ssoOneTimeCode  = "123456"
	ssoSessionToken = "demo-session"
)

var _ = Describe("Cloud accounts", func() {
	var cli *installation

	BeforeEach(func() {
		cli = newInstallation()
	})

	Context("signed in with a Site Manager API key", func() {
		BeforeEach(func() {
			login := cli.runWithInput(shared.apiKey+"\n", "login", "--cloud-address", shared.cloudURL,
				"--insecure-skip-tls-verify", "--api-key-stdin", "--console", consoleID, "--name", "cloud")
			Expect(login).To(succeed())
			Expect(login.stdout).To(ContainSubstring(consoleName))
		})

		It("creates a cloud context for the chosen console", func() {
			contexts := cli.run("ctx", "get")
			Expect(contexts).To(succeed())
			Expect(contexts.stdout).To(MatchRegexp(`→\s+cloud\s+cloud\s+cloud\s+cloud\s+Default`))

			config := readFile(cli.configFile)
			Expect(config).To(ContainSubstring("consoleId: " + consoleID))
			Expect(config).NotTo(ContainSubstring(shared.apiKey))
		})

		It("lists the consoles of the account and marks the one in use", func() {
			consoles := cli.run("consoles", "get")

			Expect(consoles).To(succeed())
			Expect(consoles.stdout).To(MatchRegexp(`→\s+Dream Machine Pro Max`))
			Expect(consoles.stdout).To(ContainSubstring("Lake House Gateway"))

			By("describing one console by name")
			describe := cli.run("consoles", "describe", consoleName)
			Expect(describe).To(succeed())
			Expect(describe.stdout).To(ContainSubstring(consoleID))
		})

		It("reaches the Network application through the cloud connector", func() {
			By("reading")
			devices := cli.run("devices", "get")
			Expect(devices).To(succeed())
			Expect(devices.stdout).To(ContainSubstring(coreSwitch))

			sites := cli.run("sites", "get")
			Expect(sites).To(succeed())
			Expect(sites.stdout).To(ContainSubstring(siteLake))

			By("writing, and seeing the change through the same path")
			DeferCleanup(func() { cli.run("ports", "rename", coreSwitch, "14", "Port 14") })

			Expect(cli.run("ports", "rename", coreSwitch, "14", "Via Cloud")).To(succeed())

			port := cli.run("ports", "get", coreSwitch, "Via Cloud")
			Expect(port).To(succeed())
			Expect(port.stdout).To(ContainSubstring("port 14 of Core Switch"))
		})

		It("draws the ISP widget from Site Manager metrics", func() {
			dashboard := cli.runWithEnv(map[string]string{"COLUMNS": "100"}, "dashboard", "--once", "--widget", "isp")

			Expect(dashboard).To(succeed())
			Expect(dashboard.stdout).To(ContainSubstring("Site Manager"))
		})
	})

	Context("verifying the cloud address's certificate", func() {
		It("refuses a self-signed certificate by default", func() {
			login := cli.run("login", "--cloud-address", shared.cloudURL, "--api-key", shared.apiKey,
				"--console", consoleID, "--name", "cloud")

			Expect(login).To(exitWith(1))
			Expect(login.stderr).To(ContainSubstring("certificate"))
			Expect(cli.configFile).NotTo(BeAnExistingFile())
		})

		It("trusts the certificate given with --ca-file and keeps verifying against it", func() {
			caFile := filepath.Join(cli.home, "cloud.pem")
			writeFile(caFile, string(shared.certificatePEM))

			login := cli.run("login", "--cloud-address", shared.cloudURL, "--ca-file", caFile,
				"--api-key", shared.apiKey, "--console", consoleID, "--name", "cloud")
			Expect(login).To(succeed())

			config := readFile(cli.configFile)
			Expect(config).To(ContainSubstring("caFile: " + caFile))
			Expect(config).NotTo(ContainSubstring("insecureSkipTlsVerify"))

			Expect(cli.run("consoles", "get")).To(succeed())
			Expect(cli.run("devices", "get").stdout).To(ContainSubstring(coreSwitch))
		})
	})

	It("tells a local account that it has no consoles", func() {
		cli.login(contextName, shared.apiKey)

		consoles := cli.run("consoles", "get")

		Expect(consoles).To(exitWith(1))
		Expect(consoles.stderr).To(ContainSubstring("local account"))
		Expect(consoles.stderr).To(ContainSubstring("unifi login"))
	})

	It("rejects a console the account does not have", func() {
		login := cli.run("login", "--cloud-address", shared.cloudURL, "--insecure-skip-tls-verify",
			"--api-key", shared.apiKey, "--console", "Basement Rack", "--name", "cloud")

		Expect(login).To(exitWith(1))
		Expect(login.stderr).To(ContainSubstring("Basement Rack"))
		Expect(login.stderr).To(ContainSubstring(consoleName), "the error lists the consoles that exist")
	})

	Context("signed in with the experimental e-mail and password flow", func() {
		var (
			account *uiAccount
			before  []accountKey
		)

		BeforeEach(func() {
			// Every sign-in creates an API key on the account. The specs
			// delete what they created, so the account never fills up.
			account = signInToUIAccount()
			before = account.keys()
			DeferCleanup(func() { account.deleteKeysExcept(before) })
		})

		ssoLogin := func(name string, extra ...string) result {
			GinkgoHelper()

			args := append([]string{
				"login", "--sso", "--cloud-address", shared.cloudURL, "--insecure-skip-tls-verify",
				"--username", ssoUsername, "--password-stdin", "--one-time-code", ssoOneTimeCode,
				"--console", consoleID, "--name", name,
			}, extra...)

			return cli.runWithInput(ssoPassword+"\n", args...)
		}

		It("numbers a second key of the same name and replaces it with --replace-key", func() {
			By("starting from an account without keys of this tool")
			account.deleteKeysExcept(nil)
			before = nil

			By("signing in for the first time, which creates a key named after this machine")
			Expect(ssoLogin("first")).To(succeed())

			afterFirst := account.keys()
			Expect(afterFirst).To(HaveLen(1))

			created := afterFirst[0]
			Expect(created.Name).To(HavePrefix("unifi-cli"))

			By("signing in again, which keeps the key and numbers the new one")
			Expect(ssoLogin("second")).To(succeed())

			afterSecond := account.keys()
			Expect(afterSecond).To(HaveLen(len(before) + 2))
			Expect(keyNames(afterSecond)).To(ContainElement(created.Name))
			Expect(keyNames(afterSecond)).To(ContainElement(HavePrefix(created.Name+" ")), "the second key carries a number")

			By("signing in with --replace-key, which deletes the key of that name and creates it anew")
			Expect(ssoLogin("third", "--replace-key")).To(succeed())

			afterThird := account.keys()
			Expect(afterThird).To(HaveLen(len(before)+2), "replacing does not add a key")

			replaced := []accountKey{}

			for _, key := range afterThird {
				if key.Name == created.Name {
					replaced = append(replaced, key)
				}
			}

			Expect(replaced).To(HaveLen(1), "exactly one key carries the name")
			Expect(replaced[0].ID).NotTo(Equal(created.ID), "it is a new key, not the old one")

			By("working with the replaced key")
			Expect(cli.run("consoles", "get")).To(succeed())
		})

		It("refuses --replace-key outside the e-mail and password flow", func() {
			login := cli.run("login", "--cloud-address", shared.cloudURL, "--insecure-skip-tls-verify",
				"--api-key", shared.apiKey, "--console", consoleID, "--name", "cloud", "--replace-key")

			Expect(login).To(exitWith(1))
			Expect(login.stderr).To(ContainSubstring("--sso"))
		})

		It("creates an API key for the account and continues as a cloud sign-in", func() {
			login := cli.runWithInput(ssoPassword+"\n", "login", "--sso", "--cloud-address", shared.cloudURL,
				"--insecure-skip-tls-verify", "--username", ssoUsername, "--password-stdin",
				"--one-time-code", ssoOneTimeCode, "--key-expiration", "3m",
				"--console", consoleID, "--name", "sso")

			Expect(login).To(succeed())
			Expect(login.stdout).To(ContainSubstring(`The context "sso" is ready.`))
			Expect(login.stdout).To(ContainSubstring(consoleName))
			Expect(login.stdout).NotTo(ContainSubstring(ssoPassword))

			By("having created an API key for the account and stored it")
			credentials := readFile(cli.credentialsFile)
			Expect(credentials).To(MatchRegexp(`(?s)sso:.*apiKey: \S+`))
			Expect(login.stdout).To(ContainSubstring("stored in the file credential store"))

			By("never storing the password")
			Expect(readFile(cli.configFile)).NotTo(ContainSubstring(ssoPassword))
			Expect(credentials).NotTo(ContainSubstring(ssoPassword))

			By("recording a cloud account with the e-mail address")
			describe := cli.run("ctx", "describe")
			Expect(describe).To(succeed())
			Expect(describe.stdout).To(ContainSubstring(ssoUsername))
			Expect(describe.stdout).To(ContainSubstring("reachable"))

			By("listing the consoles with the created key")
			Expect(cli.run("consoles", "get").stdout).To(ContainSubstring(consoleName))

			By("working like any cloud context afterwards")
			clients := cli.run("clients", "get", "--limit", "2")
			Expect(clients).To(succeed())
		})

		It("rejects a wrong one-time code", func() {
			login := cli.runWithInput(ssoPassword+"\n", "login", "--sso", "--cloud-address", shared.cloudURL,
				"--insecure-skip-tls-verify", "--username", ssoUsername, "--password-stdin", "--one-time-code", "000000",
				"--console", consoleID, "--name", "sso")

			Expect(login).To(exitWith(1))
			Expect(login.stderr).To(ContainSubstring("one-time code"))
			Expect(login.stderr).NotTo(ContainSubstring(ssoPassword))
			Expect(cli.configFile).NotTo(BeAnExistingFile())
		})
	})
})
