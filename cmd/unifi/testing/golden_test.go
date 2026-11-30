// Package golden_test pins what the unifi commands print. Every case runs the
// real command tree against the in-process mock controller through clitest
// and compares standard output, standard error and the exit code with one
// golden file under testdata/golden.
//
// Record the goldens with
//
//	go test ./cmd/unifi/testing/ -update
//
// and read the diff before committing it: a golden is the user's view of the
// command, so a change in it is a change in the product.
package golden_test

import (
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

const (
	// goldenDir holds one file per case.
	goldenDir = "testdata/golden"

	// controllerPlaceholder replaces the address of the test server, which
	// changes with every run. It is as long as "http://127.0.0.1:12345", so
	// columns that hold the address keep their width.
	controllerPlaceholder = "http://controller.test"

	// themesPlaceholder replaces the temporary themes directory of a case.
	themesPlaceholder = "<themes>"

	// envColumns is the variable that fixes the terminal width.
	envColumns = "COLUMNS"
)

// step is one command of a case.
type step struct {
	// args are the arguments after `unifi`. The token "<url>" inside an
	// argument is replaced with the address of the mock controller.
	args []string

	// stdin is what the command reads from standard input.
	stdin string

	// save keeps this step's standard output for a later step to read.
	save bool

	// pipe feeds the standard output of the last step marked save to this
	// step's standard input, like a shell pipe.
	pipe bool

	// head keeps only the first lines of standard output, for output that
	// is too long or too volatile to pin in full.
	head int
}

// goldenCase is one golden file.
type goldenCase struct {
	// name is the file name below testdata/golden, without extension.
	name string

	// args is the command of a single-step case.
	args []string

	// steps are the commands of a multi-step case. They share one
	// environment, so a later step sees what an earlier one changed.
	steps []step

	// columns fixes the terminal width; zero leaves it unknown, as in a
	// pipe.
	columns int

	// context is passed as --context to every step when set.
	context string

	// stdin is the standard input of a single-step case.
	stdin string

	// environ holds extra environment variables.
	environ map[string]string

	// ansi records the golden as .ansi and forces colored output, which
	// pins the styling.
	ansi bool

	// workdir runs the case in an empty temporary working directory, for
	// commands that read and write files. Such cases name their files by
	// relative paths, which keeps the output free of the directory's
	// changing name, and run one after the other because the working
	// directory belongs to the whole process.
	workdir bool

	// themes gives the case a real, empty themes directory, for the theme
	// commands that write files. Its path reads "<themes>" in the golden.
	themes bool

	// setup prepares the environment before the first step.
	setup func(t *testing.T, env *clitest.Env)
}

// run is a shorthand for a step without input.
func run(args ...string) step {
	return step{args: args}
}

func TestGolden(t *testing.T) {
	cases := goldenCases()

	directory, absErr := filepath.Abs(goldenDir)
	if absErr != nil {
		t.Fatalf("resolve %s: %v", goldenDir, absErr)
	}

	seen := map[string]bool{}

	for _, tc := range cases {
		if seen[tc.fileName()] {
			t.Fatalf("golden case %q is declared twice", tc.name)
		}

		seen[tc.fileName()] = true
	}

	// The group returns once every parallel case has finished, so the cases
	// that change the working directory and the check for stale files run
	// on their own.
	t.Run("parallel", func(t *testing.T) {
		for _, tc := range cases {
			if tc.workdir {
				continue
			}

			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				tuitest.GoldenFile(t, filepath.Join(directory, tc.fileName()), tc.record(t))
			})
		}
	})

	for _, tc := range cases {
		if !tc.workdir {
			continue
		}

		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())

			tuitest.GoldenFile(t, filepath.Join(directory, tc.fileName()), tc.record(t))
		})
	}

	entries, readErr := os.ReadDir(directory)
	if readErr != nil {
		t.Fatalf("read %s: %v (run the test with -update to record the goldens)", goldenDir, readErr)
	}

	for _, entry := range entries {
		if seen[entry.Name()] {
			continue
		}

		stale := filepath.Join(directory, entry.Name())

		if !tuitest.Updating() {
			t.Errorf("%s belongs to no case; delete it or add the case back", stale)

			continue
		}

		if removeErr := os.Remove(stale); removeErr != nil {
			t.Errorf("remove the stale golden %s: %v", stale, removeErr)
		}
	}
}

// fileName returns the name of the case's golden file.
func (tc goldenCase) fileName() string {
	if tc.ansi {
		return tc.name + ".ansi"
	}

	return tc.name + ".txt"
}

// record runs the steps of a case and renders the transcript the golden
// file holds.
func (tc goldenCase) record(t *testing.T) string {
	t.Helper()

	env := clitest.New(t)

	environ := maps.Clone(tc.environ)
	if environ == nil {
		environ = map[string]string{}
	}

	if tc.columns > 0 {
		environ[envColumns] = strconv.Itoa(tc.columns)
	}

	if tc.ansi {
		environ["CLICOLOR_FORCE"] = "1"
		environ["COLORTERM"] = "truecolor"
	}

	maps.Copy(env.Environment, environ)

	if tc.themes {
		env.ThemesDir = themesDirectory(t)
	}

	if tc.setup != nil {
		tc.setup(t, env)
	}

	steps := tc.steps
	if len(steps) == 0 {
		steps = []step{{args: tc.args, stdin: tc.stdin}}
	}

	replacements := []string{env.URL, controllerPlaceholder}
	if env.ThemesDir != "" {
		replacements = append(replacements, env.ThemesDir, themesPlaceholder)
	}

	replacer := strings.NewReplacer(replacements...)
	expander := strings.NewReplacer("<url>", env.URL)

	var transcript strings.Builder

	saved := ""

	for index, current := range steps {
		args := make([]string, 0, len(current.args)+2)
		if tc.context != "" {
			args = append(args, "--context", tc.context)
		}

		for _, arg := range current.args {
			args = append(args, expander.Replace(arg))
		}

		env.Stdin = current.stdin
		if current.pipe {
			env.Stdin = saved
		}

		result := env.Run(t, args...)
		if current.save {
			saved = result.Stdout
		}

		if index > 0 {
			transcript.WriteString("\n")
		}

		transcript.WriteString(commandLine(environ, args, current, replacer))
		transcript.WriteString("exit: " + strconv.Itoa(result.Code) + "\n")
		transcript.WriteString("--- stdout ---\n")
		transcript.WriteString(section(replacer.Replace(firstLines(result.Stdout, current.head))))
		transcript.WriteString("--- stderr ---\n")
		transcript.WriteString(section(replacer.Replace(result.Stderr)))
	}

	return transcript.String()
}

// commandLine renders the `$ unifi ...` header of a step the way it would be
// typed in a shell.
func commandLine(environ map[string]string, args []string, current step, replacer *strings.Replacer) string {
	var line strings.Builder

	line.WriteString("$ ")

	keys := make([]string, 0, len(environ))
	for key := range environ {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	for _, key := range keys {
		line.WriteString(key + "=" + quote(environ[key]) + " ")
	}

	line.WriteString("unifi")

	for _, arg := range args {
		line.WriteString(" " + quote(replacer.Replace(arg)))
	}

	switch {
	case current.pipe:
		line.WriteString(" < (standard output of the export above)")
	case current.stdin != "":
		line.WriteString(" << 'EOF'\n" + strings.TrimSuffix(current.stdin, "\n") + "\nEOF")
	}

	if current.head > 0 {
		line.WriteString("   # first " + strconv.Itoa(current.head) + " lines of standard output")
	}

	line.WriteString("\n")

	return line.String()
}

// quote wraps an argument in single quotes when a shell would split or
// expand it.
func quote(arg string) string {
	if arg == "" {
		return "''"
	}

	if !strings.ContainsAny(arg, " \t\n'\"$&|;<>(){}*?#~`\\!") {
		return arg
	}

	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

// section ends a stream's content with a newline and says so when the
// stream did not, so the markers always start on their own line.
func section(content string) string {
	if content == "" || strings.HasSuffix(content, "\n") {
		return content
	}

	return content + "\n(no newline at the end)\n"
}

// firstLines returns the first count lines of text; zero keeps all of it.
func firstLines(text string, count int) string {
	if count <= 0 {
		return text
	}

	lines := strings.SplitAfter(text, "\n")
	if len(lines) <= count {
		return text
	}

	return strings.Join(lines[:count], "")
}

// TestASCIIGlyphGoldens checks what the eye cannot: with `glyphs: ascii`
// configured, the output holds nothing but 7-bit characters, so it survives
// terminals, fonts and log collectors without Unicode.
func TestASCIIGlyphGoldens(t *testing.T) {
	t.Parallel()

	checked := 0

	for _, tc := range goldenCases() {
		if !strings.HasPrefix(tc.name, "ascii-") {
			continue
		}

		checked++

		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			transcript := tc.record(t)

			for number, line := range strings.Split(transcript, "\n") {
				for column, char := range []byte(line) {
					if char >= 0x80 {
						t.Errorf("line %d, byte %d is not 7-bit ASCII: %q", number+1, column+1, line)

						break
					}
				}
			}
		})
	}

	if checked == 0 {
		t.Fatal("no golden case is named ascii-*; the check would pass without checking anything")
	}
}

// TestRedirectToAnotherOriginIsRefused covers what a golden cannot hold
// still: a controller address that redirects to another origin. The command
// has to stop there, say so, and never send the API key to the other server.
func TestRedirectToAnotherOriginIsRefused(t *testing.T) {
	t.Parallel()

	var leaked atomic.Bool

	elsewhere := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("X-API-KEY") != "" {
			leaked.Store(true)
		}

		writer.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(elsewhere.Close)

	redirecting := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, elsewhere.URL+request.URL.Path, http.StatusFound)
	}))
	t.Cleanup(redirecting.Close)

	env := clitest.New(t)
	env.AddLocalContext("moved", redirecting.URL, "demo-api-key")

	result := env.Run(t, "clients", "get", "--context", "moved")

	if result.Code != 1 {
		t.Errorf("exit code: got %d, want 1\nstdout:\n%s\nstderr:\n%s", result.Code, result.Stdout, result.Stderr)
	}

	if result.Stdout != "" {
		t.Errorf("standard output: got %q, want nothing", result.Stdout)
	}

	for _, want := range []string{"redirected the request", elsewhere.URL, "API key is not sent"} {
		if !strings.Contains(strings.Join(strings.Fields(result.Stderr), " "), want) {
			t.Errorf("standard error lacks %q:\n%s", want, result.Stderr)
		}
	}

	if leaked.Load() {
		t.Error("the API key was sent to the server the controller redirected to")
	}
}

// themesDirectory creates a real themes directory whose path has the same
// length on every machine. Errors wrap long paths onto their own line, so a
// directory under t.TempDir, whose length differs between macOS and Linux,
// would make the golden depend on where the suite runs.
func themesDirectory(t *testing.T) string {
	t.Helper()

	directory := fmt.Sprintf("/tmp/unifi-golden-themes-%010d", os.Getpid())

	if mkdirErr := os.MkdirAll(directory, 0o700); mkdirErr != nil {
		t.Fatalf("create the themes directory: %v", mkdirErr)
	}

	t.Cleanup(func() {
		if removeErr := os.RemoveAll(directory); removeErr != nil {
			t.Errorf("remove the themes directory: %v", removeErr)
		}
	})

	return directory
}
