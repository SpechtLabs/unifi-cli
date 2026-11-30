//go:build e2e

package e2e_test

import (
	"io/fs"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("The configuration shell", func() {
	var cli *installation

	BeforeEach(func() {
		cli = signedIn()
	})

	It("runs one command with -c", func() {
		show := cli.run("shell", "-c", "show interfaces 'Core Switch'")

		Expect(show).To(succeed())
		Expect(show.stdout).To(ContainSubstring("Uplink UDM"))
		Expect(show.stdout).To(ContainSubstring("NAS"))
		Expect(show.stderr).To(BeEmpty())
	})

	It("accepts abbreviated keywords", func() {
		full := cli.run("shell", "-c", "show devices")
		short := cli.run("shell", "-c", "sh dev")

		Expect(full).To(succeed())
		Expect(short).To(succeed())
		Expect(short.stdout).To(Equal(full.stdout))
		Expect(full.stdout).To(ContainSubstring(coreSwitch))
	})

	It("reports the versions on both ends", func() {
		version := cli.run("shell", "-c", "show version")

		Expect(version).To(succeed())
		Expect(version.stdout).To(MatchRegexp(`UniFi Network\s+\d+\.\d+`))
		Expect(version.stdout).To(MatchRegexp(`Context\s+demo`))
	})

	It("runs a script from standard input", func() {
		script := cli.runWithInput("show version\nshow sites\n", "shell")

		Expect(script).To(succeed())
		Expect(script.stdout).To(ContainSubstring("UniFi Network"))
		Expect(script.stdout).To(ContainSubstring(siteLake))
	})

	It("changes a port from a configuration-mode script", func() {
		DeferCleanup(func() { cli.run("ports", "set", coreSwitch, "15", "--name", "Port 15", "--poe", "auto") })

		script := cli.runWithInput("configure terminal\ninterface 'Core Switch' 15\nname Shell Port\npoe off\nend\n", "shell")
		Expect(script).To(succeed())
		Expect(script.stdout).To(ContainSubstring(`renamed to "Shell Port"`))

		By("seeing the change from the ordinary command")
		changed := port(cli, "Shell Port")
		Expect(changed.Idx).To(Equal(15))
		Expect(string(changed.PoEMode)).To(Equal("off"))

		By("and from the shell's own show command")
		show := cli.run("shell", "-c", "show interfaces 'Core Switch' 'Shell Port'")
		Expect(show).To(succeed())
		Expect(show.stdout).To(ContainSubstring("Core Switch port 15 (Shell Port)"))
	})

	It("runs several -c commands in order, in one session", func() {
		DeferCleanup(func() { cli.run("ports", "rename", coreSwitch, "16", "Port 16") })

		session := cli.run("shell", "-c", "conf t", "-c", "interface 'Core Switch' 16", "-c", "name Chained", "-c", "end",
			"-c", "show interfaces 'Core Switch' Chained")

		Expect(session).To(succeed())
		Expect(session.stdout).To(ContainSubstring("Core Switch port 16 (Chained)"))
	})

	Describe("staged changes in a script", func() {
		It("applies them at `commit`", func() {
			DeferCleanup(func() { cli.run("networks", "set", "Guest", "--set", "mdnsForwardingEnabled=false") })

			before := object(cli, "networks", "get", "Guest").Spec["mdnsForwardingEnabled"]
			Expect(before).To(BeFalse())

			script := cli.runWithInput("configure terminal\nnetwork Guest\nset mdnsForwardingEnabled true\ncommit\nend\n", "shell")

			Expect(script).To(succeed())
			Expect(object(cli, "networks", "get", "Guest").Spec).To(HaveKeyWithValue("mdnsForwardingEnabled", true))
		})

		It("refuses to leave a mode with changes that were neither committed nor aborted", func() {
			for name, script := range map[string]string{
				"exit":             "configure terminal\nnetwork Guest\nset mdnsForwardingEnabled true\nexit\n",
				"end":              "configure terminal\nnetwork Guest\nset mdnsForwardingEnabled true\nend\n",
				"the script's end": "configure terminal\nnetwork Guest\nset mdnsForwardingEnabled true\n",
			} {
				left := cli.runWithInput(script, "shell")

				Expect(left).To(exitWith(1), name)
				Expect(left.stderr).To(ContainSubstring("without applying"), name)
				Expect(left.stderr).To(ContainSubstring("commit"), name)
				Expect(object(cli, "networks", "get", "Guest").Spec).To(HaveKeyWithValue("mdnsForwardingEnabled", false), name)
			}
		})

		It("discards them at `abort`", func() {
			script := cli.runWithInput("configure terminal\nnetwork Guest\nset mdnsForwardingEnabled true\nabort\nend\n", "shell")

			Expect(script).To(succeed())
			Expect(script.stdout).To(ContainSubstring("Discarded 1 staged change."))
			Expect(object(cli, "networks", "get", "Guest").Spec).To(HaveKeyWithValue("mdnsForwardingEnabled", false))
		})
	})

	It("never shows a secret, not while staging it and not afterwards", func() {
		const secret = "shell-secret-passphrase"

		DeferCleanup(func() {
			cli.runWithInput("demo-wifi-passphrase\n", "wifi", "set", "Nordlicht IoT", "--passphrase-stdin")
		})

		script := cli.runWithInput(
			"configure terminal\nwifi 'Nordlicht IoT'\nset securityConfiguration.passphrase "+secret+"\nshow\ndiff\ncommit\nend\n"+
				"show wifi\nshow running-config\n", "shell")

		Expect(script).To(succeed())
		Expect(script.stdout + script.stderr).NotTo(ContainSubstring(secret))
		Expect(script.stdout).To(ContainSubstring("<redacted>"))

		By("having stored it on the controller all the same")
		Expect(cli.run("wifi", "get", "Nordlicht IoT", "-o", "yaml", "--show-secrets").stdout).To(ContainSubstring("passphrase: " + secret))

		By("leaving it out of the history and the log")
		Expect(filepath.WalkDir(filepath.Join(cli.home, "state"), func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil || entry.IsDir() {
				return walkErr
			}

			Expect(readFile(path)).NotTo(ContainSubstring(secret), path)

			return nil
		})).To(Succeed())
	})

	It("stops a script at the first line that fails", func() {
		DeferCleanup(func() { cli.run("ports", "rename", coreSwitch, "14", "Port 14") })

		script := cli.runWithInput(
			"configure terminal\ninterface 'Core Switch' 14\nname Before Failure\nfrobnicate the widgets\nname After Failure\n", "shell")

		Expect(script).To(exitWith(1))
		Expect(script.stderr).To(ContainSubstring("Line 4 of standard input failed"))
		Expect(script.stderr).To(ContainSubstring("frobnicate"))

		By("having applied the lines before the failure")
		Expect(port(cli, "14").Name).To(Equal("Before Failure"))

		By("not running the lines after it")
		Expect(cli.run("ports", "get", coreSwitch, "After Failure")).To(exitWith(1))
	})

	It("names what can follow an incomplete command", func() {
		incomplete := cli.run("shell", "-c", "show")

		Expect(incomplete).To(exitWith(1))
		Expect(incomplete.stderr).To(ContainSubstring("incomplete"))
		Expect(incomplete.stderr).To(ContainSubstring("interfaces"))
	})

	It("refuses a disruptive command in a script without --yes", func() {
		unconfirmed := cli.run("shell", "-c", "reload 'AP Office'")
		Expect(unconfirmed).To(exitWith(1))
		Expect(unconfirmed.stderr).To(ContainSubstring("--yes"))

		confirmed := cli.run("shell", "--yes", "-c", "reload 'AP Office'")
		Expect(confirmed).To(succeed())
		Expect(confirmed.stdout).To(ContainSubstring("AP Office is restarting."))
	})

	It("does nothing, quietly, for an empty script", func() {
		empty := cli.run("shell")

		Expect(empty).To(succeed())
		Expect(empty.stdout).To(BeEmpty(), "a script gets no welcome banner")
		Expect(empty.stderr).To(BeEmpty())
	})
})
