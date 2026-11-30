//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("First run", func() {
	var cli *installation

	BeforeEach(func() {
		cli = newInstallation()
	})

	It("reports its version without any configuration", func() {
		version := cli.run("version")

		Expect(version).To(succeed())
		Expect(version.stdout).To(ContainSubstring("Version"))
		Expect(version.stderr).To(BeEmpty())

		By("printing the bare version for scripts")
		short := cli.run("--version")
		Expect(short).To(succeed())
		Expect(short.stdout).To(HavePrefix("unifi "))
	})

	It("explains how to sign in when no context exists", func() {
		clients := cli.run("clients", "get")

		Expect(clients).To(exitWith(1))
		Expect(clients.stdout).To(BeEmpty())
		Expect(clients.stderr).To(ContainSubstring("No context is selected."))
		Expect(clients.stderr).To(ContainSubstring("unifi login"))

		By("listing no contexts, with the same hint")
		contexts := cli.run("ctx", "get")
		Expect(contexts).To(succeed())
		Expect(contexts.stdout).To(ContainSubstring("unifi login"))

		By("printing an empty prompt segment instead of failing a shell prompt")
		prompt := cli.run("prompt")
		Expect(prompt).To(succeed())
		Expect(prompt.stdout).To(BeEmpty())
		Expect(cli.run("prompt", "--check")).To(exitWith(1))
	})

	It("refuses a non-interactive sign-in that lacks an API key", func() {
		login := cli.run("login", "--local", "--address", shared.url, "--insecure-skip-tls-verify")

		Expect(login).To(exitWith(1))
		Expect(login.stderr).To(ContainSubstring("needs an API key"))
		Expect(login.stderr).To(ContainSubstring("--api-key-stdin"))
		Expect(cli.configFile).NotTo(BeAnExistingFile())
	})

	It("rejects a wrong API key and creates nothing", func() {
		login := cli.run("login", "--local", "--address", shared.url, "--insecure-skip-tls-verify",
			"--api-key", "not-the-key", "--name", contextName)

		Expect(login).To(exitWith(1))
		Expect(login.stderr).To(ContainSubstring("rejected the API key"))
		Expect(cli.configFile).NotTo(BeAnExistingFile())
		Expect(cli.credentialsFile).NotTo(BeAnExistingFile())
	})

	Describe("signing in with an API key", Ordered, func() {
		var signedInCLI *installation

		BeforeAll(func() {
			// The steps below build on one another, like a user's first
			// session, so they share one installation.
			signedInCLI = newInstallation()
		})

		It("signs in non-interactively and tells where everything went", func() {
			login := signedInCLI.run("login", "--local", "--address", shared.url, "--insecure-skip-tls-verify",
				"--api-key", shared.apiKey, "--name", contextName)

			Expect(login).To(succeed())
			Expect(login.stdout).To(ContainSubstring(`The context "demo" is ready.`))
			Expect(login.stdout).To(ContainSubstring(shared.url))
			Expect(login.stdout).To(ContainSubstring(siteDefault))
			Expect(login.stdout).To(ContainSubstring("stored in the file credential store"))
			Expect(login.stdout).NotTo(ContainSubstring(shared.apiKey), "the API key must never be echoed")
			Expect(login.stderr).NotTo(ContainSubstring(shared.apiKey))
		})

		It("lists, names and describes the new context", func() {
			By("listing it as the current one")
			list := signedInCLI.run("ctx", "get")
			Expect(list).To(succeed())
			Expect(list.stdout).To(MatchRegexp(`→\s+demo\s+demo\s+local\s+demo\s+Default`))

			By("printing only its name for scripts")
			current := signedInCLI.run("ctx", "current")
			Expect(current).To(succeed())
			Expect(current.stdout).To(Equal("demo\n"))

			By("checking that the controller answers")
			describe := signedInCLI.run("ctx", "describe")
			Expect(describe).To(succeed())
			Expect(describe.stdout).To(ContainSubstring("reachable"))
			Expect(describe.stdout).To(ContainSubstring(shared.url))
			Expect(describe.stdout).To(ContainSubstring(siteLake))
			Expect(describe.stdout).NotTo(ContainSubstring(shared.apiKey))
		})

		It("keeps the API key out of the configuration file", func() {
			info, statErr := os.Stat(signedInCLI.configFile)
			Expect(statErr).NotTo(HaveOccurred())
			Expect(info.Mode().Perm()).To(Equal(os.FileMode(0o600)), "the configuration is readable by its owner only")

			config := readFile(signedInCLI.configFile)
			Expect(config).To(ContainSubstring("currentContext: demo"))
			Expect(config).To(ContainSubstring("insecureSkipTlsVerify: true"))
			Expect(config).NotTo(ContainSubstring(shared.apiKey))
		})

		It("stores the API key in the credentials file, not in the OS keychain", func() {
			By("saying so at sign-in is covered above; the key is in the file")
			info, statErr := os.Stat(signedInCLI.credentialsFile)
			Expect(statErr).NotTo(HaveOccurred(), "with UNIFI_CREDENTIAL_STORE=file the key goes to the credentials file")
			Expect(info.Mode().Perm()).To(Equal(os.FileMode(0o600)), "the credentials are readable by their owner only")
			Expect(readFile(signedInCLI.credentialsFile)).To(ContainSubstring(shared.apiKey))

			By("naming the file store, and no keychain, as the home of the key")
			describe := signedInCLI.run("ctx", "describe", "--offline")
			Expect(describe).To(succeed())
			Expect(describe.stdout).To(ContainSubstring("file credential store"))
			Expect(describe.stdout).NotTo(ContainSubstring("keyring"))

			By("never having asked the keychain, according to the log")
			log := readFile(signedInCLI.logFile)
			Expect(log).To(ContainSubstring(`"store":"file"`))
			Expect(log).NotTo(ContainSubstring(`"store":"keyring"`))

			By("showing the file, not its content, in `config path`")
			paths := signedInCLI.run("config", "path")
			Expect(paths).To(succeed())
			Expect(paths.stdout).To(ContainSubstring(signedInCLI.credentialsFile))
			Expect(paths.stdout).To(ContainSubstring(signedInCLI.configFile))

			By("never printing the key in the effective configuration")
			view := signedInCLI.run("config", "view")
			Expect(view).To(succeed())
			Expect(view.stdout).NotTo(ContainSubstring(shared.apiKey))
		})

		It("talks to the controller right away", func() {
			clients := signedInCLI.run("clients", "get", "--limit", "3")

			Expect(clients).To(succeed())
			Expect(clients.stdout).To(ContainSubstring("NAME"))
			Expect(clients.stderr).To(BeEmpty())
		})

		It("signs out and forgets the key", func() {
			logout := signedInCLI.run("logout", "--yes")

			Expect(logout).To(succeed())
			Expect(logout.stdout).To(ContainSubstring(`Signed out of the context "demo".`))

			By("removing the context")
			Expect(signedInCLI.run("ctx", "current")).To(exitWith(1))
			Expect(readFile(signedInCLI.configFile)).NotTo(ContainSubstring("name: demo"))

			By("removing the stored key")
			if _, statErr := os.Stat(signedInCLI.credentialsFile); statErr == nil {
				Expect(readFile(signedInCLI.credentialsFile)).NotTo(ContainSubstring(shared.apiKey))
			}

			By("failing the next command with the sign-in hint")
			clients := signedInCLI.run("clients", "get")
			Expect(clients).To(exitWith(1))
			Expect(clients.stderr).To(ContainSubstring("unifi login"))
		})
	})

	It("uses UNIFI_API_KEY without storing anything", func() {
		By("writing a configuration by hand, as a CI job would")
		writeFile(cli.configFile, `apiVersion: unifi.specht-labs.de/v1alpha1
kind: Config
currentContext: ci
accounts:
  - name: ci
    type: local
controllers:
  - name: mock
    address: `+shared.url+`
    insecureSkipTlsVerify: true
contexts:
  - name: ci
    account: ci
    controller: mock
    site: Default
`)

		By("failing without a key, with advice that names the variable")
		missing := cli.run("sites", "get")
		Expect(missing).To(exitWith(1))
		Expect(missing.stderr).To(ContainSubstring("UNIFI_API_KEY"))

		By("succeeding with the key in the environment")
		sites := cli.runWithEnv(map[string]string{"UNIFI_API_KEY": shared.apiKey}, "sites", "get")
		Expect(sites).To(succeed())
		Expect(sites.stdout).To(ContainSubstring(siteLake))
		Expect(filepath.Join(cli.home, "config", "unifi-cli", "credentials.yaml")).NotTo(BeAnExistingFile())
	})
})
