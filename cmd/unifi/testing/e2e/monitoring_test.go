//go:build e2e

package e2e_test

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// The mock controller's clock is frozen at this day, so the specs select
// events by date instead of by "the last hour" of the real clock.
const demoDay = "2026-03-14"

// widestLine returns the width of the widest line in terminal cells. Every
// glyph the dashboard draws is one cell wide.
func widestLine(text string) int {
	widest := 0

	for line := range strings.SplitSeq(text, "\n") {
		widest = max(widest, utf8.RuneCountInString(line))
	}

	return widest
}

var _ = Describe("Monitoring", func() {
	var cli *installation

	BeforeEach(func() {
		cli = signedIn()
	})

	Describe("the dashboard", func() {
		defaultWidgets := []string{
			"Health", "Internet", "ISP", "Traffic", "Clients", "Top Clients", "Top Access Points", "Air View", "Devices", "Events",
		}

		DescribeTable("draws one frame with every default widget within the terminal's width",
			func(columns string, width int) {
				dashboard := cli.runWithEnv(map[string]string{"COLUMNS": columns}, "dashboard", "--once")

				Expect(dashboard).To(succeed())
				Expect(dashboard.stderr).To(BeEmpty())

				for _, title := range defaultWidgets {
					Expect(dashboard.stdout).To(ContainSubstring("─ "+title+" ─"), "the %s widget", title)
				}

				Expect(widestLine(dashboard.stdout)).To(BeNumerically("<=", width), "no line may exceed the terminal")
				Expect(hasANSI(dashboard.stdout)).To(BeFalse(), "a pipe gets no styling")
			},
			Entry("on a wide terminal", "120", 120),
			Entry("on a standard terminal", "80", 80),
			Entry("on a very wide terminal", "200", 200),
		)

		It("draws a single frame in a pipe without --once", func() {
			dashboard := cli.run("dashboard")

			Expect(dashboard).To(succeed())
			Expect(dashboard.stdout).To(ContainSubstring("─ Health ─"))
		})

		It("draws only the widgets asked for", func() {
			dashboard := cli.runWithEnv(map[string]string{"COLUMNS": "100"},
				"dashboard", "--once", "--widget", "traffic", "--widget", "clients")

			Expect(dashboard).To(succeed())
			Expect(dashboard.stdout).To(ContainSubstring("─ Traffic ─"))
			Expect(dashboard.stdout).To(ContainSubstring("─ Clients ─"))
			Expect(dashboard.stdout).NotTo(ContainSubstring("─ Health ─"))
			Expect(dashboard.stdout).NotTo(ContainSubstring("─ Devices ─"))
		})

		It("rejects an unknown widget and lists the known ones", func() {
			dashboard := cli.run("dashboard", "--once", "--widget", "weather")

			Expect(dashboard).To(exitWith(1))
			Expect(dashboard.stderr).To(ContainSubstring(`"weather" is not a widget type.`))
			Expect(dashboard.stderr).To(ContainSubstring("--list-widgets"))

			widgets := cli.run("dashboard", "--list-widgets")
			Expect(widgets).To(succeed())
			Expect(widgets.stdout).To(MatchRegexp(`top-clients\s+Clients ranked`))
		})

		It("prints the data behind the widgets as JSON", func() {
			dashboard := cli.run("dashboard", "--output", "json")

			Expect(dashboard).To(succeed())
			Expect(dashboard.stderr).To(BeEmpty())

			var snapshot struct {
				Context string       `json:"context"`
				Site    api.Site     `json:"site"`
				Devices []api.Device `json:"devices"`
				Clients []api.Client `json:"clients"`
			}

			Expect(json.Unmarshal([]byte(dashboard.stdout), &snapshot)).To(Succeed())
			Expect(snapshot.Context).To(Equal(contextName))
			Expect(snapshot.Site.Name).To(Equal(siteDefault))
		})

		It("needs a terminal for the live view", func() {
			watch := cli.run("dashboard", "--watch")

			Expect(watch).To(exitWith(1))
			Expect(watch.stderr).To(ContainSubstring("needs a terminal"))
		})

		It("follows --site", func() {
			dashboard := cli.runWithEnv(map[string]string{"COLUMNS": "120"}, "dashboard", "--once", "--site", siteLake)

			Expect(dashboard).To(succeed())
			Expect(dashboard.stdout).To(ContainSubstring("Lake House"))
			Expect(dashboard.stdout).To(ContainSubstring("Seeblick DSL"))
		})
	})

	Describe("the topology", func() {
		It("draws the diagram from the internet down to the access points", func() {
			topology := cli.runWithEnv(map[string]string{"COLUMNS": "140"}, "topology")

			Expect(topology).To(succeed())
			Expect(topology.stdout).To(ContainSubstring("Nordlicht Fiber"))
			Expect(topology.stdout).To(ContainSubstring("● Dream Machine Pro Max"))
			Expect(topology.stdout).To(ContainSubstring("● Core Switch"))
			Expect(topology.stdout).To(ContainSubstring("✗ AP Garden"))
			Expect(topology.stdout).To(ContainSubstring("mesh"))
			Expect(widestLine(topology.stdout)).To(BeNumerically("<=", 140))

			gateway := strings.Index(topology.stdout, "Dream Machine Pro Max")
			core := strings.Index(topology.stdout, "Core Switch")
			garage := strings.Index(topology.stdout, "Garage Switch")
			Expect(gateway).To(BeNumerically("<", core), "the gateway is drawn above the switch it feeds")
			Expect(core).To(BeNumerically("<", garage))
		})

		It("draws an indented tree with --layout tree", func() {
			tree := cli.run("topology", "--layout", "tree")

			Expect(tree).To(succeed())
			Expect(tree.stdout).To(MatchRegexp(`(?m)^└─ Dream Machine Pro Max`))
			Expect(tree.stdout).To(MatchRegexp(`(?m)^   └─ Core Switch`))
			Expect(tree.stdout).To(MatchRegexp(`(?m)^      [├└]─ Garage Switch`))
			Expect(tree.stdout).NotTo(ContainSubstring("Galaxy S25"))
		})

		It("adds the clients with --clients", func() {
			tree := cli.run("topology", "--layout", "tree", "--clients")
			Expect(tree).To(succeed())
			Expect(tree.stdout).To(ContainSubstring("Gaming PC"))
			Expect(tree.stdout).To(ContainSubstring("more clients"))

			diagram := cli.runWithEnv(map[string]string{"COLUMNS": "200"}, "topology", "--clients")
			Expect(diagram).To(succeed())
			Expect(diagram.stdout).To(ContainSubstring("clients"))
			Expect(widestLine(diagram.stdout)).To(BeNumerically("<=", 200))
		})

		It("falls back to a layout that fits a narrow terminal", func() {
			narrow := cli.runWithEnv(map[string]string{"COLUMNS": "60"}, "topology")

			Expect(narrow).To(succeed())
			Expect(narrow.stdout).To(ContainSubstring("Core Switch"))
			Expect(widestLine(narrow.stdout)).To(BeNumerically("<=", 60))
		})

		It("prints the tree as JSON", func() {
			topology := cli.run("topology", "-o", "json")

			Expect(topology).To(succeed())
			Expect(topology.stderr).To(BeEmpty())
			Expect(json.Valid([]byte(topology.stdout))).To(BeTrue())
			Expect(topology.stdout).To(ContainSubstring(`"name": "Core Switch"`))
		})

		It("rejects an unknown layout", func() {
			topology := cli.run("topology", "--layout", "spiral")

			Expect(topology).To(exitWith(1))
			Expect(topology.stderr).To(ContainSubstring("tree"))
		})
	})

	Describe("the event log", func() {
		It("lists the newest events first", func() {
			var events []api.Event
			decodeJSON(cli.run("events", "get", "--since", demoDay, "-o", "json"), &events)

			Expect(events).NotTo(BeEmpty())

			for index := 1; index < len(events); index++ {
				Expect(events[index-1].Time).To(BeTemporally(">=", events[index].Time))
			}
		})

		It("limits the number of events", func() {
			var events []api.Event
			decodeJSON(cli.run("events", "get", "--limit", "3", "-o", "json"), &events)

			Expect(events).To(HaveLen(3))

			table := cli.run("events", "get", "--limit", "3")
			Expect(table).To(succeed())
			Expect(strings.Split(strings.TrimRight(table.stdout, "\n"), "\n")).To(HaveLen(4), "a header and three events")
		})

		It("selects a category, and the audit log", func() {
			var security []api.Event
			decodeJSON(cli.run("events", "get", "--category", "security", "-o", "json"), &security)
			Expect(security).NotTo(BeEmpty())

			for _, event := range security {
				Expect(event.Category).To(Equal(api.EventCategory("security")))
			}

			var audit []api.Event
			decodeJSON(cli.run("events", "get", "--audit", "-o", "json"), &audit)
			Expect(audit).NotTo(BeEmpty())

			for _, event := range audit {
				Expect(event.Category).To(Equal(api.EventCategory("admin")))
				Expect(event.Actor).NotTo(BeEmpty(), "the audit log says who did it")
			}

			By("rejecting an unknown category")
			bogus := cli.run("events", "get", "--category", "weather")
			Expect(bogus).To(exitWith(1))
			Expect(bogus.stderr).To(ContainSubstring("security"))
		})

		It("selects by time and severity", func() {
			By("a point in time")
			var since []api.Event
			decodeJSON(cli.run("events", "get", "--since", demoDay+"T12:00:00Z", "--limit", "200", "-o", "json"), &since)
			Expect(since).NotTo(BeEmpty())

			cutoff, parseErr := time.Parse(time.RFC3339, demoDay+"T12:00:00Z")
			Expect(parseErr).NotTo(HaveOccurred())

			for _, event := range since {
				Expect(event.Time).To(BeTemporally(">=", cutoff))
			}

			By("a duration that reaches back before the demo data")
			Expect(cli.run("events", "get", "--since", "43800h", "--limit", "1")).To(succeed())

			By("a severity floor")
			var critical []api.Event
			decodeJSON(cli.run("events", "get", "--severity", "critical", "-o", "json"), &critical)
			Expect(critical).NotTo(BeEmpty())

			for _, event := range critical {
				Expect(event.Severity).To(Equal(api.EventSeverity("critical")))
			}

			By("rejecting a time that is neither")
			bogus := cli.run("events", "get", "--since", "yesterday-ish")
			Expect(bogus).To(exitWith(1))
			Expect(bogus.stderr).To(ContainSubstring("neither a duration nor a point in time"))
		})

		It("leaves no unresolved placeholders in the messages", func() {
			var events []api.Event
			decodeJSON(cli.run("events", "get", "--limit", "500", "-o", "json"), &events)

			for _, event := range events {
				Expect(event.Message).NotTo(MatchRegexp(`\{[A-Za-z_]+\}`), event.Key)
			}
		})

		It("prints an event that happens while it follows", func() {
			interrupt, wait := cli.start(invocation{args: []string{
				"events", "get", "-f", "--audit", "--limit", "1", "--interval", "200ms", "-o", "json",
			}})

			By("letting it print the backlog")
			time.Sleep(time.Second)

			By("doing something an administrator would, from another terminal")
			Expect(signedIn().run("ports", "cycle", coreSwitch, "Intercom", "--yes")).To(succeed())

			By("giving the follower a few polls to see it")
			time.Sleep(3 * time.Second)

			interrupt()

			followed := wait()
			Expect(followed.code).To(BeElementOf(0, 130))

			lines := strings.Split(strings.TrimSpace(followed.stdout), "\n")
			Expect(len(lines)).To(BeNumerically(">=", 2), "the backlog and the new event:\n%s", followed.stdout)

			var last api.Event
			Expect(json.Unmarshal([]byte(lines[len(lines)-1]), &last)).To(Succeed())
			Expect(last.Message).To(ContainSubstring("power-cycled port 12 of Core Switch"))
			Expect(last.Category).To(Equal(api.EventCategory("admin")))
		})

		It("follows the log until interrupted", func() {
			interrupt, wait := cli.start(invocation{args: []string{
				"events", "get", "--follow", "--limit", "3", "--interval", "200ms", "-o", "json",
			}})

			By("letting it print the backlog and poll a few times")
			time.Sleep(1500 * time.Millisecond)

			By("pressing Ctrl-C")
			interrupt()

			followed := wait()

			// The command ends because the user asked it to: 0, or 130
			// (support.ExitCanceled) for an interrupted command.
			Expect(followed.code).To(BeElementOf(0, 130))
			Expect(followed.stderr).To(BeEmpty(), "an interrupt is not an error to report")

			By("having printed one JSON object per line, oldest first")
			lines := strings.Split(strings.TrimSpace(followed.stdout), "\n")
			Expect(lines).To(HaveLen(3))

			var previous time.Time

			for _, line := range lines {
				var event api.Event
				Expect(json.Unmarshal([]byte(line), &event)).To(Succeed(), line)
				Expect(event.Time).To(BeTemporally(">=", previous))
				previous = event.Time
			}
		})
	})
})
