//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	// contextName is the context most specs sign in to.
	contextName = "demo"

	// siteDefault and siteLake are the two sites of the mock controller.
	siteDefault = "Default"
	siteLake    = "Lake House"

	// The devices of the demo data set the specs refer to.
	coreSwitch   = "Core Switch"
	garageSwitch = "Garage Switch"

	// envCredentialStore selects where the binary keeps API keys, and
	// credentialStoreFile is the value that skips the OS keychain.
	envCredentialStore  = "UNIFI_CREDENTIAL_STORE"
	credentialStoreFile = "file"

	// macOSKeychainTool is the helper the keychain library runs on macOS.
	macOSKeychainTool = "/usr/bin/security"

	// macOSSandbox runs a command under a sandbox profile on macOS.
	macOSSandbox = "/usr/bin/sandbox-exec"
)

// ansiPattern matches a terminal escape sequence.
var ansiPattern = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")

// installation is one isolated installation of unifi-cli: its own home,
// configuration, state and credentials file, in a temporary directory.
type installation struct {
	// home is the temporary home directory.
	home string

	// configFile is where the installation keeps config.yaml.
	configFile string

	// credentialsFile is the credentials file used when no OS keychain is
	// available.
	credentialsFile string

	// logFile is the application log.
	logFile string

	// environ holds extra environment variables for every run.
	environ map[string]string
}

// result is the outcome of one run of the binary.
type result struct {
	// stdout and stderr are what the command printed.
	stdout string
	stderr string

	// code is the process exit code.
	code int
}

// invocation is one run of the binary with everything that can vary.
type invocation struct {
	// args are the arguments after `unifi`.
	args []string

	// stdin is what the command reads from standard input.
	stdin string

	// environ holds extra environment variables for this run.
	environ map[string]string

	// dir is the working directory; empty means the installation's home.
	dir string
}

// newInstallation creates an isolated installation that is removed when the
// spec ends. Nothing in it points at the developer's own configuration.
func newInstallation() *installation {
	GinkgoHelper()

	home := GinkgoT().TempDir()
	configDir := filepath.Join(home, "config", "unifi-cli")

	return &installation{
		home:            home,
		configFile:      filepath.Join(configDir, "config.yaml"),
		credentialsFile: filepath.Join(configDir, "credentials.yaml"),
		logFile:         filepath.Join(home, "state", "unifi-cli", "unifi.log"),
		environ:         map[string]string{},
	}
}

// signedIn creates an installation and signs it in to the mock controller
// with the full-access API key, as the context "demo" on the site "Default".
func signedIn() *installation {
	GinkgoHelper()

	cli := newInstallation()
	cli.login(contextName, shared.apiKey)

	return cli
}

// login signs in to the mock controller non-interactively and creates the
// context name.
func (cli *installation) login(name, apiKey string, extra ...string) {
	GinkgoHelper()

	args := append([]string{
		"login", "--local", "--address", shared.url, "--insecure-skip-tls-verify",
		"--api-key-stdin", "--name", name,
	}, extra...)

	signIn := cli.exec(invocation{args: args, stdin: apiKey + "\n"})
	Expect(signIn).To(succeed(), "signing in as %q", name)
}

// run executes `unifi <args>` in the installation.
func (cli *installation) run(args ...string) result {
	GinkgoHelper()

	return cli.exec(invocation{args: args})
}

// runWithInput executes `unifi <args>` with text on standard input.
func (cli *installation) runWithInput(stdin string, args ...string) result {
	GinkgoHelper()

	return cli.exec(invocation{args: args, stdin: stdin})
}

// runWithEnv executes `unifi <args>` with extra environment variables.
func (cli *installation) runWithEnv(environ map[string]string, args ...string) result {
	GinkgoHelper()

	return cli.exec(invocation{args: args, environ: environ})
}

// exec runs the binary once and waits for it, failing the spec when it does
// not finish in time.
func (cli *installation) exec(call invocation) result {
	GinkgoHelper()

	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()

	command, stdout, stderr := cli.command(ctx, call)

	runErr := command.Run()

	Expect(ctx.Err()).NotTo(HaveOccurred(), "`unifi %s` did not finish within %s\nstdout:\n%s\nstderr:\n%s",
		strings.Join(call.args, " "), commandTimeout, stdout.String(), stderr.String())

	return finish(call.args, runErr, stdout, stderr)
}

// start launches the binary without waiting for it. The caller interrupts it
// and collects the outcome with the returned function.
func (cli *installation) start(call invocation) (interrupt func(), wait func() result) {
	GinkgoHelper()

	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	DeferCleanup(cancel)

	command, stdout, stderr := cli.command(ctx, call)
	// On macOS the binary runs below a sandbox wrapper that execs it, so
	// the signal reaches the binary itself either way.
	Expect(command.Start()).To(Succeed())

	interrupt = func() {
		GinkgoHelper()
		Expect(command.Process.Signal(syscall.SIGINT)).To(Succeed())
	}

	wait = func() result {
		GinkgoHelper()

		waitErr := command.Wait()
		Expect(ctx.Err()).NotTo(HaveOccurred(), "`unifi %s` did not exit after the interrupt", strings.Join(call.args, " "))

		return finish(call.args, waitErr, stdout, stderr)
	}

	return interrupt, wait
}

// command builds the process for an invocation. Its environment is built
// from scratch: nothing of the developer's shell, such as UNIFI_API_KEY,
// NO_COLOR or a real HOME, leaks into a spec.
func (cli *installation) command(ctx context.Context, call invocation) (*exec.Cmd, *bytes.Buffer, *bytes.Buffer) {
	name, args := shared.binary, call.args

	// UNIFI_CREDENTIAL_STORE=file already keeps the binary away from the
	// keychain. On macOS, where the keychain is reached through a helper
	// program, the suite also denies the binary that helper, so that not
	// even a regression of the switch can reach a developer's keychain or
	// pop a system dialog on their screen.
	if runtime.GOOS == "darwin" {
		profile := `(version 1)(allow default)(deny process-exec (literal "` + macOSKeychainTool + `"))`
		name, args = macOSSandbox, append([]string{"-p", profile, shared.binary}, call.args...)
	}

	command := exec.CommandContext(ctx, name, args...)
	command.Dir = cli.home

	if call.dir != "" {
		command.Dir = call.dir
	}

	environ := map[string]string{
		"HOME":            cli.home,
		"UNIFI_CONFIG":    cli.configFile,
		"XDG_CONFIG_HOME": filepath.Join(cli.home, "config"),
		"XDG_STATE_HOME":  filepath.Join(cli.home, "state"),
		"XDG_CACHE_HOME":  filepath.Join(cli.home, "cache"),
		"XDG_DATA_HOME":   filepath.Join(cli.home, "data"),
		"PATH":            os.Getenv("PATH"),

		// The OS keychain is off limits: the binary keeps its API keys in
		// the credentials file of the temporary installation. Without this
		// a run on a developer's machine would talk to their keychain.
		envCredentialStore: credentialStoreFile,
		"TERM":             "xterm-256color",
		"LANG":             "C.UTF-8",
		"TZ":               "UTC",
	}

	maps.Copy(environ, cli.environ)
	maps.Copy(environ, call.environ)

	for key, value := range environ {
		command.Env = append(command.Env, key+"="+value)
	}

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	command.Stdin = strings.NewReader(call.stdin)
	command.Stdout = stdout
	command.Stderr = stderr
	command.WaitDelay = time.Second

	return command, stdout, stderr
}

// finish turns a finished process into a result and records the run in the
// spec's report, so a failure shows what the user would have seen.
func finish(args []string, runErr error, stdout, stderr *bytes.Buffer) result {
	GinkgoHelper()

	outcome := result{stdout: stdout.String(), stderr: stderr.String()}

	var exitErr *exec.ExitError

	switch {
	case runErr == nil:
	case errors.As(runErr, &exitErr):
		outcome.code = exitErr.ExitCode()
	default:
		Fail("`unifi " + strings.Join(args, " ") + "` could not be run: " + runErr.Error())
	}

	GinkgoWriter.Printf("$ unifi %s\nexit %d\n%s%s\n", strings.Join(args, " "), outcome.code, outcome.stdout, outcome.stderr)

	return outcome
}

// readFile returns the content of a file of the installation.
func readFile(path string) string {
	GinkgoHelper()

	content, readErr := os.ReadFile(path)
	Expect(readErr).NotTo(HaveOccurred())

	return string(content)
}

// writeFile writes a file below a directory the spec owns.
func writeFile(path, content string) {
	GinkgoHelper()

	Expect(os.MkdirAll(filepath.Dir(path), 0o700)).To(Succeed())
	Expect(os.WriteFile(path, []byte(content), 0o600)).To(Succeed())
}

// hasANSI reports whether text carries terminal escape sequences.
func hasANSI(text string) bool {
	return ansiPattern.MatchString(text)
}
