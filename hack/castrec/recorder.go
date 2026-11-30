package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/creack/pty"
	humane "github.com/sierrasoftworks/humane-errors-go"
)

const (
	// termName is the terminal type the recorded programs see.
	termName = "xterm-256color"

	// prompt is the neutral prompt the recorder draws itself: no user, no
	// host, no path.
	prompt = "\x1b[1;38;2;71;151;255m❯\x1b[0m "

	// clearScreen erases the screen and homes the cursor.
	clearScreen = "\x1b[H\x1b[2J\x1b[3J"

	// The pace of typing: a base delay per character plus jitter.
	typeBase   = 45 * time.Millisecond
	typeJitter = 55 * time.Millisecond

	// beforeEnter is the beat between the last character and Enter.
	beforeEnter = 350 * time.Millisecond

	// finalHold is how long the last frame stays before the cast ends.
	finalHold = 2 * time.Second

	// commandTimeout bounds one recorded command.
	commandTimeout = 90 * time.Second

	// expectTimeout bounds the wait for expected output.
	expectTimeout = 15 * time.Second

	// expectPoll is how often the output is checked for expected text.
	expectPoll = 20 * time.Millisecond

	// mockStartTimeout bounds the wait for the mock controller.
	mockStartTimeout = 15 * time.Second

	// mockProbe is the pause between two health probes.
	mockProbe = 100 * time.Millisecond

	// directoryMode is the permission of the session's directories.
	directoryMode = 0o700

	// demoAccess is what the mock controller accepts as its full-access API
	// key. It is public and fixed.
	demoAccess = "demo-api-key"

	// readBuffer is the size of one read from the pseudo-terminal.
	readBuffer = 32 * 1024
)

// The answers to the queries programs send a terminal. Without them a
// program waits for its timeout before it draws.
const (
	queryBackground  = "\x1b]11;?"
	answerBackground = "\x1b]11;rgb:0b0b/0c0c/0e0e\x1b\\"
	queryForeground  = "\x1b]10;?"
	answerForeground = "\x1b]10;rgb:f4f4/f5f5/f6f6\x1b\\"
	queryAttributes  = "\x1b[c"
	answerAttributes = "\x1b[?62;22c"
)

// session is the isolated environment one scenario is recorded in: a
// scratch directory, a mock controller and the environment of the commands.
type session struct {
	scenario scenario
	binDir   string
	listen   string
	root     string
	workDir  string
	mock     *exec.Cmd
	jitter   uint64

	// clock tells the time; recordings measure real delays with it.
	clock func() time.Time
}

// newSession prepares the scratch directory of a scenario.
func newSession(current scenario, binDir, listen string) (*session, humane.Error) {
	root, tempErr := os.MkdirTemp("", "castrec-")
	if tempErr != nil {
		return nil, humane.Wrap(tempErr, "The scratch directory of the recording could not be created.",
			"Check that the temporary directory is writable.")
	}

	workDir := filepath.Join(root, "demo")
	if mkdirErr := os.MkdirAll(workDir, directoryMode); mkdirErr != nil {
		return nil, humane.Wrap(mkdirErr, "The working directory of the recording could not be created.",
			"Check that the temporary directory is writable.")
	}

	seed := fnv.New64a()
	_, _ = seed.Write([]byte(current.name))

	return &session{
		scenario: current,
		binDir:   binDir,
		listen:   listen,
		root:     root,
		workDir:  workDir,
		jitter:   seed.Sum64(),
		clock:    time.Now,
	}, nil
}

// close stops the mock controller and removes the scratch directory.
func (current *session) close() {
	if current.mock != nil && current.mock.Process != nil {
		_ = current.mock.Process.Kill()
		_ = current.mock.Wait()
	}

	_ = os.RemoveAll(current.root)
}

// environment returns the environment of every command of the session. It
// is built from nothing, so that no setting of the build machine leaks into
// a recording: the configuration, the state and the credentials all live in
// the scratch directory, and no OS keychain is touched.
func (current *session) environment() []string {
	return []string{
		"PATH=" + current.binDir + ":/usr/bin:/bin",
		"HOME=" + current.root,
		"TERM=" + termName,
		"COLORTERM=truecolor",
		"LANG=en_US.UTF-8",
		"LC_ALL=en_US.UTF-8",
		fmt.Sprintf("COLUMNS=%d", current.scenario.Cols),
		fmt.Sprintf("LINES=%d", current.scenario.Rows),
		"UNIFI_CONFIG=" + filepath.Join(current.root, "config", "config.yaml"),
		"XDG_STATE_HOME=" + filepath.Join(current.root, "state"),
		"UNIFI_API_KEY=" + demoAccess,
		"UNIFI_CREDENTIAL_STORE=file",
	}
}

// command builds a command line to run through sh inside the session.
func (current *session) command(ctx context.Context, line string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", line) //nolint:gosec // G204: the line comes from a checked-in scenario file
	cmd.Dir = current.workDir
	cmd.Env = current.environment()

	return cmd
}

// startMock starts the mock controller and waits until it answers.
func (current *session) startMock(ctx context.Context) humane.Error {
	arguments := []string{"--listen", current.listen, "--log-level", "error"}
	if current.scenario.Deterministic {
		arguments = append(arguments, "--deterministic")
	}

	mock := exec.CommandContext(ctx, filepath.Join(current.binDir, "unifi-mock"), arguments...) //nolint:gosec // G204: the binary was just built by the task
	mock.Env = []string{"PATH=/usr/bin:/bin"}

	if startErr := mock.Start(); startErr != nil {
		return humane.Wrap(startErr, "The mock controller could not be started.",
			"Build it first with `mise run build`.")
	}

	current.mock = mock

	client := &http.Client{
		Timeout: time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // G402: the local mock serves a self-signed certificate
		},
	}

	deadline := current.clock().Add(mockStartTimeout)

	for current.clock().Before(deadline) {
		request, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+current.listen+"/healthz", http.NoBody)
		if requestErr != nil {
			break
		}

		response, probeErr := client.Do(request)
		if probeErr == nil {
			_ = response.Body.Close()

			if response.StatusCode == http.StatusOK {
				return nil
			}
		}

		if !sleep(ctx, mockProbe) {
			break
		}
	}

	return humane.New(fmt.Sprintf("The mock controller did not answer on %s.", current.listen),
		"Check that nothing else listens on the address; stop a running `docker compose` demo controller first.",
		"Pass another address with `-listen`; the recordings then show that address.")
}

// setup runs the scenario's unrecorded preparation.
func (current *session) setup(ctx context.Context) humane.Error {
	for _, line := range current.scenario.Setup {
		output, runErr := current.command(ctx, line).CombinedOutput()
		if runErr != nil {
			return humane.Wrap(runErr, fmt.Sprintf("The setup command %q of the scenario %q failed.", line, current.scenario.name),
				"Run the command by hand against the mock controller to see why.",
				"Output: "+strings.TrimSpace(string(output)))
		}
	}

	return nil
}

// record runs the scenario's steps and returns the recording.
func (current *session) record(ctx context.Context) (*cast, humane.Error) {
	recording := &cast{title: current.scenario.Title, cols: current.scenario.Cols, rows: current.scenario.Rows}

	// gap says that the previous step printed output, which the next prompt
	// is set off from by a blank line.
	gap := false

	for index, next := range current.scenario.Steps {
		if gap && !next.Clear {
			recording.emit("\r\n")
		}

		gap = next.Run != ""

		switch {
		case next.Clear:
			recording.emit(clearScreen)
		case next.Comment != "":
			recording.emit(prompt)
			current.typeLine(recording, "\x1b[38;2;158;162;171m", next.Comment)
			recording.emit("\x1b[0m\r\n")
		default:
			recording.emit(prompt)
			current.typeLine(recording, "", next.Run)
			recording.advance(beforeEnter)
			recording.emit("\r\n")

			if runErr := current.run(ctx, recording, next); runErr != nil {
				return nil, humane.Wrap(runErr, fmt.Sprintf("Step %d of the scenario %q failed.", index+1, current.scenario.name),
					"Run the step's command by hand against the mock controller.")
			}
		}

		recording.advance(next.rest)
	}

	if gap {
		recording.emit("\r\n")
	}

	recording.emit(prompt)
	recording.advance(finalHold)
	recording.emit("\x1b[0m")

	return recording, nil
}

// typeLine records text as if it were typed, in an optional style.
func (current *session) typeLine(recording *cast, style, text string) {
	if style != "" {
		recording.emit(style)
	}

	for _, char := range text {
		recording.advance(current.keyDelay())
		recording.emit(string(char))
	}
}

// keyDelay returns the pause before the next typed character. The jitter
// comes from a generator seeded with the scenario's name, so that a
// recording has the same rhythm every time.
func (current *session) keyDelay() time.Duration {
	current.jitter = current.jitter*6364136223846793005 + 1442695040888963407 //nolint:mnd // constants of a linear congruential generator

	return typeBase + time.Duration(current.jitter>>33)%typeJitter //nolint:mnd // the upper bits of the generator are the random ones
}

// output collects what a command prints, so that keys can wait for text.
type output struct {
	mutex sync.Mutex
	text  strings.Builder
}

// add appends a chunk.
func (collected *output) add(chunk string) {
	collected.mutex.Lock()
	defer collected.mutex.Unlock()

	collected.text.WriteString(chunk)
}

// reset forgets what was collected.
func (collected *output) reset() {
	collected.mutex.Lock()
	defer collected.mutex.Unlock()

	collected.text.Reset()
}

// contains reports whether the collected output holds the text.
func (collected *output) contains(text string) bool {
	collected.mutex.Lock()
	defer collected.mutex.Unlock()

	return strings.Contains(collected.text.String(), text)
}

// run executes one command on a pseudo-terminal and records its output
// with the time it arrived.
func (current *session) run(ctx context.Context, recording *cast, next step) humane.Error {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	cmd := current.command(ctx, next.Run)

	size := &pty.Winsize{Cols: uint16(current.scenario.Cols), Rows: uint16(current.scenario.Rows)} //nolint:gosec // G115: terminal sizes are small

	terminal, startErr := pty.StartWithSize(cmd, size)
	if startErr != nil {
		return humane.Wrap(startErr, fmt.Sprintf("The command %q could not be started on a pseudo-terminal.", next.Run),
			"Check that the binaries are built: `mise run build`.")
	}

	defer func() { _ = terminal.Close() }()

	collected := &output{}
	typist := &typist{session: current, terminal: terminal, collected: collected, keys: next.Keys}

	var typing sync.WaitGroup

	typing.Go(func() { typist.run(ctx) })

	current.pump(terminal, recording, collected)

	waitErr := cmd.Wait()
	timedOut := ctx.Err() != nil
	// The program is gone, so nothing is left to wait for: stop the typing.
	cancel()
	typing.Wait()

	if typist.err != nil {
		return typist.err
	}

	if timedOut {
		return humane.New(fmt.Sprintf("The command %q did not finish within %s.", next.Run, commandTimeout),
			"An interactive command needs a key that quits it as its last `keys` entry.")
	}

	var exitErr *exec.ExitError
	if waitErr != nil && !errors.As(waitErr, &exitErr) {
		return humane.Wrap(waitErr, fmt.Sprintf("The command %q could not be run.", next.Run),
			"Check the command line in the scenario file.")
	}

	return nil
}

// typist feeds a step's scripted keys to the program while its output is
// being recorded.
type typist struct {
	session   *session
	terminal  io.ReadWriter
	collected *output
	keys      []key

	// err is why the keys could not be sent; read it after run returns.
	err humane.Error
}

// run sends the keys and records the outcome.
func (typist *typist) run(ctx context.Context) {
	typist.err = typist.session.sendKeys(ctx, typist.terminal, typist.collected, typist.keys)
}

// pump copies what the program prints into the recording, stamped with the
// time it arrived, until the program closes the pseudo-terminal.
func (current *session) pump(terminal io.ReadWriter, recording *cast, collected *output) {
	base := recording.now
	started := current.clock()
	buffer := make([]byte, readBuffer)
	pending := []byte{}

	for {
		count, readErr := terminal.Read(buffer)
		pending = append(pending, buffer[:count]...)

		// A read can end in the middle of a multi-byte character; the rest
		// of it waits for the next read.
		whole := completePrefix(pending)
		if readErr != nil {
			whole = len(pending)
		}

		if whole > 0 {
			chunk := string(pending[:whole])
			pending = append([]byte{}, pending[whole:]...)

			collected.add(chunk)
			answerQueries(terminal, chunk)
			recording.emitAt(base+current.clock().Sub(started), chunk)
		}

		if readErr != nil {
			break
		}
	}

	recording.emitAt(base+current.clock().Sub(started), "")
}

// completePrefix returns how many leading bytes of data form whole UTF-8
// characters, leaving out a character that is cut off at the end.
func completePrefix(data []byte) int {
	for back := 1; back <= utf8.UTFMax && back <= len(data); back++ {
		start := len(data) - back

		if !utf8.RuneStart(data[start]) {
			continue
		}

		if utf8.FullRune(data[start:]) {
			return len(data)
		}

		return start
	}

	return len(data)
}

// sendKeys feeds the step's input to the program, at the scripted times.
func (current *session) sendKeys(ctx context.Context, terminal io.Writer, collected *output, keys []key) humane.Error {
	for index, next := range keys {
		if next.Expect != "" && !current.waitFor(ctx, collected, next.Expect) {
			if ctx.Err() != nil {
				return nil
			}

			return humane.New(fmt.Sprintf("Key %d waited for %q, which the program never printed.", index+1, next.Expect),
				"Check the `expect` text against what the program prints at that point.")
		}

		if !sleep(ctx, next.wait) {
			return nil
		}

		collected.reset()
		current.press(ctx, terminal, next)
	}

	return nil
}

// press sends one key entry: its Send at once, its Type at a human pace.
func (current *session) press(ctx context.Context, terminal io.Writer, next key) {
	if next.Send != "" {
		_, _ = io.WriteString(terminal, next.Send)
	}

	for _, char := range next.Type {
		if !sleep(ctx, current.keyDelay()) {
			return
		}

		_, _ = io.WriteString(terminal, string(char))
	}
}

// waitFor polls the collected output for a text.
func (current *session) waitFor(ctx context.Context, collected *output, text string) bool {
	deadline := current.clock().Add(expectTimeout)

	for current.clock().Before(deadline) {
		if collected.contains(text) {
			return true
		}

		if !sleep(ctx, expectPoll) {
			return false
		}
	}

	return false
}

// sleep waits, and reports false when the context ended first.
func sleep(ctx context.Context, wait time.Duration) bool {
	waiting, cancel := context.WithTimeout(ctx, wait)
	defer cancel()

	<-waiting.Done()

	return ctx.Err() == nil
}

// answerQueries replies to the questions a program asks its terminal, the
// way a terminal emulator would: the colors of a dark terminal and the
// device attributes.
func answerQueries(terminal io.Writer, chunk string) {
	if strings.Contains(chunk, queryBackground) {
		_, _ = io.WriteString(terminal, answerBackground)
	}

	if strings.Contains(chunk, queryForeground) {
		_, _ = io.WriteString(terminal, answerForeground)
	}

	if strings.Contains(chunk, queryAttributes) {
		_, _ = io.WriteString(terminal, answerAttributes)
	}
}
