package support_test

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	"github.com/spechtlabs/unifi-cli/pkg/config"
)

// status is the answer of a controller with a status that is not a success.
func status(code int, method, path string) error {
	return &transport.StatusError{StatusCode: code, Method: method, Path: path}
}

// refused is the chain the standard library builds for a refused connection.
func refused() error {
	return &url.Error{Op: "Get", URL: "https://192.168.1.1/proxy/network/integration/v1/sites", Err: &net.OpError{
		Op: "dial", Net: "tcp", Addr: &net.TCPAddr{IP: net.ParseIP("192.168.1.1"), Port: 443},
		Err: os.NewSyscallError("connect", syscall.ECONNREFUSED),
	}}
}

// Placeholders for links of the chain whose wording the test does not pin.
const (
	answerOfTheController = "<the answer of the controller>"
	anything              = "<anything>"
)

func TestDescribe(t *testing.T) {
	t.Parallel()

	// The chain of a write that a read-only API key is not allowed to do:
	// transport, client and command each add their message and advice.
	forbidden := humane.Wrap(status(http.StatusForbidden, http.MethodPost, "/clients/block"),
		"The API key is not allowed to do this.",
		"Use an API key that belongs to an administrator with write access; keys of view-only administrators can only read.",
		"Run `unifi login` to switch to a different API key.")
	client := humane.Wrap(forbidden, `The client "Printer" could not be blocked.`,
		"Check that the API key belongs to an administrator with write access.",
		"Run `unifi clients get` to check the client still exists.")
	command := humane.Wrap(client, `The client "Printer" could not be blocked.`,
		"Check that your API key may change the network; read-only keys cannot.",
		"run `unifi login` to switch to a different api key")

	unreachable := humane.Wrap(
		humane.Wrap(refused(), `The controller at "https://192.168.1.1" refused the connection.`,
			"Check the address and port with `unifi ctx get`.", "Check that the Network application is running."),
		`The sites of the controller "udm" could not be listed.`,
		"Check that the controller is reachable and the API key is valid.",
		"Details are in the log: /state/unifi.log")

	cases := []struct {
		name           string
		err            error
		wantMessage    string
		wantContext    string
		wantAdvice     []string
		wantCause      string
		wantUnexpected bool
		wantChain      []string
	}{
		{
			name:        "a plain error becomes a sentence with generic advice",
			err:         errors.New("the frobnicator is jammed"),
			wantMessage: "The frobnicator is jammed.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "a humane error without a cause is shown as it is",
			err:         humane.New("No context is selected.", "Run `unifi login`.", "Or pass `--context`."),
			wantMessage: "No context is selected.",
			wantAdvice:  []string{"Run `unifi login`.", "Or pass `--context`."},
		},
		{
			name:        "the same advice twice is shown once",
			err:         humane.New("Broken.", "Try again.", "try again", "Try  again!"),
			wantMessage: "Broken.",
			wantAdvice:  []string{"Try again."},
		},
		{
			name:        "unreachable: the classified failure leads, the attempt follows, one cause, no log hint",
			err:         unreachable,
			wantMessage: `The controller at "https://192.168.1.1" refused the connection.`,
			wantContext: `The sites of the controller "udm" could not be listed.`,
			wantAdvice: []string{
				"Check that the controller is reachable and the API key is valid.",
				"Check the address and port with `unifi ctx get`.",
				"Check that the Network application is running.",
			},
			// One line, the last link of the chain, not the chain.
			wantCause: "connection refused",
			wantChain: []string{
				`The controller at "https://192.168.1.1" refused the connection.`,
				`Get "https://192.168.1.1/proxy/network/integration/v1/sites": dial tcp 192.168.1.1:443: connect: connection refused`,
			},
		},
		{
			name: "a timeout shows its one technical line, not the unwrap chain",
			err: humane.Wrap(&url.Error{Op: "Get", URL: "https://unifi.test/x", Err: context.DeadlineExceeded},
				`The controller at "https://unifi.test" did not answer in time.`, "Check that the controller is powered on."),
			wantMessage: `The controller at "https://unifi.test" did not answer in time.`,
			wantAdvice:  []string{"Check that the controller is powered on."},
			wantCause:   "context deadline exceeded",
			wantChain:   []string{`Get "https://unifi.test/x": context deadline exceeded`},
		},
		{
			name: "TLS: the certificate problem is the one line",
			err: humane.Wrap(
				humane.Wrap(&url.Error{Op: "Get", URL: "https://unifi.test/x", Err: x509.UnknownAuthorityError{}},
					`The TLS certificate of "https://unifi.test" is not trusted.`, "Pin the certificate with `unifi login --local --pin-certificate`."),
				"The clients could not be listed.", "Check the context with `unifi ctx describe`."),
			wantMessage: `The TLS certificate of "https://unifi.test" is not trusted.`,
			wantContext: "The clients could not be listed.",
			wantAdvice:  []string{"Check the context with `unifi ctx describe`.", "Pin the certificate with `unifi login --local --pin-certificate`."},
			wantCause:   "x509: certificate signed by unknown authority",
			wantChain: []string{
				`The TLS certificate of "https://unifi.test" is not trusted.`,
				`Get "https://unifi.test/x": x509: certificate signed by unknown authority`,
			},
		},
		{
			name: "401: no method, path or status reaches the user",
			err: humane.Wrap(
				humane.Wrap(status(http.StatusUnauthorized, http.MethodGet, "/integration/v1/sites"), "The controller rejected the API key.", "Run `unifi login` to store a valid API key."),
				"The devices could not be listed.", "Check the context with `unifi ctx describe`."),
			wantMessage: "The controller rejected the API key.",
			wantContext: "The devices could not be listed.",
			wantAdvice:  []string{"Check the context with `unifi ctx describe`.", "Run `unifi login` to store a valid API key."},
			wantChain:   []string{"The controller rejected the API key.", answerOfTheController},
		},
		{
			name:        "403 with a read-only key: outermost advice, then the innermost; the layer in between and repeats are left out",
			err:         command,
			wantMessage: "The API key is not allowed to do this.",
			wantContext: `The client "Printer" could not be blocked.`,
			wantAdvice: []string{
				"Check that your API key may change the network; read-only keys cannot.",
				"run `unifi login` to switch to a different api key",
				"Use an API key that belongs to an administrator with write access; keys of view-only administrators can only read.",
			},
			wantChain: []string{`The client "Printer" could not be blocked.`, "The API key is not allowed to do this.", answerOfTheController},
		},
		{
			name: "404: a missing object is not worth the log",
			err: humane.Wrap(
				humane.Wrap(status(http.StatusNotFound, http.MethodDelete, "/rest/networkconf/abc"), "The controller no longer has this object.", "It may have been deleted in the meantime."),
				`The network "Lab" could not be deleted.`, "List the networks with `unifi networks get`."),
			wantMessage: "The controller no longer has this object.",
			wantContext: `The network "Lab" could not be deleted.`,
			wantAdvice:  []string{"List the networks with `unifi networks get`.", "It may have been deleted in the meantime."},
			wantChain:   []string{"The controller no longer has this object.", answerOfTheController},
		},
		{
			name: "429: rate limiting",
			err: humane.Wrap(status(http.StatusTooManyRequests, http.MethodGet, "/clients"),
				"The controller is rate limiting requests.", "Wait a minute and try again."),
			wantMessage: "The controller is rate limiting requests.",
			wantAdvice:  []string{"Wait a minute and try again."},
			wantChain:   []string{answerOfTheController},
		},
		{
			name: "500: a failing server is worth the log",
			err: humane.Wrap(
				humane.Wrap(status(http.StatusInternalServerError, http.MethodGet, "/clients"), "The controller failed to handle the request.", "Try again in a moment."),
				"The clients could not be listed.", "Check the controller's health."),
			wantMessage:    "The controller failed to handle the request.",
			wantContext:    "The clients could not be listed.",
			wantAdvice:     []string{"Check the controller's health.", "Try again in a moment."},
			wantUnexpected: true,
			wantChain:      []string{"The controller failed to handle the request.", answerOfTheController},
		},
		{
			name: "an answer that cannot be decoded is worth the log",
			err: humane.Wrap(&json.SyntaxError{Offset: 1},
				"The controller answered with something unifi-cli does not understand.", "Update unifi-cli."),
			wantMessage:    "The controller answered with something unifi-cli does not understand.",
			wantAdvice:     []string{"Update unifi-cli."},
			wantUnexpected: true,
			wantChain:      []string{anything},
		},
		{
			name: "validation: the parser's reason is the one line",
			err: humane.Wrap(errors.New(`strconv.ParseInt: parsing "loud": invalid syntax`),
				`The filter "signalDbm<loud" compares a number with a word.`, "Write a number, as in `signalDbm<-70`."),
			wantMessage: `The filter "signalDbm<loud" compares a number with a word.`,
			wantAdvice:  []string{"Write a number, as in `signalDbm<-70`."},
			wantCause:   `strconv.ParseInt: parsing "loud": invalid syntax`,
			wantChain:   []string{`strconv.ParseInt: parsing "loud": invalid syntax`},
		},
		{
			name:        "the advice is capped",
			err:         humane.Wrap(humane.Wrap(errors.New("boom"), "Inner.", "Five.", "Six."), "Outer.", "One.", "Two.", "Three.", "Four."),
			wantMessage: "Inner.",
			wantContext: "Outer.",
			wantAdvice:  []string{"One.", "Two.", "Three.", "Four."},
			wantCause:   "boom",
			wantChain:   []string{"Inner.", "boom"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := support.Describe(tc.err)

			if got.Message != tc.wantMessage || got.Context != tc.wantContext {
				t.Errorf("message %q while %q, want %q while %q", got.Message, got.Context, tc.wantMessage, tc.wantContext)
			}

			if !slices.Equal(got.Advice, tc.wantAdvice) {
				t.Errorf("advice:\n got %q\nwant %q", got.Advice, tc.wantAdvice)
			}

			if got.Cause != tc.wantCause || got.Unexpected != tc.wantUnexpected {
				t.Errorf("cause %q, unexpected %t; want %q, %t", got.Cause, got.Unexpected, tc.wantCause, tc.wantUnexpected)
			}

			// The log gets every layer. How the transport words the answer
			// of a controller is its business; that it is there is ours.
			wantChain := slices.Clone(tc.wantChain)
			for index, link := range wantChain {
				if link == answerOfTheController && index < len(got.Chain) {
					wantChain[index] = got.Chain[index]
				}
			}

			if !slices.Equal(got.Chain, wantChain) && !slices.Equal(tc.wantChain, []string{anything}) {
				t.Errorf("chain for the log:\n got %q\nwant %q", got.Chain, tc.wantChain)
			}

			// Explain is the same, flattened for callers that render it.
			message, advice, causes := support.Explain(tc.err)
			if message != got.Message || !slices.Equal(advice, got.Advice) || len(causes) > 1 || (got.Cause == "") != (len(causes) == 0) {
				t.Errorf("Explain = %q, %q, %q", message, advice, causes)
			}

			// Whatever the chain, the user never reads a request line.
			shown := strings.Join(append([]string{got.Message, got.Context, got.Cause}, got.Advice...), "\n")
			for _, internal := range []string{"returned HTTP", "/integration/", "/rest/", "dial tcp"} {
				if strings.Contains(shown, internal) {
					t.Errorf("the user is shown %q:\n%s", internal, shown)
				}
			}
		})
	}
}

func TestExplainRewritesCobraMessages(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		text        string
		wantMessage string
		wantAdvice  []string
	}{
		{
			name:        "mutually exclusive flags",
			text:        "if any flags in the group [enable disable] are set none of the others can be; [disable enable] were all set",
			wantMessage: "The flags `--disable` and `--enable` cannot be used together.",
			wantAdvice:  []string{"Pass only one of them.", "Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "three mutually exclusive flags",
			text:        "if any flags in the group [a b c] are set none of the others can be; [a b c] were all set",
			wantMessage: "The flags `--a`, `--b` and `--c` cannot be used together.",
			wantAdvice:  []string{"Pass only one of them.", "Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "flags required together",
			text:        "if any flags in the group [username password] are set they must all be set; missing [password]",
			wantMessage: "The flags `--username` and `--password` must be used together, and `--password` is missing.",
			wantAdvice:  []string{"Pass all of them, or none.", "Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "one flag of a group required",
			text:        "at least one of the flags in the group [site account name] is required",
			wantMessage: "At least one of the flags `--site`, `--account` or `--name` is required.",
			wantAdvice:  []string{"Pass the flag for what you want to change.", "Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "one required flag",
			text:        `required flag(s) "dir" not set`,
			wantMessage: "The flag `--dir` is required.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "several required flags",
			text:        `required flag(s) "dir", "format" not set`,
			wantMessage: "The flags `--dir` and `--format` are required.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "exact argument count",
			text:        "accepts 1 arg(s), received 3",
			wantMessage: "The command takes one argument, but got three.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "exact argument count, none given",
			text:        "accepts 2 arg(s), received 0",
			wantMessage: "The command takes two arguments, but got none.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "at most",
			text:        "accepts at most 1 arg(s), received 2",
			wantMessage: "The command takes at most one argument, but got two.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "at least",
			text:        "requires at least 1 arg(s), only received 0",
			wantMessage: "The command needs at least one argument, but got none.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "between",
			text:        "accepts between 1 and 12 arg(s), received 0",
			wantMessage: "The command takes one to 12 arguments, but got none.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "an argument to a command that takes none",
			text:        `unknown command "please" for "unifi version"`,
			wantMessage: "`unifi version` takes no arguments, so \"please\" is not understood.",
			wantAdvice:  []string{"Run `unifi version --help` to see its usage and examples."},
		},
		{
			name:        "an unknown flag without the flag error function",
			text:        "unknown flag: --nope",
			wantMessage: "The flag `--nope` does not exist for this command.",
			wantAdvice:  []string{"Run the command with `--help` to list its flags."},
		},
		{
			name:        "an unknown shorthand without the flag error function",
			text:        "unknown shorthand flag: 'Z' in -Z",
			wantMessage: "The flag `-Z` does not exist for this command.",
			wantAdvice:  []string{"Run the command with `--help` to list its flags."},
		},
		{
			name:        "anything else becomes a sentence",
			text:        "something odd happened",
			wantMessage: "Something odd happened.",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
		{
			name:        "a sentence stays as it is",
			text:        "Already fine!",
			wantMessage: "Already fine!",
			wantAdvice:  []string{"Run the command with `--help` to see its usage and examples."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			message, advice, causes := support.Explain(errors.New(tc.text))
			if message != tc.wantMessage {
				t.Errorf("message = %q, want %q", message, tc.wantMessage)
			}

			if !slices.Equal(advice, tc.wantAdvice) {
				t.Errorf("advice = %q, want %q", advice, tc.wantAdvice)
			}

			if len(causes) != 0 {
				t.Errorf("causes = %q, want none", causes)
			}
		})
	}
}

func TestDescribeNeverSaysTheSameThingTwice(t *testing.T) {
	t.Parallel()

	leaf := errors.New("x509: certificate signed by unknown authority")

	cases := []struct {
		name        string
		err         error
		wantMessage string
		wantContext string
	}{
		{
			name: "two layers stating the same failure are one line, the outer one",
			err: humane.Wrap(
				humane.Wrap(leaf, `The TLS certificate of "https://localhost:8443/proxy/network" is not trusted.`, "Pin it."),
				`The TLS certificate of the controller at "https://localhost:8443" is not trusted.`, "Pass `--pin-certificate`."),
			wantMessage: `The TLS certificate of the controller at "https://localhost:8443" is not trusted.`,
		},
		{
			name: "the same statement about different words is still one line",
			err: humane.Wrap(humane.New(`No device matches "nas".`, "List them."),
				`No device matches "NAS".`, "List them."),
			wantMessage: `No device matches "NAS".`,
		},
		{
			name: "different statements keep headline and context",
			err: humane.Wrap(humane.New("The controller rejected the API key.", "Sign in again."),
				"The clients could not be listed.", "Check the context."),
			wantMessage: "The controller rejected the API key.",
			wantContext: "The clients could not be listed.",
		},
		{
			name: "short messages are never merged",
			err: humane.Wrap(humane.New(`It failed for "a".`, "Retry."),
				`It failed.`, "Retry."),
			wantMessage: `It failed for "a".`,
			wantContext: "It failed.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			explained := support.Describe(tc.err)
			if explained.Message != tc.wantMessage || explained.Context != tc.wantContext {
				t.Errorf("message %q, context %q; want %q, %q", explained.Message, explained.Context, tc.wantMessage, tc.wantContext)
			}
		})
	}
}

func TestRemoveOrphanPins(t *testing.T) {
	t.Parallel()

	pins, elsewhere := t.TempDir(), t.TempDir()

	write := func(path string) string {
		if writeErr := os.WriteFile(path, []byte("pem"), 0o600); writeErr != nil {
			t.Fatalf("write %s: %v", path, writeErr)
		}

		return path
	}

	gone := write(filepath.Join(pins, "pinned.pem"))
	shared := write(filepath.Join(pins, "shared.pem"))
	kept := write(filepath.Join(pins, "kept.pem"))
	own := write(filepath.Join(elsewhere, "authority.pem"))

	before := []config.Controller{
		{Name: "pinned", CAFile: gone},
		{Name: "twin", CAFile: shared},
		{Name: "other", CAFile: shared},
		{Name: "stays", CAFile: kept},
		{Name: "custom", CAFile: own},
		{Name: "plain"},
		{Name: "vanished", CAFile: filepath.Join(pins, "never-written.pem")},
	}
	after := []config.Controller{{Name: "other", CAFile: shared}, {Name: "stays", CAFile: kept}}

	if failed := support.RemoveOrphanPins(pins, before, after); len(failed) != 0 {
		t.Errorf("could not remove %v", failed)
	}

	for path, want := range map[string]bool{gone: false, shared: true, kept: true, own: true} {
		_, statErr := os.Stat(path)
		if exists := statErr == nil; exists != want {
			t.Errorf("%s exists: %t, want %t", filepath.Base(path), exists, want)
		}
	}
}

func TestDescribeAlwaysShowsWhatTheControllerSaid(t *testing.T) {
	t.Parallel()

	rejected := func(message string) error {
		return &transport.StatusError{StatusCode: http.StatusBadRequest, Method: "PUT", Path: "/v1/sites/s/networks/n", Message: message}
	}

	cases := []struct {
		name      string
		err       error
		wantCause string
	}{
		{
			name:      "the message of a rejected request is the cause line",
			err:       humane.Wrap(rejected("vlanId must be between 2 and 4009"), "The controller rejected the request.", "Correct the values."),
			wantCause: "the controller says: vlanId must be between 2 and 4009",
		},
		{
			name: "also when layers were wrapped around it",
			err: humane.Wrap(humane.Wrap(rejected("vlanId must be between 2 and 4009"), "The controller rejected the request.", "Correct the values."),
				`The network "IoT" could not be changed.`, "Check the values."),
			wantCause: "the controller says: vlanId must be between 2 and 4009",
		},
		{
			name: "not when the headline says it already",
			err:  humane.Wrap(rejected("vlanId must be between 2 and 4009"), "The controller refused: vlanId must be between 2 and 4009.", "Correct the values."),
		},
		{
			name: "a body that only names the status adds no line",
			err:  humane.Wrap(rejected("Bad Request"), "The controller rejected the request.", "Correct the values."),
		},
		{
			name: "a controller that said nothing adds no line",
			err:  humane.Wrap(rejected(""), "The controller rejected the request.", "Correct the values."),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			explained := support.Describe(tc.err)
			if explained.Cause != tc.wantCause {
				t.Errorf("cause = %q, want %q", explained.Cause, tc.wantCause)
			}

			for _, line := range explained.Advice {
				if strings.Contains(line, "above") || strings.Contains(line, "below") {
					t.Errorf("the advice %q points at text that may not be on screen", line)
				}
			}
		})
	}
}
