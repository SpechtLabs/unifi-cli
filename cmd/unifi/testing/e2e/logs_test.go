//go:build e2e

package e2e_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("The application log", func() {
	var cli *installation

	BeforeEach(func() {
		cli = signedIn()
	})

	It("records a failed command without the API key", func() {
		By("failing a command against the controller")
		failed := cli.run("networks", "describe", "Basement")
		Expect(failed).To(exitWith(1))

		By("failing a command the user can fix, which needs no pointer to the log")
		readOnly := newInstallation()
		readOnly.login(contextReadOnly, shared.readOnlyAPIKey)

		refused := readOnly.run("ports", "rename", coreSwitch, "14", "Read Only")
		Expect(refused).To(exitWith(1))
		Expect(refused.stderr).NotTo(ContainSubstring("Details are in the log"))

		By("failing unexpectedly, on a controller that answers 500, which points at the log")
		broken := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			http.Error(writer, "the database is on fire", http.StatusInternalServerError)
		}))
		DeferCleanup(broken.Close)

		lost := signedIn()
		writeFile(lost.configFile, strings.Replace(readFile(lost.configFile), shared.url, broken.URL, 1))

		unexpected := lost.run("sites", "get")
		Expect(unexpected).To(exitWith(1))
		Expect(strings.Join(strings.Fields(unexpected.stderr), "")).To(
			ContainSubstring(strings.Join(strings.Fields("Details are in the log: "+lost.logFile), "")),
			"the error names the log file")
		Expect(unexpected.stderr).NotTo(ContainSubstring("/integration/v1/"), "request paths belong in the log, not on the screen")

		lostLog := readFile(lost.logFile)
		Expect(lostLog).To(ContainSubstring("command failed"))
		Expect(lostLog).To(ContainSubstring("the database is on fire"), "the log keeps what the controller answered")
		Expect(lostLog).NotTo(ContainSubstring(shared.apiKey))

		By("finding the log under the state directory")
		Expect(cli.logFile).To(BeARegularFile())
		Expect(readOnly.logFile).To(BeARegularFile())

		log := readFile(cli.logFile)
		Expect(log).To(ContainSubstring("command failed"))
		Expect(log).To(ContainSubstring("Basement"))

		refusedLog := readFile(readOnly.logFile)
		Expect(refusedLog).To(ContainSubstring("command failed"))
		Expect(refusedLog).To(ContainSubstring("not allowed"))

		By("keeping the API keys out of it")
		Expect(log).NotTo(ContainSubstring(shared.apiKey))
		Expect(refusedLog).NotTo(ContainSubstring(shared.readOnlyAPIKey))

		By("keeping the log private")
		info, statErr := os.Stat(cli.logFile)
		Expect(statErr).NotTo(HaveOccurred())
		Expect(info.Mode().Perm()&0o077).To(BeZero(), "the log is readable by its owner only")
	})

	It("keeps the API key out of the log at debug level, where requests are logged", func() {
		debug := map[string]string{"UNIFI_LOG_LEVEL": "debug"}

		Expect(cli.runWithEnv(debug, "clients", "get", "--limit", "1")).To(succeed())
		Expect(cli.runWithEnv(debug, "networks", "get")).To(succeed())

		log := readFile(cli.logFile)
		Expect(log).To(ContainSubstring("/integration/v1/"), "debug logging records the requests")
		Expect(log).NotTo(ContainSubstring(shared.apiKey))
	})

	It("tells where the log lives", func() {
		paths := cli.run("config", "path")

		Expect(paths).To(succeed())
		Expect(paths.stdout).To(ContainSubstring(cli.logFile))
	})
})
