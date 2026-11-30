package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"os/user"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

const (
	// minDuration and maxDuration bound the length of a cast.
	minDuration = 10 * time.Second
	maxDuration = 45 * time.Second

	// maxCastLine is the longest line of a cast file that is read back.
	maxCastLine = 8 << 20

	// The sequences that enter and leave the alternate screen.
	enterAltScreen = "\x1b[?1049h"
	leaveAltScreen = "\x1b[?1049l"

	// minSecretName is the shortest machine-specific name worth searching
	// for; shorter ones match by accident.
	minSecretName = 3
)

// report summarizes one checked cast.
type report struct {
	name     string
	bytes    int64
	events   int
	duration time.Duration
}

// allowedNetworks are the address ranges the demo data set uses: private,
// loopback, carrier-grade NAT and documentation ranges.
func allowedNetworks() []netip.Prefix {
	return []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
	}
}

// The patterns of the content checks.
var (
	// escapeSequence matches the control sequences of a terminal stream.
	escapeSequence = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b\[[0-?]*[ -/]*[@-~]|\x1b[()][0-9A-B]|\x1b[=>78]`)

	// ipv4 matches a dotted quad that is not part of a longer number.
	ipv4 = regexp.MustCompile(`(?:^|[^0-9.])((?:[0-9]{1,3}\.){3}[0-9]{1,3})(?:[^0-9.]|$)`)

	// colorSequence matches an SGR sequence that sets a 24-bit or 256-color
	// foreground or background.
	colorSequence = regexp.MustCompile(`\x1b\[[0-9;]*[34]8;[25];[0-9;]*m`)

	// windowTitle matches an OSC sequence that sets the window or icon
	// title.
	windowTitle = regexp.MustCompile(`\x1b\][012];([^\x07\x1b]*)`)
)

// forbiddenTexts returns what must not appear in a cast: the names and
// paths that identify the machine a recording was made on.
func forbiddenTexts(scratch string) []string {
	forbidden := []string{"/Users/", "/home/", "/var/folders/", "/private/"}

	if scratch != "" {
		forbidden = append(forbidden, scratch)
	}

	if current, userErr := user.Current(); userErr == nil {
		forbidden = appendName(forbidden, current.Username)
		forbidden = appendName(forbidden, current.HomeDir)
	}

	if host, hostErr := os.Hostname(); hostErr == nil {
		forbidden = appendName(forbidden, host)

		if short, _, dotted := strings.Cut(host, "."); dotted {
			forbidden = appendName(forbidden, short)
		}
	}

	return forbidden
}

// appendName adds a name unless it is too short to search for.
func appendName(names []string, name string) []string {
	if len(name) < minSecretName {
		return names
	}

	return append(names, name)
}

// checkCast reads a cast back and verifies that it is well-formed, colored,
// leaves the terminal as it found it, and gives nothing away about the
// machine it was recorded on.
func checkCast(path, name, scratch string) (report, humane.Error) {
	result := report{name: name}

	info, statErr := os.Stat(path)
	if statErr != nil {
		return result, humane.Wrap(statErr, fmt.Sprintf("The cast %q does not exist.", path),
			"Record it with `mise run docs:casts`.")
	}

	result.bytes = info.Size()

	file, openErr := os.Open(path) //nolint:gosec // G304: the path comes from the developer's command line
	if openErr != nil {
		return result, humane.Wrap(openErr, fmt.Sprintf("The cast %q cannot be read.", path),
			"Check the file's permissions.")
	}

	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxCastLine)

	if !scanner.Scan() {
		return result, problem(name, "is empty")
	}

	var head header
	if headErr := json.Unmarshal(scanner.Bytes(), &head); headErr != nil || head.Version != castVersion || head.Width == 0 || head.Height == 0 {
		return result, problem(name, "does not start with an asciicast v2 header")
	}

	var stream strings.Builder

	previous := -1.0

	for scanner.Scan() {
		var line []any
		if lineErr := json.Unmarshal(scanner.Bytes(), &line); lineErr != nil || len(line) != 3 { //nolint:mnd // an event is [time, type, data]
			return result, problem(name, fmt.Sprintf("has an event that is not valid JSON (event %d)", result.events+1))
		}

		at, isNumber := line[0].(float64)
		kind, isKind := line[1].(string)
		data, isData := line[2].(string)

		if !isNumber || !isKind || !isData || kind != "o" {
			return result, problem(name, fmt.Sprintf("has a malformed event (event %d)", result.events+1))
		}

		if at < previous {
			return result, problem(name, fmt.Sprintf("has timestamps that go backwards (event %d)", result.events+1))
		}

		previous = at
		result.events++

		stream.WriteString(data)
	}

	result.duration = time.Duration(previous * float64(time.Second))

	return result, checkContent(name, head, stream.String(), result.duration, scratch)
}

// checkContent verifies the terminal stream of a cast.
func checkContent(name string, head header, stream string, length time.Duration, scratch string) humane.Error {
	if length < minDuration || length > maxDuration {
		return problem(name, fmt.Sprintf("runs %s, outside %s to %s", length.Round(time.Second), minDuration, maxDuration))
	}

	if strings.ContainsRune(stream, utf8.RuneError) {
		return problem(name, "contains a broken character")
	}

	if !colorSequence.MatchString(stream) {
		return problem(name, "contains no color sequences")
	}

	if screenErr := checkScreen(name, stream); screenErr != nil {
		return screenErr
	}

	return checkPrivacy(name, stream, head.Title, scratch)
}

// checkScreen verifies that a cast leaves the terminal as it found it and
// sets no window title of its own.
func checkScreen(name, stream string) humane.Error {
	if strings.Count(stream, enterAltScreen) != strings.Count(stream, leaveAltScreen) {
		return problem(name, "does not leave the alternate screen as often as it enters it")
	}

	if last := strings.LastIndex(stream, enterAltScreen); last >= 0 && strings.LastIndex(stream, leaveAltScreen) < last {
		return problem(name, "ends inside the alternate screen")
	}

	for _, match := range windowTitle.FindAllStringSubmatch(stream, -1) {
		if title := match[1]; title != "" && !strings.HasPrefix(strings.ToLower(title), "unifi") {
			return problem(name, fmt.Sprintf("sets the window title %q", title))
		}
	}

	return nil
}

// checkPrivacy verifies that a cast gives nothing away about the machine it
// was recorded on: no name, no path, and no address outside the demo data.
func checkPrivacy(name, stream, title, scratch string) humane.Error {
	visible := escapeSequence.ReplaceAllString(stream, "") + "\n" + title

	for _, forbidden := range forbiddenTexts(scratch) {
		if strings.Contains(visible, forbidden) || strings.Contains(stream, forbidden) {
			return problem(name, fmt.Sprintf("contains %q, which identifies the recording machine", forbidden))
		}
	}

	for _, match := range ipv4.FindAllStringSubmatch(visible, -1) {
		address, parseErr := netip.ParseAddr(match[1])
		if parseErr == nil && !allowed(address) {
			return problem(name, fmt.Sprintf("contains the address %s, which is outside the demo data's ranges", address))
		}
	}

	return nil
}

// allowed reports whether an address belongs to the demo data's ranges.
func allowed(address netip.Addr) bool {
	for _, network := range allowedNetworks() {
		if network.Contains(address) {
			return true
		}
	}

	return false
}

// problem builds the error of a failed check.
func problem(name, what string) humane.Error {
	return humane.New(fmt.Sprintf("The cast %q %s.", name, what),
		"Fix the scenario in hack/casts or the recorder, then record again with `mise run docs:casts`.")
}
